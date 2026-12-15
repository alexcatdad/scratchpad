import Combine
import Foundation
import MenubarKit
import ScratchpadNative

@MainActor
final class AppModel: ObservableObject {
    @Published var workspacePage: WorkspacePage = .general
    @Published private(set) var status: ServiceStatus?
    @Published private(set) var statusObservedAt: Date?
    // Text fields re-commit unchanged values when the form is disabled; only real changes invalidate work.
    @Published var configuration = ServiceConfiguration() {
        didSet {
            guard configuration != oldValue else { return }
            configurationRevision += 1
            verified = nil
        }
    }
    @Published private(set) var verified: VerifyResult?
    @Published private(set) var savedConfiguration = ServiceConfiguration()
    var hasConnectionDraft: Bool {
        if configuration != savedConfiguration { return true }
        guard let selectedSSHKey else { return false }
        return selectedSSHKey != savedConfiguration.credentialFingerprint
            || sshKeys.first(where: { $0.id == selectedSSHKey })?.agentSocket != savedConfiguration.sshAgentSocket
    }
    var canCheckConnection: Bool {
        !busy && !hasConnectionDraft && !configuration.serverURL.isEmpty && !configuration.credentialFingerprint.isEmpty
    }
    @Published private(set) var sshKeys: [SSHKeyCandidate] = []
    @Published var selectedSSHKey: String?
    @Published private(set) var keyDiscoveryMessage: String?
    @Published var errorMessage: String?
    @Published private(set) var busy = false
    @Published private(set) var activity: String?
    var serviceUpdate: ServiceUpdateState {
        ServiceUpdateState(status: status, appVersion: AppIdentity.version, appBuild: AppIdentity.build)
    }
    var presentation: StatusPresentation { StatusPresentation(status: status, update: serviceUpdate) }
    let client = ServiceClient()
    let supervisor = ServiceSupervisor()
    let notifier: MenubarNotifier
    // One long-lived consumer posts incident notifications in the order the
    // polls observed them; per-poll tasks could reorder offline and recovered.
    private lazy var incidentDelivery = SerialDelivery<MenubarNotification> { [notifier] notification in
        _ = await notifier.deliver(notification)
    }
    private var incidentTracker = IncidentTracker(
        localSaveIncidentAlreadyNotified: UserDefaults.standard.bool(forKey: "localSaveIncidentActive")
    )
    private var observationRevision = ServiceLifecycleObservationRevision(
        value: UserDefaults.standard.integer(forKey: "serviceLifecycleRevision"),
        serviceExpectedToRun: UserDefaults.standard.bool(forKey: "serviceExpectedToRun"),
        absenceSuppressed: UserDefaults.standard.bool(forKey: "serviceAbsenceSuppressed")
    )
    private var refreshTimer: Timer?
    private var startupProcess: Process?
    private var upgradeRecoveryProcess: Process?
    private var configurationRevision = 0
    private var queuedOperations: [QueuedOperation] = []

    private struct QueuedOperation {
        let key: String?
        let launch: @MainActor () -> Void
    }

    private struct ConnectedKey: Decodable, Sendable {
        let configuration: ServiceConfiguration
        let verification: VerifyResult
    }

    init() {
        notifier = MenubarNotifier(preferences: { IncidentNotificationSettings.preferences() })
        let defaults = UserDefaults.standard
        if defaults.bool(forKey: "serviceAbsenceSuppressed"),
            defaults.bool(forKey: "serviceExpectedToRun")
        {
            defaults.set(false, forKey: "serviceAbsenceSuppressed")
            defaults.set(defaults.integer(forKey: "serviceLifecycleRevision") + 1, forKey: "serviceLifecycleRevision")
        }
        refreshTimer = Timer.scheduledTimer(withTimeInterval: 10, repeats: true) { [weak self] _ in
            Task { @MainActor in
                guard let self else { return }
                self.refresh()
            }
        }
        recoverUpgradeIfNeeded()
    }

    /// Fixed state for documentation screenshots: no timers, no service calls,
    /// and a notifier that never touches the system notification center.
    init(
        fixtureStatus: ServiceStatus, configuration: ServiceConfiguration,
        notificationCenter: any NotificationCenterClient
    ) {
        notifier = MenubarNotifier(
            center: notificationCenter, preferences: { IncidentNotificationSettings.preferences() })
        status = fixtureStatus
        statusObservedAt = .now
        self.configuration = configuration
        self.savedConfiguration = configuration
    }

    func refresh() {
        recoverUpgradeIfNeeded()
        _ = currentObservationRevision()
        guard observationRevision.canRefresh else { return }
        let revision = currentObservationRevision()
        Task { @MainActor [weak self] in
            let outcome: OperationOutcome<ServiceStatus> = await Task.detached {
                do {
                    return .success(try ServiceClient().status())
                } catch { return .failure(error.localizedDescription) }
            }.value
            guard let self, self.isCurrentObservation(revision) else { return }
            switch outcome {
            case .success(let value):
                let firstStatus = self.status == nil
                self.acceptServiceStatus(value)
                if firstStatus { self.loadConfiguration() }
            case .failure:
                self.status = nil
                self.statusObservedAt = nil
                guard !self.observationRevision.isStartPending else { return }
                self.recordIncidentEvents(
                    self.incidentTracker.observe(
                        nil,
                        serviceExpected: UserDefaults.standard.bool(forKey: "serviceExpectedToRun"),
                        absenceSuppressed: UserDefaults.standard.bool(forKey: "serviceAbsenceSuppressed")
                    ))
            }
        }
    }

    private func recoverUpgradeIfNeeded() {
        guard upgradeRecoveryProcess == nil, ServiceSupervisor.hasPendingUpgrade else { return }
        do {
            upgradeRecoveryProcess = try supervisor.finishUpgrade { [weak self] exitCode in
                Task { @MainActor in
                    guard let self else { return }
                    self.upgradeRecoveryProcess = nil
                    if exitCode != 0 && exitCode != Int32(75) {
                        self.errorMessage =
                            "Scratchpad could not finish the app update. It will retry when the tray refreshes."
                    }
                    if exitCode == 0 { self.refresh() }
                }
            }
        } catch {
            errorMessage = "Scratchpad could not start update recovery. It will retry when the tray refreshes."
        }
    }

    var dashboardURL: URL? {
        try? SSHKeyDiscovery.serverOrigin(savedConfiguration.serverURL)
    }

    func loadConfiguration() {
        let client = self.client
        let revision = configurationRevision
        perform(
            { try client.call("get_configuration", body: EmptyBody(), as: ConfigurationResult.self) },
            queueKey: "configuration-read"
        ) { result in
            let editing = self.hasConnectionDraft
            self.savedConfiguration = result.configuration
            guard self.configurationRevision == revision, !editing else { return }
            if self.configuration != result.configuration { self.configuration = result.configuration }
        }
    }
    func saveConfiguration() {
        let configuration = self.configuration
        connect { configuration }
    }
    func verifyConnection() {
        let client = ServiceClient(timeout: ServiceClient.timeout(for: "verify_connection"))
        let revision = configurationRevision
        verified = nil
        perform(
            {
                let result = try client.call("verify_connection", body: EmptyBody(), as: VerifyResult.self)
                let saved = try client.call("get_configuration", body: EmptyBody(), as: ConfigurationResult.self)
                return ConnectedKey(configuration: saved.configuration, verification: result)
            },
            completion: { result in
                self.savedConfiguration = result.configuration
                self.refresh()
                guard self.configurationRevision == revision else { return }
                guard self.configuration == result.configuration,
                    result.verification.serverURL == self.configuration.serverURL
                else { return }
                self.verified = result.verification
            },
            onFailure: { _ in
                self.refresh()
            })
    }

    func clearDiscoveredKeys() {
        sshKeys = []
        selectedSSHKey = nil
        keyDiscoveryMessage = nil
        verified = nil
    }

    func discoverSSHKeys() {
        guard !busy else { return }
        let configuration = configuration
        let revision = configurationRevision
        clearDiscoveredKeys()
        busy = true
        errorMessage = nil
        Task { @MainActor [weak self] in
            guard let self else { return }
            defer { self.busy = false; self.runNextOperation() }
            do {
                _ = try SSHKeyDiscovery.serverOrigin(configuration.serverURL)
                let candidates = try await Task.detached {
                    try SSHKeyDiscovery.localCandidates(preferredAgentSocket: configuration.sshAgentSocket)
                }.value
                let eligible = try await SSHKeyDiscovery.eligibleCandidates(
                    candidates, serverURL: configuration.serverURL)
                guard self.configurationRevision == revision else { return }
                self.sshKeys = eligible
                self.selectedSSHKey =
                    eligible.first(where: { $0.fingerprint == configuration.credentialFingerprint })?.id
                    ?? (eligible.count == 1 ? eligible.first?.id : nil)
                self.keyDiscoveryMessage =
                    eligible.isEmpty
                    ? "No matching key found. Check the loaded SSH keys and the server’s enrolled or synchronized public keys."
                    : "Found \(eligible.count) accepted key\(eligible.count == 1 ? "" : "s"). Choose Connect to verify and save."
            } catch {
                if self.configurationRevision == revision { self.errorMessage = error.localizedDescription }
            }
        }
    }

    func connectSSHKey() {
        guard let candidate = sshKeys.first(where: { $0.id == selectedSSHKey }) else { return }
        let serverURL = configuration.serverURL
        connect {
            let support = try FileManager.default.url(
                for: .applicationSupportDirectory, in: .userDomainMask, appropriateFor: nil, create: true)
            return try candidate.configuration(
                serverURL: serverURL,
                directory: support.appendingPathComponent("Scratchpad/public-keys", isDirectory: true))
        }
    }

    private func connect(_ proposed: @escaping @Sendable () throws -> ServiceConfiguration) {
        let revision = configurationRevision
        verified = nil
        let client = ServiceClient(timeout: ServiceClient.timeout(for: "verify_connection"))
        perform(
            {
                let configuration = try proposed()
                let verification = try client.call(
                    "verify_connection", body: ConfigurationBody(configuration: configuration), as: VerifyResult.self)
                return ConnectedKey(configuration: configuration, verification: verification)
            },
            completion: { result in
                self.savedConfiguration = result.configuration
                self.refresh()
                guard self.configurationRevision == revision else { return }
                self.clearDiscoveredKeys()
                self.configuration = result.configuration
                self.verified = result.verification
            },
            onFailure: { _ in
                self.refresh()
            })
    }
    func setLifecycle(_ operation: String) {
        let revision = beginLifecycleIntent(operation: operation)
        let client = ServiceClient(timeout: ServiceClient.timeout(for: operation))
        perform(
            { try client.call(operation, body: EmptyBody(), as: EmptyResponse.self) },
            completion: { _ in
                guard self.finishLifecycleIntent(revision, operation: operation, succeeded: true) else { return }
                if operation == "stop" {
                    self.incidentTracker.resetLocalSaveIncident()
                    self.recordIncidentEvents([])
                }
                self.refresh()
            },
            onFailure: { error in
                guard self.finishLifecycleIntent(revision, operation: operation, succeeded: false) else { return }
                self.errorMessage = error
                self.refresh()
            })
    }
    func startService() {
        let revision = beginStartIntent()
        do {
            startupProcess = try supervisor.start { [weak self] exitCode in
                Task { @MainActor [weak self] in
                    guard let self, self.isCurrentStartIntent(revision) else { return }
                    _ = self.observationRevision.finishStartFailure(revision)
                    self.persistLifecyclePolicy()
                    self.startupProcess = nil; self.activity = nil
                    self.errorMessage =
                        exitCode == 1
                        ? "The capture service exited during startup (code 1). Unlock the queue Keychain and check local queue access before retrying."
                        : "The capture service exited during startup (code \(exitCode)). Check its local configuration before retrying."
                    self.recordLocalSaveUnavailable()
                }
            }
            activity = "Starting the capture service…"
        } catch {
            _ = observationRevision.finishStartFailure(revision)
            persistLifecyclePolicy()
            startupProcess = nil; activity = nil
            errorMessage = error.localizedDescription
            recordLocalSaveUnavailable()
            return
        }

        Task { @MainActor [weak self] in
            for _ in 0..<20 {
                let outcome: OperationOutcome<ServiceStatus> = await Task.detached {
                    do {
                        return .success(try ServiceClient().status())
                    } catch { return .failure(error.localizedDescription) }
                }.value
                guard let self, self.isCurrentStartIntent(revision) else { return }
                if case .success(let status) = outcome {
                    if status.lifecycle == "running" || status.lifecycle == "paused" {
                        self.acceptServiceStatus(status)
                        _ = self.observationRevision.finishStart(revision)
                        self.persistLifecyclePolicy()
                        self.startupProcess = nil; self.activity = nil
                        self.errorMessage = nil
                    }
                    return
                }
                if case .failure = outcome {
                    try? await Task.sleep(for: .milliseconds(250))
                }
            }
            guard let self, self.isCurrentStartIntent(revision) else { return }
            _ = self.observationRevision.finishStartFailure(revision)
            self.persistLifecyclePolicy()
            self.startupProcess = nil; self.activity = nil
            self.errorMessage =
                "The capture service has not become available yet. Check queue Keychain unlock and local storage status."
            self.recordLocalSaveUnavailable()
        }
    }

    /// Stops the running service and starts the installed binary, so an upgrade
    /// takes effect without logging out. Queued captures stay in the local queue.
    func restartService() {
        let revision = beginLifecycleIntent(operation: "stop")
        let client = ServiceClient(timeout: ServiceClient.timeout(for: "stop"))
        activity = "Restarting the capture service…"
        perform(
            { try client.call("stop", body: EmptyBody(), as: EmptyResponse.self) },
            completion: { _ in
                guard self.finishLifecycleIntent(revision, operation: "stop", succeeded: true) else { return }
                Task { @MainActor [weak model = self] in
                    // Wait for the old process to release its socket before starting the new one.
                    for _ in 0..<40 {
                        let gone = await Task.detached {
                            (try? ServiceClient().call("status", body: EmptyBody(), as: ServiceStatus.self)) == nil
                        }.value
                        if gone { break }
                        try? await Task.sleep(for: .milliseconds(250))
                    }
                    model?.startService()
                }
            },
            onFailure: { error in
                self.activity = nil
                guard self.finishLifecycleIntent(revision, operation: "stop", succeeded: false) else { return }
                self.errorMessage = error
                self.refresh()
            })
    }

    private func recordLocalSaveUnavailable() {
        recordIncidentEvents(incidentTracker.observe(nil, serviceExpected: true))
    }

    private func acceptServiceStatus(_ value: ServiceStatus) {
        status = value
        statusObservedAt = .now
        observationRevision.observeLifecycle(value.lifecycle)
        persistLifecyclePolicy()
        recordIncidentEvents(
            incidentTracker.observe(
                value,
                serviceExpected: UserDefaults.standard.bool(forKey: "serviceExpectedToRun"),
                absenceSuppressed: UserDefaults.standard.bool(forKey: "serviceAbsenceSuppressed")
            ))
    }

    private func recordIncidentEvents(_ events: [IncidentEvent]) {
        UserDefaults.standard.set(incidentTracker.isLocalSaveIncidentActive, forKey: "localSaveIncidentActive")
        guard !events.isEmpty else { return }
        incidentDelivery.submit(events.map(\.notification))
    }

    private func currentObservationRevision() -> Int {
        let defaults = UserDefaults.standard
        observationRevision.synchronize(
            to: defaults.integer(forKey: "serviceLifecycleRevision"),
            serviceExpectedToRun: defaults.bool(forKey: "serviceExpectedToRun"),
            absenceSuppressed: defaults.bool(forKey: "serviceAbsenceSuppressed")
        )
        return observationRevision.value
    }

    private func beginLifecycleIntent(operation: String) -> Int {
        _ = currentObservationRevision()
        let revision = observationRevision.beginLifecycleIntent(operation: operation)
        persistLifecyclePolicy()
        return revision
    }

    private func beginStartIntent() -> Int {
        _ = currentObservationRevision()
        let revision = observationRevision.beginStartIntent()
        persistLifecyclePolicy()
        return revision
    }

    private func isCurrentObservation(_ revision: Int) -> Bool {
        _ = currentObservationRevision()
        return observationRevision.accepts(revision)
    }

    private func isCurrentStartIntent(_ revision: Int) -> Bool {
        _ = currentObservationRevision()
        return observationRevision.acceptsStartStatus(revision)
    }

    private func finishLifecycleIntent(_ revision: Int, operation: String, succeeded: Bool) -> Bool {
        _ = currentObservationRevision()
        let finished = observationRevision.finishLifecycle(revision, operation: operation, succeeded: succeeded)
        if finished { persistLifecyclePolicy() }
        return finished
    }

    private func persistLifecyclePolicy() {
        let defaults = UserDefaults.standard
        defaults.set(observationRevision.value, forKey: "serviceLifecycleRevision")
        defaults.set(observationRevision.serviceExpectedToRun, forKey: "serviceExpectedToRun")
        defaults.set(observationRevision.absenceSuppressed, forKey: "serviceAbsenceSuppressed")
    }

    func setStartAtLogin(_ value: Bool) {
        do { try supervisor.setStartAtLogin(value) } catch { errorMessage = error.localizedDescription }
    }

    private func perform<T: Decodable & Sendable>(
        _ operation: @escaping @Sendable () throws -> T,
        queueKey: String? = nil,
        completion: @escaping @MainActor (T) -> Void,
        onFailure: @escaping @MainActor (String) -> Void = { _ in }
    ) {
        guard !busy else {
            if let queueKey, let pending = queuedOperations.firstIndex(where: { $0.key == queueKey }) {
                queuedOperations.remove(at: pending)
            }
            queuedOperations.append(
                QueuedOperation(key: queueKey) { [weak self] in
                    self?.perform(operation, queueKey: queueKey, completion: completion, onFailure: onFailure)
                })
            return
        }
        busy = true
        errorMessage = nil
        Task { @MainActor [weak self] in
            let outcome: OperationOutcome<T> = await Task.detached {
                do { return .success(try operation()) } catch { return .failure(error.localizedDescription) }
            }.value
            guard let self else { return }
            switch outcome {
            case .success(let value): completion(value)
            case .failure(let message):
                self.errorMessage = message
                onFailure(message)
            }
            self.busy = false
            self.runNextOperation()
        }
    }

    private func runNextOperation() {
        guard !busy, !queuedOperations.isEmpty else { return }
        let next = queuedOperations.removeFirst()
        next.launch()
    }
}

struct EmptyResponse: Decodable, Sendable {}

private enum OperationOutcome<T: Sendable>: Sendable {
    case success(T)
    case failure(String)
}
