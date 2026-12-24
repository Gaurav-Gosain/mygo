package mobile

import (
	"testing"
	"time"

	"github.com/Gaurav-Gosain/mygo/v2/style"
	"github.com/Gaurav-Gosain/mygo/v2/ui"
)

const tick = 16 * time.Millisecond

// A finger catches a sheet where it shows on its way up, and it goes on from
// there as the finger lifts.
func TestSheetCaughtOnItsWay(t *testing.T) {
	open := ui.NewSignal(false)
	tt, top := sheetTester(open, []float32{0.8})
	open.Set(true)
	for y := top(); y < 0 || y > 420; y = top() {
		tt.Advance(tick)
	}
	was := top()
	tt.FingerDown(ui.Point{X: 200, Y: 700})
	tt.FingerMove(ui.Point{X: 200, Y: 690})
	if y := top(); y < was-20 || y > was+1 {
		t.Fatalf("caught at %v, it shows at %v", was, y)
	}
	held := top()
	advance(tt, 300*time.Millisecond)
	if y := top(); y != held {
		t.Errorf("held at %v, it went on to %v", held, y)
	}
	tt.FingerUp(ui.Point{X: 200, Y: 690})
	if y := top(); y < held-20 || y > held+1 {
		t.Errorf("let go at %v, it shows at %v", held, y)
	}
	advance(tt, 2*time.Second)
	if y := top(); !open.Peek() || y < 160 || y > 190 {
		t.Errorf("it rests at %v, open %v", y, open.Peek())
	}
}

// Thrown down, a sheet goes on at the speed of the finger, and the page under
// it takes a touch before it is gone.
func TestSheetThrown(t *testing.T) {
	open := ui.NewSignal(true)
	taps := 0
	in := ui.NewSignal[float32](0)
	tt := ui.NewTester(func() {
		ui.Box().Style(style.Width(style.Fill), style.Height(style.Fill)).OnClick(func() { taps++ })
		Sheet(open, SheetOptions{Detents: []float32{0.9}, Shown: in}, func() {})
	}, 400, 800)
	advance(tt, 2*time.Second)
	if v := in.Peek(); v != 1 {
		t.Fatalf("open, it shows %v of itself", v)
	}
	tt.FingerDown(ui.Point{X: 200, Y: 120})
	for i := range 6 {
		tt.FingerMove(ui.Point{X: 200, Y: 120 + 24*float32(i+1)})
	}
	before := in.Peek()
	tt.FingerUp(ui.Point{X: 200, Y: 264})
	if open.Peek() {
		t.Fatal("thrown down, it stays")
	}
	if step := (before - in.Peek()) * 720; step < 16 || step > 60 {
		t.Errorf("the first frame took it %v on, and the finger went 24 a frame", step)
	}
	tt.FingerDown(ui.Point{X: 200, Y: 60})
	tt.FingerUp(ui.Point{X: 200, Y: 60})
	if taps != 1 {
		t.Errorf("%d touches reached the page while it left", taps)
	}
	advance(tt, 2*time.Second)
	if v := in.Peek(); v != 0 || tt.FrameRequested() {
		t.Errorf("gone, it shows %v of itself, and asks for frames: %v", v, tt.FrameRequested())
	}
}

// A sheet that grows as it shows keeps its top where it is and goes up from
// there.
func TestSheetGrowsWithoutAJump(t *testing.T) {
	open, tall := ui.NewSignal(true), ui.NewSignal[float32](0.3)
	tt := ui.NewTester(func() {
		Sheet(open, SheetOptions{DetentsFunc: func() []float32 { return []float32{tall.Get()} }}, func() {
			ui.Box().Style(style.Width(style.Fill), style.Grow(1)).Label("content")
		})
	}, 400, 800)
	advance(tt, 2*time.Second)
	last, _ := tt.Find("content")
	for _, to := range []float32{0.7, 0.4} {
		tall.Set(to)
		for range 60 {
			tt.Advance(tick)
			now, _ := tt.Find("content")
			if d := now.Y - last.Y; d > 60 || d < -60 {
				t.Fatalf("to %v, it jumped by %v in a frame", to, d)
			}
			last = now
		}
	}
}

// With less motion asked for, a sheet fades in where it rests.
func TestSheetFadesWithLessMotion(t *testing.T) {
	open := ui.NewSignal(false)
	tt, top := sheetTester(open, []float32{0.5})
	tt.SetReduceMotion(true)
	open.Set(true)
	tt.Advance(tick)
	first := top()
	if !tt.Animating() {
		t.Error("it does not fade")
	}
	advance(tt, time.Second)
	if y := top(); y != first {
		t.Errorf("it moved from %v to %v", first, y)
	}
}

// A long press plays one haptic.
func TestHapticsOfALongPress(t *testing.T) {
	held := 0
	tt := ui.NewTester(func() {
		ui.Box().Style(style.Width(200), style.Height(200)).OnLongPress(func() { held++ })
	}, 400, 800)
	tt.FingerDown(ui.Point{X: 50, Y: 50})
	advance(tt, time.Second)
	tt.FingerUp(ui.Point{X: 50, Y: 50})
	if got := tt.Haptics(); held != 1 || len(got) != 1 || got[0] != "medium" {
		t.Errorf("held %d times, haptics %q", held, got)
	}
}
