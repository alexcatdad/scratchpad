import MenubarKit
import OSLog
import ScratchpadNative
import SwiftUI

private let windowLog = Logger(subsystem: "com.alexcatdad.scratchpad", category: "Windowing")

enum AppIdentity {
    static let isDevelopment = Bundle.main.bundleIdentifier == "com.alexcatdad.scratchpad.dev"
    static let displayName = isDevelopment ? "Scratchpad DEV" : "Scratchpad"
    // Release builds carry the full CalVer version in ReleaseVersion; development builds fall back.
    static let version =
        (Bundle.main.object(forInfoDictionaryKey: "ReleaseVersion") as? String)
        ?? (Bundle.main.object(forInfoDictionaryKey: "CFBundleShortVersionString") as? String)
    static let build = Bundle.main.object(forInfoDictionaryKey: "CFBundleVersion") as? String
    // The release tag people see, the same label the other menu-bar apps show.
    static var versionLabel: String { VersionLabel.of(.main) }
}

@main
enum ScratchpadEntry {
    @MainActor static func main() {
        if CommandLine.arguments.dropFirst().first == "--activate-service" {
            // LaunchServices may create this instance while the tray is open.
            // Never construct a second workspace or clear a deliberate stop.
            do {
                try ServiceSupervisor().activateOnDemand()
            } catch {
                exit(EXIT_FAILURE)
            }
            return
        }
        ScratchpadApp.main()
    }
}

struct ScratchpadApp: App {
    @StateObject private var model = AppModel()
    @Environment(\.openWindow) private var openWindow
    private let trayIcon = TrayIconLoader.load(
        resourcesDirectory: Bundle.main.resourceURL, baseName: "ScratchpadTrayIcon")

    var body: some Scene {
        Window("Scratchpad Settings", id: "workspace") {
            WorkspaceView()
                .environmentObject(model)
                .frame(minWidth: 480, minHeight: 450)
        }
        .defaultSize(width: 560, height: 540)
        .commands {
            CommandGroup(replacing: .appSettings) {
                Button("Settings…") { showWorkspace(.general, model: model, openWindow: openWindow) }
                    .keyboardShortcut(",")
            }
        }

        MenuBarExtra {
            MenuContent()
                .environmentObject(model)
                .onAppear {
                    model.refresh()
                    if model.status != nil { model.loadConfiguration() }
                }
        } label: {
            TrayLabel(
                icon: trayIcon,
                fallbackSymbol: "note.text",
                status: model.presentation.status,
                appName: "Scratchpad",
                isDevelopment: AppIdentity.isDevelopment
            )
            .onAppear { model.refresh() }
            .onDisappear { windowLog.info("Tray label disappeared") }
        }
        .menuBarExtraStyle(.window)
    }
}

@MainActor
func showWorkspace(_ page: WorkspacePage, model: AppModel, openWindow: OpenWindowAction) {
    model.workspacePage = page
    openWindow(id: "workspace")
    // Let the tray button finish before assigning key-window status to the workspace.
    DispatchQueue.main.async {
        WorkspaceWindowPresentation.present()
        logWorkspaceState("workspace requested")
    }
}

@MainActor
private func logWorkspaceState(_ event: String) {
    let window = NSApp.windows.first { $0.identifier == WorkspaceWindowPresentation.identifier }
    windowLog.info(
        "\(event, privacy: .public): found=\(window != nil) visible=\(window?.isVisible ?? false) key=\(window?.isKeyWindow ?? false) active=\(NSApp.isActive) policy=\(NSApp.activationPolicy().rawValue)"
    )
}

/// Runs a status action from any surface, so the popover and the window behave the same.
@MainActor
func runStatusAction(_ action: StatusPresentation.Action, model: AppModel, openWindow: OpenWindowAction) {
    switch action {
    case .startService: model.startService()
    case .restartService: model.restartService()
    case .resumeSyncing: model.setLifecycle("resume_delivery")
    case .checkAgain: model.verifyConnection()
    case .reconnect: showWorkspace(.connection, model: model, openWindow: openWindow)
    case .showDiagnostics: showWorkspace(.general, model: model, openWindow: openWindow)
    }
}

struct MenuContent: View {
    @EnvironmentObject private var model: AppModel
    @Environment(\.openWindow) private var openWindow
    /// Where the version label is read from; fixtures pass their own.
    var bundle: Bundle = .main

    var body: some View {
        let p = model.presentation
        MenubarPanel {
            StatusHeader(p.status, detailOverride: model.activity)
            StatusRowsTile(p.rows)

            if let dashboard = model.dashboardURL {
                PrimaryActionButton("Open Dashboard") { NSWorkspace.shared.open(dashboard) }
            } else if p.action != .reconnect && model.status != nil {
                Button("Set Up Connection…") { showWorkspace(.connection, model: model, openWindow: openWindow) }
            }

            if let action = p.action, let title = p.actionTitle {
                Button(title) { runStatusAction(action, model: model, openWindow: openWindow) }
                    .disabled(model.activity != nil)
            }
            if let message = model.errorMessage {
                PanelNotice(message)
            }

            MenuSection(
                quitTitle: "Quit Scratchpad",
                quitHelp: "Closes the menu bar app. The capture service keeps saving captures."
            ) {
                if model.status?.lifecycle == "running" {
                    Button("Pause Syncing") { model.setLifecycle("pause_delivery") }
                } else if model.status?.lifecycle == "paused", p.action != .resumeSyncing {
                    Button("Resume Syncing") { model.setLifecycle("resume_delivery") }
                }
                if let state = model.status?.lifecycle, ["running", "paused"].contains(state),
                    p.action != .restartService
                {
                    Button("Restart Service") { model.restartService() }.disabled(model.activity != nil)
                }
                Button("Settings…") { showWorkspace(.general, model: model, openWindow: openWindow) }
            }

            VersionFooter(bundle: bundle)
        }
    }
}
