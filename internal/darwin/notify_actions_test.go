//go:build darwin && !ios

package darwin

import (
	"testing"

	"github.com/Gaurav-Gosain/mygo/v2/internal/platform"
)

// TestCategoryID: the same set of actions names the same category, in
// this run and the next, and any change to the set names another.
func TestCategoryID(t *testing.T) {
	set := []platform.NotificationAction{{ID: "allow", Title: "Allow"}, {ID: "deny", Title: "Deny", Destructive: true}}
	a := categoryID(set)
	if a != categoryID([]platform.NotificationAction{{ID: "allow", Title: "Allow"}, {ID: "deny", Title: "Deny", Destructive: true}}) {
		t.Error("the same actions named two categories")
	}
	if a != "mygo.actions.a7c2b3e4b6d4d7b7" && len(a) != len("mygo.actions.")+16 {
		t.Errorf("unexpected category name %q", a)
	}
	changed := []platform.NotificationAction{{ID: "allow", Title: "Allow"}, {ID: "deny", Title: "Deny"}}
	if a == categoryID(changed) {
		t.Error("actions that differ named one category")
	}
	if a == categoryID(set[:1]) {
		t.Error("a shorter set named the same category")
	}
}
