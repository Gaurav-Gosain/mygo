//go:build darwin && !ios

package darwin

import (
	"fmt"
	"hash/fnv"
	"slices"
	"sort"

	"github.com/Gaurav-Gosain/mygo/internal/platform"
)

// The action identifiers UNNotificationResponse gives for a click on the
// notification and for its dismissal.
const (
	unDefaultAction = "com.apple.UNNotificationDefaultActionIdentifier"
	unDismissAction = "com.apple.UNNotificationDismissActionIdentifier"
)

// UNNotificationActionOptions.
const (
	unActionAuthenticationRequired = 1 << 0
	unActionDestructive            = 1 << 1
	unActionForeground             = 1 << 2
)

// interruptionLevel is the UNNotificationInterruptionLevel of a level.
func interruptionLevel(l platform.NotificationLevel) int {
	switch l {
	case platform.NotificationPassive:
		return 0
	case platform.NotificationTimeSensitive:
		return 2
	}
	return 1
}

// categoryID names a set of actions. The system ties actions to a
// notification through a category, so each distinct set gets one, named
// by a hash of the set, and the same set always gets the same name: the
// categories of an earlier run then still match its notifications.
func categoryID(actions []platform.NotificationAction) string {
	h := fnv.New64a()
	for _, a := range actions {
		fmt.Fprintf(h, "%q %q %t %t %t %t %q %q\n", a.ID, a.Title, a.Destructive, a.Foreground,
			a.Authenticate, a.Input, a.Placeholder, a.Button)
	}
	return fmt.Sprintf("mygo.actions.%016x", h.Sum64())
}

// notificationCategory registers the category of a set of actions with
// the notification center, if it is new, and returns its identifier. The
// center holds one list of categories for the app, which
// setNotificationCategories replaces, so the backend keeps the categories
// of this run and gives the whole list each time one is added.
func (b *Backend) notificationCategory(actions []platform.NotificationAction) string {
	if !hasClass("UNNotificationCategory") {
		return ""
	}
	ident := categoryID(actions)
	if b.notifyCategories == nil {
		b.notifyCategories = map[string]id{}
	}
	if _, ok := b.notifyCategories[ident]; ok {
		return ident
	}
	var acts []id
	for _, a := range actions {
		opts := 0
		if a.Authenticate {
			opts |= unActionAuthenticationRequired
		}
		if a.Destructive {
			opts |= unActionDestructive
		}
		if a.Foreground {
			opts |= unActionForeground
		}
		var act id
		if a.Input {
			act = send(class("UNTextInputNotificationAction"),
				"actionWithIdentifier:title:options:textInputButtonTitle:textInputPlaceholder:",
				uintptr(nsString(a.ID)), uintptr(nsString(a.Title)), uintptr(opts),
				uintptr(nsString(a.Button)), uintptr(nsString(a.Placeholder)))
		} else {
			act = send(class("UNNotificationAction"), "actionWithIdentifier:title:options:",
				uintptr(nsString(a.ID)), uintptr(nsString(a.Title)), uintptr(opts))
		}
		acts = append(acts, act)
	}
	cat := send(class("UNNotificationCategory"), "categoryWithIdentifier:actions:intentIdentifiers:options:",
		uintptr(nsString(ident)), uintptr(nsArray(acts...)), uintptr(nsArray()), 0)
	b.notifyCategories[ident] = retain(cat)
	keys := make([]string, 0, len(b.notifyCategories))
	for k := range b.notifyCategories {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	all := make([]id, 0, len(keys))
	for _, k := range slices.Compact(keys) {
		all = append(all, b.notifyCategories[k])
	}
	set := send(class("NSSet"), "setWithArray:", uintptr(nsArray(all...)))
	send(notificationCenter(), "setNotificationCategories:", uintptr(set))
	return ident
}
