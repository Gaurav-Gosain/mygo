package terminal

import (
	imgcolor "image/color"
	"testing"
	"time"

	"github.com/Gaurav-Gosain/mygo/v2/style"
	"github.com/Gaurav-Gosain/mygo/v2/ui"
)

// A copy sweeps a band of light over the copied cells and leaves them as
// they were when it ends. Less motion, or no CopyFlash, draws none.
func TestCopyFlash(t *testing.T) {
	loadLib(t)
	const sweep = 400 * time.Millisecond
	run := func(flash time.Duration, less bool) (before, mid, after imgcolor.RGBA) {
		term, err := New(Options{Conn: newPipe(), CopyOnSelect: CopyOnSelectClipboard, CopyFlash: flash,
			CopyFlashColor: style.RGBA(255, 255, 255, 0.8)})
		if err != nil {
			t.Fatal(err)
		}
		defer term.Close()
		term.Feed([]byte("hello world"))
		tt := newTester(func() { show(term) }, 400, 200)
		tt.SetPreferences(ui.Preferences{TextScale: 1, ReduceMotion: less})
		tt.Frame()
		x0, y0 := cellCenter(term, 0, 0)
		x1, y1 := cellCenter(term, 9, 0)
		mx, my := cellCenter(term, 5, 0)
		px := func() imgcolor.RGBA {
			img := tt.Image()
			s := float32(img.Bounds().Dx()) / 400
			return img.RGBAAt(int(mx*s), int((my+3)*s))
		}
		tt.Press(x0-2, y0)
		tt.Move(x1+2, y1)
		tt.Advance(time.Second)
		before = px()
		tt.Release(x1+2, y1)
		tt.Advance(sweep / 2)
		mid = px()
		tt.Advance(sweep)
		after = px()
		return
	}
	before, mid, after := run(sweep, false)
	if mid == before {
		t.Errorf("halfway through the sweep the cell is %v, as before the copy", mid)
	}
	if after != before {
		t.Errorf("after the sweep the cell is %v, want %v as before it", after, before)
	}
	for _, c := range []struct {
		name  string
		flash time.Duration
		less  bool
	}{{"less motion", sweep, true}, {"no CopyFlash", 0, false}} {
		before, mid, _ := run(c.flash, c.less)
		if mid != before {
			t.Errorf("%s: the copy drew a sweep, %v over %v", c.name, mid, before)
		}
	}
}
