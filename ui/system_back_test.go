package ui

import "testing"

// The system's back closes what is open, then goes back, and no element with
// the focus sees it as an Escape typed into it.
func TestSystemBackTypesNoEscape(t *testing.T) {
	var typed, back, closed int
	var menu, page *Signal[bool]
	tt := NewTester(func() {
		menu, page = NewSignal(true), NewSignal(true)
		Show(page, func() {
			Shortcut(0, KeyBack, func() { back++; page.Set(false) })
		})
		Show(menu, func() {
			Shortcut(0, KeyEscape, func() { closed++; menu.Set(false) })
		})
		Box().Focusable().AutoFocus().OnKey(func(KeyEvent) bool { typed++; return true })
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
