import Foundation
import UserNotifications

/// Manages APNs registration and lock-screen interactive PreToolUse approval actions.
/// Mirrors `cove serve`'s future APNs payload schema (`category: COVE_APPROVAL`).
@MainActor
public final class CoveNotificationManager: NSObject, UNUserNotificationCenterDelegate {
    public static let approvalCategoryID = "COVE_APPROVAL"
    public static let actionApproveID = "APPROVE_ONCE"
    public static let actionDenyID = "DENY_TOOL"

    public var onApprovalAction: ((String, ApprovalDecision) -> Void)?
    public var onOpenThread: ((String) -> Void)?
    public private(set) var apnsDeviceTokenHex: String?

    public func configureCategories() {
        let approve = UNNotificationAction(
            identifier: Self.actionApproveID,
            title: "允许执行",
            options: [.authenticationRequired]
        )
        let deny = UNNotificationAction(
            identifier: Self.actionDenyID,
            title: "拒绝",
            options: [.destructive]
        )
        let category = UNNotificationCategory(
            identifier: Self.approvalCategoryID,
            actions: [approve, deny],
            intentIdentifiers: [],
            options: [.customDismissAction]
        )
        let center = UNUserNotificationCenter.current()
        center.setNotificationCategories([category])
        center.delegate = self
    }

    public func requestAuthorization() async -> Bool {
        do {
            return try await UNUserNotificationCenter.current().requestAuthorization(options: [.alert, .badge, .sound])
        } catch {
            return false
        }
    }

    public func didRegisterForRemoteNotifications(deviceToken: Data) {
        apnsDeviceTokenHex = deviceToken.map { String(format: "%02x", $0) }.joined()
    }

    /// Schedules a local preview notification matching the exact APNs approval payload
    /// so lock-screen Allow/Deny interactions can be tested directly on simulator or device.
    public func schedulePreviewApprovalNotification(gate: ApprovalGate) {
        let content = UNMutableNotificationContent()
        content.title = "\(gate.provider.displayName) 请求执行命令"
        content.subtitle = "\(gate.repoName) · \(gate.branch)"
        content.body = "$ \(gate.command)"
        content.sound = .default
        content.categoryIdentifier = Self.approvalCategoryID
        content.userInfo = [
            "approval_id": gate.id,
            "thread_id": gate.threadID
        ]

        let trigger = UNTimeIntervalNotificationTrigger(timeInterval: 2, repeats: false)
        let request = UNNotificationRequest(identifier: "cove-preview-\(gate.id)", content: content, trigger: trigger)
        UNUserNotificationCenter.current().add(request)
    }

    nonisolated public func userNotificationCenter(
        _ center: UNUserNotificationCenter,
        willPresent notification: UNNotification
    ) async -> UNNotificationPresentationOptions {
        [.banner, .sound]
    }

    nonisolated public func userNotificationCenter(
        _ center: UNUserNotificationCenter,
        didReceive response: UNNotificationResponse
    ) async {
        let userInfo = response.notification.request.content.userInfo
        let approvalID = userInfo["approval_id"] as? String
        let threadID = userInfo["thread_id"] as? String
        let actionID = response.actionIdentifier

        await MainActor.run {
            switch actionID {
            case Self.actionApproveID:
                if let approvalID {
                    self.onApprovalAction?(approvalID, .approved)
                }
            case Self.actionDenyID:
                if let approvalID {
                    self.onApprovalAction?(approvalID, .denied)
                }
            case UNNotificationDefaultActionIdentifier:
                if let threadID {
                    self.onOpenThread?(threadID)
                }
            default:
                break
            }
        }
    }
}
