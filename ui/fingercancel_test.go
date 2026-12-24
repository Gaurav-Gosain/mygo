package ui

import "testing"

// A finger the system takes, or that a second one joins, ends the press it
// made without a drag: what the finger dragged stays where it was.
func TestCanceledFingerEndsNoDrag(t *testing.T) {
	for name, end := range map[string]func(*Tester){
		"taken":         func(tt *Tester) { tt.FingerCancel() },
		"second finger": func(tt *Tester) { tt.Finger(1).Down(20, 20) },
	} {
		t.Run(name, func(t *testing.T) {
			var moved float32
			ended, canceled := 0, 0
			tt := NewTester(func(c *Context) {
				b := Box(c).Size(200, 200)
				if dx, _, ok := b.Dragged(); ok {
					moved += dx
				}
				if _, _, ok := b.DragEnded(); ok {
					ended++
				}
				if b.PressCanceled() {
					canceled++
				}
			}, 200, 200)
			tt.FingerDown(50, 50)
			tt.Frame()
			tt.FingerMove(90, 50)
			tt.Frame()
			end(tt)
			tt.Frame()
			tt.Frame()
			if moved != 40 || ended != 0 || canceled != 1 {
				t.Errorf("moved %v, want 40; %d drags ended, want 0; %d presses canceled, want 1", moved, ended, canceled)
			}
		})
	}
}
