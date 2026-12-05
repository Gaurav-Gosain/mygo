//go:build !js

package mygo

import (
	"testing"

	"github.com/Gaurav-Gosain/mygo/v2/internal/platform"
)

// TestNotificationActionsReachTheBackend: the actions, with their
// options and reply fields, and the level reach the platform, and the
// options the app keeps are its own copy.
func TestNotificationActionsReachTheBackend(t *testing.T) {
	input := &NotificationInput{Placeholder: "Reply"}
	actions := []NotificationAction{
		{ID: "allow", Title: "Allow", Authenticate: true},
		{ID: "deny", Title: "Deny", Destructive: true},
		{ID: "open", Title: "Open", Foreground: true},
		{ID: "reply", Title: "Reply", Input: input},
	}
	n := NewNotification(NotificationOptions{ID: "ask:1", Title: "t", Actions: actions, Level: NotificationTimeSensitive})
	actions[0].Title = "changed"
	input.Placeholder = "changed"
	if err := n.Show(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(n.Close)
	got := fb.Notification("ask:1")
	if got == nil {
		t.Fatal("the notification did not reach the backend")
	}
	want := []platform.NotificationAction{
		{ID: "allow", Title: "Allow", Authenticate: true},
		{ID: "deny", Title: "Deny", Destructive: true},
		{ID: "open", Title: "Open", Foreground: true},
		{ID: "reply", Title: "Reply", Input: true, Placeholder: "Reply", Button: "Send"},
	}
	if len(got.Actions) != len(want) {
		t.Fatalf("%d actions, want %d", len(got.Actions), len(want))
	}
	for i := range want {
		if got.Actions[i] != want[i] {
			t.Errorf("action %d = %+v, want %+v", i, got.Actions[i], want[i])
		}
	}
	if got.Level != platform.NotificationTimeSensitive {
		t.Errorf("Level = %v, want time-sensitive", got.Level)
	}
}

// TestNotificationAction: an action reaches the notification's listeners
// and then the app's, with the text of a reply; an action of an earlier
// run reaches the app's only; a click is not an action.
func TestNotificationAction(t *testing.T) {
	n := showNotification(t, NotificationOptions{ID: "ask:2", Title: "t",
		Actions: []NotificationAction{{ID: "reply", Title: "Reply", Input: &NotificationInput{}}}})
	var order []string
	n.OnAction(func(action, text string) { order = append(order, "n:"+action+":"+text) })
	off := App.OnNotificationAction(func(id, action, text string) {
		order = append(order, "app:"+id+":"+action+":"+text)
	})
	defer off()
	onMain(func() { fb.PickNotificationAction("ask:2", "reply", "run the tests") })
	onMain(func() { fb.PickNotificationAction("earlier-run", "deny", "") })
	clickNotification(t, n)
	want := []string{"n:reply:run the tests", "app:ask:2:reply:run the tests", "app:earlier-run:deny:"}
	if len(order) != len(want) {
		t.Fatalf("got %q, want %q", order, want)
	}
	for i := range want {
		if order[i] != want[i] {
			t.Errorf("event %d = %q, want %q", i, order[i], want[i])
		}
	}
}

func TestNotificationActionNeedsAnID(t *testing.T) {
	for _, id := range []string{"", "default"} {
		func() {
			defer func() {
				if recover() == nil {
					t.Errorf("an action with ID %q did not panic", id)
				}
			}()
			NewNotification(NotificationOptions{Actions: []NotificationAction{{ID: id, Title: "x"}}})
		}()
	}
}
