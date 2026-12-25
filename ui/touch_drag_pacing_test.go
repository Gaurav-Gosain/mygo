package ui

import (
	"testing"
	"time"

	"github.com/Gaurav-Gosain/mygo/v2/internal/platform"
)

// TestFingerDragFrameAheadPacing checks that a finger whose moves the app
// follows itself draws at each refresh where the frames are asked for
// asynchronously (asyncIOSHost, whose turns are Android's Choreographer's
// too), and that a finger that rests asks for no frame. Over an element that
// only hears OnTouch the finger pans as well, and a pan asks until it lifts.
func TestFingerDragFrameAheadPacing(t *testing.T) {
	for _, tc := range []struct {
		name string
		pans bool
		hear func(el Element, moved func(y float32)) Element
	}{
		{"OnTouch", true, func(el Element, moved func(float32)) Element {
			return el.OnTouch(func(tc Touch) { moved(tc.Y) })
		}},
		{"OnPointer", false, func(el Element, moved func(float32)) Element {
			return el.OnPointer(func(ev PointerEvent) { moved(ev.Y) })
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var box Element
			var y, drawn float32
			tt := phoneTester(nil, func() {
				box = Box().Style(fillStyle).Draw(func(*Painter, Rect) { drawn = y })
				tc.hear(box, func(at float32) {
					y = at
					box.Repaint()
				})
			}, 400, 800)
			h := &asyncIOSHost{testHost: tt.h, paused: true}
			tt.e.host = h
			tt.Advance(time.Second)
			h.pending, h.wireRequests, h.frameWanted = false, 0, false

			finger := func(pointer, touch platform.SurfaceEventKind, y float32) {
				tt.e.event(platform.SurfaceEvent{Kind: touch, ID: 1, X: 200, Y: float64(y), Touch: true, Pointer: platform.PointerTouch})
				tt.e.event(platform.SurfaceEvent{Kind: pointer, X: 200, Y: float64(y), Touch: true, Pointer: platform.PointerTouch})
			}
			finger(platform.PointerDown, platform.TouchDown, 100)
			h.drainWireToMain()

			const refresh = time.Second / 60
			at := float32(100)
			turn := func(moves bool) (drew bool) {
				wanted := h.frameWanted
				h.frameWanted = false
				if moves {
					at += 5
					finger(platform.PointerMove, platform.TouchMove, at)
				}
				if wanted {
					h.pending = false
					tt.frameAt(tt.now.Add(refresh))
				} else {
					tt.now = tt.now.Add(refresh)
				}
				h.drainWireToMain()
				return wanted
			}
			for range 3 {
				turn(true)
			}
			missed := 0
			for range 60 {
				if !turn(true) {
					missed++
				}
			}
			if missed > 0 {
				t.Errorf("%d of 60 refreshes had no frame while the finger moved", missed)
			}
			if drawn != y {
				t.Errorf("the last frame shows the finger at %v, not at %v", drawn, y)
			}
			for range 10 {
				turn(false)
			}
			if turn(false) && !tc.pans {
				t.Error("a finger that rests still asks for frames")
			}
			finger(platform.PointerUp, platform.TouchUp, at)
			tt.Advance(time.Second)
			if tt.FrameRequested() {
				t.Error("frames are asked for after the finger lifted")
			}
		})
	}
}
