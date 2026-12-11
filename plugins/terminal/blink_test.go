package terminal

import (
	"testing"
	"time"

	"github.com/Gaurav-Gosain/mygo/v2/ui"
)

// TestBlinkStops checks that a blinking cursor stops after the desktop's
// caret blink timeout, as GTK's does, so that a terminal left alone sets
// no timer; and that a key, output that moves the cursor and the focus
// coming back each make it blink again.
//
// Ways it can go wrong, each checked below:
//   - the cursor never blinks;
//   - it stops in its off phase and stays hidden;
//   - a timer is still set after the timeout;
//   - a key, output that moves the cursor or the focus does not restart it;
//   - a negative timeout (GTK's G_MAXINT) stops it all the same.
func TestBlinkStops(t *testing.T) {
	loadLib(t)
	term, err := New(Options{Conn: newPipe()})
	if err != nil {
		t.Fatal(err)
	}
	defer term.Close()
	tt := newTester(func() { show(term) }, 400, 200)
	tt.SetPreferences(ui.Preferences{TextScale: 1, CaretBlinkTimeout: 3300 * time.Millisecond})
	term.Feed([]byte("$ "))
	tt.Frame()
	v := term.v

	blinks := func(what string) {
		t.Helper()
		tt.Advance(10 * time.Millisecond)
		on := v.blinkOff
		tt.Advance(blinkPeriod)
		if v.blinkOff == on {
			t.Fatalf("%s: the cursor did not blink", what)
		}
		tt.Advance(blinkPeriod)
		if v.blinkOff != on {
			t.Fatalf("%s: the cursor did not come back", what)
		}
	}
	settled := func(what string) {
		t.Helper()
		// 3.3 s ends in the off phase that starts at 3 s: without the
		// toggle that shows it the cursor would stay hidden.
		tt.Advance(4 * time.Second)
		if v.blinkOff {
			t.Errorf("%s: the cursor is off after the timeout", what)
		}
		if v.blinkTimer != nil {
			t.Errorf("%s: a blink timer is still set after the timeout", what)
		}
	}
	blinks("at first")
	settled("left alone")

	tt.Type("a")
	blinks("a key")
	settled("after a key")

	term.Feed([]byte("\r\n$ "))
	tt.Frame()
	blinks("output that moves the cursor")
	settled("after output")

	tt.SetFocused(false)
	tt.Frame()
	tt.SetFocused(true)
	tt.Frame()
	blinks("the focus")
	settled("after the focus")

	tt.SetPreferences(ui.Preferences{TextScale: 1, CaretBlinkTimeout: -1})
	tt.Type("b")
	tt.Advance(time.Minute)
	if v.blinkTimer == nil {
		t.Error("a negative timeout stopped the blinking")
	}
}
