import Foundation
import MenubarKit

/// One description of the capture service's state, shared by the menu bar,
/// the window sidebar and Overview so every surface uses the same words.
/// Tones and rows are MenubarKit's, so the tray and panel read them directly.
public struct StatusPresentation: Equatable, Sendable {
    public enum Action: Equatable, Sendable {
        case startService, restartService, resumeSyncing, checkAgain, reconnect, showDiagnostics
    }

    public typealias Tone = StatusTone
    public typealias Row = MenubarStatusRow

    public let tone: Tone
    /// The short status word, as used in the window sidebar.
    public let word: String
    public let headline: String
    public let detail: String
    public let action: Action?
    public let rows: [Row]

    /// The status shared with MenubarKit's tray label and panel header.
    public var status: MenubarStatus { MenubarStatus(tone: tone, word: word, headline: headline, detail: detail) }

    public var actionTitle: String? {
        switch action {
        case .startService: "Start Capture Service"
        case .restartService: "Restart Capture Service"
        case .resumeSyncing: "Resume Syncing"
        case .checkAgain: "Try Again Now"
        case .reconnect: "Reconnect…"
        case .showDiagnostics: "Show Diagnostics"
        case nil: nil
        }
    }

    public init(status: ServiceStatus?, update: ServiceUpdateState, now: Date = .now) {
        guard let status else {
            self.init(
                tone: .off, word: "Not running", headline: "Capture service not running",
                detail: "AI tools cannot save memory until it starts.", action: .startService,
                rows: [
                    Row(title: "Capture service", value: "Not running", tone: .off),
                    Row(title: "Server", value: "Not checked", tone: .off),
                ])
            return
        }
        let waiting = status.pending
        let pendingEvents = status.pendingAgentEvents ?? 0
        let heldEvents = status.heldAgentEvents ?? 0
        let pendingWork = status.pendingWork ?? 0
        let heldWork = status.heldWork ?? 0
        let rejectedWork = status.rejectedWork ?? 0
        let waitingRow = Row(
            title: "Waiting to sync",
            value: waiting == 0 ? "None" : Self.captures(waiting),
            tone: waiting == 0 ? .ok : .warning)
        let serviceRow: Row
        switch status.lifecycle {
        case "running": serviceRow = Row(title: "Capture service", value: "Running", tone: .ok)
        case "paused": serviceRow = Row(title: "Capture service", value: "Syncing paused", tone: .warning)
        case "quiescing": serviceRow = Row(title: "Capture service", value: "Restarting", tone: .off)
        default: serviceRow = Row(title: "Capture service", value: "Stopped", tone: .off)
        }
        let connection =
            status.configured == false ? "unconfigured" : status.connection?.effectiveState(at: now) ?? "unknown"
        let serverRow: Row
        switch connection {
        case "unconfigured": serverRow = Row(title: "Server", value: "Not configured", tone: .off)
        case "connected": serverRow = Row(title: "Server", value: "Connected", tone: .ok)
        case "connectivity": serverRow = Row(title: "Server", value: "Unreachable", tone: .warning)
        case "authentication", "credential_changed":
            serverRow = Row(title: "Server", value: "Sign-in needed", tone: .error)
        case "server_incompatible": serverRow = Row(title: "Server", value: "Needs an update", tone: .error)
        default: serverRow = Row(title: "Server", value: "Checking", tone: .off)
        }
        var rows = [serviceRow, serverRow, waitingRow]
        if status.rejected > 0 {
            rows.append(Row(title: "Failed deliveries", value: Self.captures(status.rejected), tone: .warning))
        }
        if status.blocked > 0 {
            rows.append(Row(title: "Blocked", value: Self.captures(status.blocked), tone: .warning))
        }
        if status.needsSelection > 0 {
            rows.append(Row(title: "Missing project", value: Self.captures(status.needsSelection), tone: .warning))
        }
        if pendingEvents > 0 || heldEvents > 0 {
            rows.append(
                Row(title: "Agent events", value: "\(pendingEvents) pending · \(heldEvents) held", tone: .warning))
        }
        if pendingWork > 0 || heldWork > 0 {
            rows.append(Row(title: "Work updates", value: "\(pendingWork) pending · \(heldWork) held", tone: .warning))
        }
        if rejectedWork > 0 {
            rows.append(Row(title: "Rejected updates", value: "\(rejectedWork)", tone: .error))
        }

        if status.lifecycle == "stopped" {
            self.init(
                tone: .off, word: "Stopped", headline: "Capture service stopped",
                detail: "AI tools cannot save memory until you start it.", action: .startService, rows: rows)
        } else if status.lifecycle == "quiescing" {
            self.init(
                tone: .off, word: "Restarting", headline: "Capture service restarting",
                detail: "Captures already saved on this Mac are kept.", action: nil, rows: rows)
        } else if !status.keyAvailable || status.storageAvailable == false {
            self.init(
                tone: .error, word: "Cannot save", headline: "Cannot save on this Mac",
                detail: status.keyAvailable
                    ? "The local capture storage is unavailable."
                    : "The capture queue key is locked. Unlock your login keychain.",
                action: nil, rows: rows)
        } else if case .restartNeeded(let running) = update {
            self.init(
                tone: .update, word: "Finish update", headline: "Update installed",
                detail: "The capture service is still running \(running). Restarting keeps every queued capture.",
                action: .restartService, rows: rows)
        } else if status.configured == false {
            self.init(
                tone: .warning, word: "Set up", headline: "Connect Scratchpad",
                detail: "Choose a server and SSH key before saving captures or agent events.",
                action: .reconnect, rows: rows)
        } else if status.lifecycle == "paused" {
            self.init(
                tone: .warning, word: "Paused", headline: "Syncing paused",
                detail: "Captures are saved on this Mac and sync when you resume.", action: .resumeSyncing, rows: rows)
        } else {
            switch connection {
            case "connectivity":
                self.init(
                    tone: .warning, word: "Unreachable", headline: "Saving on this Mac",
                    detail: waiting == 0
                        ? "The server is unreachable. New captures sync when it is back."
                        : "The server is unreachable. \(Self.captures(waiting)) waiting to retry.",
                    action: .checkAgain, rows: rows)
            case "authentication", "credential_changed":
                self.init(
                    tone: .error, word: "Sign-in needed", headline: "Reconnect to keep syncing",
                    detail: "Check the SSH agent, loaded key and server enrollment. Captures are still saved here.",
                    action: .reconnect, rows: rows)
            case "server_incompatible":
                self.init(
                    tone: .error, word: "Server outdated", headline: "Server needs an update",
                    detail: "Captures are saved on this Mac until the server is updated.", action: nil, rows: rows)
            case "connected":
                if status.rejected > 0 {
                    self.init(
                        tone: .warning, word: "Delivery failed",
                        headline: status.rejected == 1 ? "1 failed delivery" : "\(status.rejected) failed deliveries",
                        detail: "The server rejected these captures. New captures still sync automatically.",
                        action: .showDiagnostics, rows: rows)
                } else if status.blocked > 0 {
                    self.init(
                        tone: .warning, word: "Blocked", headline: "\(Self.captures(status.blocked)) blocked",
                        detail: "Delivery is on hold. The affected captures are saved on this Mac.",
                        action: .showDiagnostics, rows: rows)
                } else if status.needsSelection > 0 {
                    self.init(
                        tone: .warning, word: "Missing project", headline: "Choose a project",
                        detail: "Scratchpad couldn’t identify the destination project.",
                        action: .showDiagnostics, rows: rows)
                } else if rejectedWork > 0 || heldWork > 0 {
                    self.init(
                        tone: .warning, word: "Review work", headline: "Work updates need review",
                        detail: "Check the saved connection and current task version before resubmitting changes.",
                        action: nil, rows: rows)
                } else if heldEvents > 0 {
                    self.init(
                        tone: .warning, word: "Events held", headline: "Agent events held locally",
                        detail: "These events belong to another connection or have no recorded destination.",
                        action: nil, rows: rows)
                } else if pendingEvents > 0 || pendingWork > 0 {
                    self.init(
                        tone: .warning, word: "Sync pending", headline: "Local updates waiting",
                        detail: "The server is connected. Delivery is pending.",
                        action: nil, rows: rows)
                } else {
                    self.init(
                        tone: .ok, word: "Connected", headline: "Saving and syncing",
                        detail: status.pending == 0
                            ? "Every capture has reached the server."
                            : "\(Self.captures(status.pending)) syncing now.",
                        action: nil, rows: rows)
                }
            default:
                self.init(
                    tone: .off, word: "Checking", headline: "Checking the server",
                    detail: "Waiting for a recent connection check.", action: nil, rows: rows)
            }
        }
    }

    init(tone: Tone, word: String, headline: String, detail: String, action: Action?, rows: [Row]) {
        self.tone = tone
        self.word = word
        self.headline = headline
        self.detail = detail
        self.action = action
        self.rows = rows
    }

    static func captures(_ count: Int) -> String { count == 1 ? "1 capture" : "\(count) captures" }
}
