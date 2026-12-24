package ui

import (
	"testing"
	"time"

	"github.com/Gaurav-Gosain/mygo/v2/style"
)

// TestPressKey checks that a press clicks nothing once what it acts on is
// another: by a mouse, a finger, a finger whose press waits over what
// scrolls, and Space, with the key on the button or around it.
func TestPressKey(t *testing.T) {
	for _, on := range []string{"button", "around"} {
		for _, by := range []string{"mouse", "finger", "tap over a scroller", "space"} {
			for _, changes := range []bool{false, true} {
				at, clicks := NewSignal(1), 0
				tt := NewTester(func() {
					box := ScrollView().Style(style.Width(200), style.Height(100))
					if on == "around" {
						box.PressKey(at.Get)
					}
					box.Children(func() {
						b := ButtonBase().Style(style.Width(100), style.Height(60)).Label("Send").OnClick(func() { clicks++ })
						if on == "button" {
							b.PressKey(at.Get)
						}
						if by == "tap over a scroller" {
							Box().Style(style.Height(400), style.NoShrink(true))
						}
					})
				}, 200, 100)
				p := Point{50, 30}
				var up func()
				switch by {
				case "mouse":
					tt.Press(p, 0)
					up = func() { tt.Release(p) }
				case "space":
					if err := tt.Focus("Send"); err != nil {
						t.Fatal(err)
					}
					tt.e.spaceDown(tt.e.focused, false)
					up = func() { tt.e.spaceUp(true) }
				default:
					tt.FingerDown(p)
					up = func() { tt.FingerUp(p) }
				}
				if changes {
					at.Set(2)
				}
				tt.Frame()
				up()
				tt.Advance(time.Second)
				if want := map[bool]int{false: 1, true: 0}[changes]; clicks != want {
					t.Errorf("key on the %s, by %s, changing %v: %d clicks, not %d", on, by, changes, clicks, want)
				}
			}
		}
	}
}

// TestAPressStaysWithItsElement checks that a finger going down on a button
// that another takes the place of, before the press shows, clicks neither.
func TestAPressStaysWithItsElement(t *testing.T) {
	at, clicked := NewSignal(1), 0
	tt := NewTester(func() {
		ScrollView().Style(style.Width(200), style.Height(100)).Children(func() {
			DynamicOn(at.Get, func(n int) {
				ButtonBase().Style(style.Width(100), style.Height(60)).Label("Close").OnClick(func() { clicked = n })
			})
			Box().Style(style.Height(400), style.NoShrink(true))
		})
	}, 200, 100)
	p := Point{50, 30}
	tt.FingerDown(p)
	at.Set(2)
	tt.Frame()
	tt.FingerUp(p)
	tt.Advance(time.Second)
	if clicked != 0 {
		t.Errorf("a press on another button clicked %d", clicked)
	}
	tt.FingerDown(p)
	tt.FingerUp(p)
	tt.Advance(time.Second)
	if clicked != 2 {
		t.Errorf("a press of its own clicked %d", clicked)
	}
}
