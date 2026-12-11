package ui

import "testing"

func TestAutoFocusTakesTextTypedBeforeTheFrame(t *testing.T) {
	open := NewSignal(false)
	first := NewSignal("")
	name := NewSignal("")
	tt := NewTester(func() {
		Column().Children(func() {
			TextInput(first).Label("First").OnKey(func(k KeyEvent) bool {
				if k.Key == KeyO && k.Mods == Ctrl {
					open.Set(true)
					return true
				}
				return false
			})
			Show(open.Get, func() {
				TextInput(name).Label("Name").AutoFocus()
			})
		})
	}, 400, 300)
	if err := tt.Focus("First"); err != nil {
		t.Fatal(err)
	}
	tt.Burst(func() {
		tt.Key(Ctrl, KeyO)
		tt.Type("ab")
	})
	if first.Get() != "" || name.Get() != "ab" {
		t.Fatalf("first %q, name %q: want the text in the dialog's field", first.Get(), name.Get())
	}
	if !tt.Focused("Name") {
		t.Fatal("the dialog's field does not have the focus")
	}
}
