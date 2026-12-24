package ui

import "testing"

// The system's back closes what is open, then goes back, and no element with
// the focus sees it as an Escape typed into it.
func TestSystemBackTypesNoEscape(t *testing.T) {
	var typed, back, closed int
	menu, page := true, true
	tt := NewTester(func(c *Context) {
		if page {
			c.OnWindowShortcut(0, KeyBack, func() { back++; page = false })
		}
		term := Box(c).Size(50, 50).Focusable().TextCaret(Rect{})
		term.ObserveInput(func(ev InputEvent) {
			if ev.Kind == InputKeyDown {
				typed++
			}
		})
		term.HandleInput(func(ev InputEvent) bool { return ev.Kind == InputKeyDown })
		term.Focus()
		if menu {
			c.OnWindowShortcut(0, KeyEscape, func() { closed++; menu = false })
		}
	}, 200, 200)
	tt.Frame()
	for i, want := range [][2]int{{1, 0}, {1, 1}} {
		if !tt.Back() || closed != want[0] || back != want[1] {
			t.Fatalf("back %d: closed %d, went back %d, want %v", i, closed, back, want)
		}
	}
	if tt.Back() {
		t.Error("back with nothing open does not leave the app")
	}
	if typed != 0 {
		t.Errorf("the element with the focus saw %d keys", typed)
	}
	tt.Key(0, KeyEscape)
	if typed != 1 {
		t.Errorf("a typed Escape reached it %d times", typed)
	}
}
