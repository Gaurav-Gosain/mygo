package mobile

import (
	"testing"

	"github.com/Gaurav-Gosain/mygo/v2/internal/mobile/wire"
	"github.com/Gaurav-Gosain/mygo/v2/internal/platform"
)

// A finger comes as a touch, not as a mouse, and each finger also comes as
// a touch of its own, for the views that follow each (ui.Element.OnTouch).
func TestFingerIsTouch(t *testing.T) {
	b, h := startBackend(t)
	w, wh := surfaceWindow(t, b, h)
	finger := func(id int, phase string, x, y float64) {
		onMain(b, func() {
			w.s.touch(&wire.TouchEvent{ID: w.id, Pointer: id, Phase: phase, Kind: "touch", X: x, Y: y, Pressure: 0.25})
		})
	}
	finger(0, "down", 100, 100)
	finger(0, "move", 100, 140)
	finger(1, "down", 200, 100)
	finger(1, "move", 220, 100)
	finger(1, "up", 220, 100)
	finger(0, "up", 100, 140)
	finger(0, "down", 100, 100)
	finger(0, "cancel", 100, 100)

	wh.mu.Lock()
	defer wh.mu.Unlock()
	presses := 0
	for _, ev := range wh.events {
		switch ev.Kind {
		case platform.PointerDown, platform.PointerMove, platform.PointerUp:
			if ev.Pointer != platform.PointerTouch {
				t.Errorf("event %d of a finger says pointer %d, want PointerTouch", ev.Kind, ev.Pointer)
			}
			if ev.Kind == platform.PointerDown {
				presses++
				if ev.Pressure != 0.25 {
					t.Errorf("pressure %v", ev.Pressure)
				}
			}
		}
	}
	if presses != 2 {
		t.Errorf("%d presses, want 2", presses)
	}
	type step struct {
		kind platform.SurfaceEventKind
		id   uint64
		x, y float64
	}
	var got []step
	for _, ev := range wh.events {
		switch ev.Kind {
		case platform.TouchDown, platform.TouchMove, platform.TouchUp, platform.TouchCancel:
			got = append(got, step{ev.Kind, ev.ID, ev.X, ev.Y})
		}
	}
	want := []step{
		{platform.TouchDown, 0, 100, 100}, {platform.TouchMove, 0, 100, 140},
		{platform.TouchDown, 1, 200, 100}, {platform.TouchMove, 1, 220, 100}, {platform.TouchUp, 1, 220, 100},
		{platform.TouchUp, 0, 100, 140},
		{platform.TouchDown, 0, 100, 100}, {platform.TouchCancel, 0, 100, 100},
	}
	if len(got) != len(want) {
		t.Fatalf("touches %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("touch %d is %v, want %v", i, got[i], want[i])
		}
	}
}
