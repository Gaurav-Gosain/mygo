import UIKit
import UserNotifications

/// The buttons of notifications (mygo.NotificationAction). The system ties
/// buttons to a notification by a category the app registered before, so each
/// set of buttons is a category, named by what it holds: the same set has the
/// same name in every run. Main thread.
enum NotificationActions {
    private static var made: [String: UNNotificationCategory] = [:]

    /// Registers the buttons of c, and calls then on the main thread with the
    /// name of their category, "" without buttons. Registering replaces the
    /// app's whole list: what notifications of an earlier run still show with
    /// stays in it.
    static func category(_ c: NotifyCall, then: @escaping (String) -> Void) {
        if c.actionIDs.isEmpty { return then("") }
        let name = self.name(c)
        if made[name] != nil { return then(name) }
        let center = UNUserNotificationCenter.current()
        center.getDeliveredNotifications { shown in
            let used = Set(shown.map(\.request.content.categoryIdentifier))
            center.getNotificationCategories { old in
                DispatchQueue.main.async {
                    made[name] = UNNotificationCategory(identifier: name, actions: actions(c), intentIdentifiers: [])
                    let kept = old.filter { used.contains($0.identifier) && made[$0.identifier] == nil }
                    center.setNotificationCategories(kept.union(made.values))
                    then(name)
                }
            }
        }
    }

    private static func name(_ c: NotifyCall) -> String {
        let parts = [c.actionIDs, c.actionTitles, c.actionFlags, c.actionPlaceholders, c.actionButtons]
        // FNV-1a: Swift's own hashes change with each run.
        var h: UInt64 = 0xcbf2_9ce4_8422_2325
        for b in parts.flatMap({ $0 + ["\u{1}"] }).joined(separator: "\u{0}").utf8 {
            h = (h ^ UInt64(b)) &* 0x100_0000_01b3
        }
        return "mygo.actions." + String(h, radix: 16)
    }

    private static func actions(_ c: NotifyCall) -> [UNNotificationAction] {
        c.actionIDs.indices.map { i in
            let flags = c.actionFlags[safe: i] ?? ""
            var options: UNNotificationActionOptions = []
            if flags.contains("d") { options.insert(.destructive) }
            if flags.contains("f") { options.insert(.foreground) }
            if flags.contains("a") { options.insert(.authenticationRequired) }
            let id = c.actionIDs[i], title = c.actionTitles[safe: i] ?? ""
            guard flags.contains("i") else { return UNNotificationAction(identifier: id, title: title, options: options) }
            return UNTextInputNotificationAction(identifier: id, title: title, options: options,
                                                 textInputButtonTitle: c.actionButtons[safe: i] ?? "",
                                                 textInputPlaceholder: c.actionPlaceholders[safe: i] ?? "")
        }
    }

    /// Sends the button the user picked to Go, without bringing the app to the
    /// front. iOS may stop the app as soon as the caller answers the system, so
    /// the app keeps running a little: long enough for Go to ask for more
    /// (Power.KeepRunning).
    static func picked(_ response: UNNotificationResponse) {
        let app = UIApplication.shared
        var task = UIBackgroundTaskIdentifier.invalid
        let end = {
            if task == .invalid { return }
            app.endBackgroundTask(task)
            task = .invalid
        }
        task = app.beginBackgroundTask(withName: "Notification action", expirationHandler: end)
        Go.send(Event.notificationAction(notificationID: response.notification.request.identifier,
                                         action: response.actionIdentifier,
                                         text: (response as? UNTextInputNotificationResponse)?.userText ?? ""))
        DispatchQueue.main.asyncAfter(deadline: .now() + 5, execute: end)
    }
}
