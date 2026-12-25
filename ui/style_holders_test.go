package ui

import (
	"bytes"
	"testing"

	"github.com/Gaurav-Gosain/mygo/v2/style"
)

// TestDragLookKeptAtRest checks that a DragLook outlives a rest of the
// style table: the element does not hold it, only its drag source. The
// slot was swept, and cut off the table's end, which a drag after it
// read past.
func TestDragLookKeptAtRest(t *testing.T) {
	drag := func(rest bool) []byte {
		many := NewSignal(true)
		tt := NewTester(func() {
			Column().Style(style.Padding(20)).Children(func() {
				Show(many.Get, func() {
					for i := range 600 {
						Box().Style(style.Width(float32(i)+0.5), style.Height(0.25))
					}
				})
				tcBox("Source", 100, 40).Drag("row").DragLook(style.Opacity(1), style.Background(style.RGB(250, 120, 0)), style.Radius(7))
			})
		}, 400, 400)
		many.Set(false)
		tt.Frame()
		if rest {
			tt.e.restStyles()
			if n := len(tt.e.styles.list); n > 256 {
				t.Fatalf("not packed: %d slots", n)
			}
		}
		src := tcRect(tt, "Source")
		tt.Press(Point{src.X + 20, src.Y + 20}, 0)
		tt.MoveTo(Point{src.X + 60, src.Y + 130})
		if rest {
			tt.e.restStyles() // while it drags
		}
		tt.Frame()
		return tt.Image().Pix
	}
	if !bytes.Equal(drag(true), drag(false)) {
		t.Error("after a rest, the copy dragged does not paint with its DragLook")
	}
}

// TestQuietRestWithDragSource checks that a window with something to drag
// packs its styles in quiet frames too, though none while it drags.
func TestQuietRestWithDragSource(t *testing.T) {
	many := NewSignal(true)
	tt := NewTester(func() {
		Column().Style(style.Padding(20)).Children(func() {
			tcBox("Source", 100, 40).Drag("row")
			Show(many.Get, func() {
				for i := range 600 {
					Box().Style(style.Width(float32(i)+0.5), style.Height(0.25))
				}
			})
		})
	}, 400, 400)
	src := tcRect(tt, "Source")
	tt.Press(Point{src.X + 20, src.Y + 20}, 0)
	tt.MoveTo(Point{src.X + 60, src.Y + 30})
	many.Set(false)
	for range 40 {
		tt.Frame()
	}
	if n := len(tt.e.styles.list); n < 600 {
		t.Fatalf("packed while it drags: %d slots", n)
	}
	tt.Release(Point{src.X + 60, src.Y + 30})
	for range 40 {
		tt.Frame()
	}
	if n := len(tt.e.styles.list); n > 256 {
		t.Fatalf("not packed after the drag: %d slots", n)
	}
}

// TestSpareStyleSlotSwept checks that a binding forgets the spare one of
// the two slots it makes its styles in once a sweep freed it: made again
// for another element until its generation comes round, it is that
// element's, which the binding's next style wrote over.
func TestSpareStyleSlotSwept(t *testing.T) {
	v := NewSignal(0)
	var lay, dyn Element
	tt := NewTester(func() {
		lay = Box().Style(style.Width(33), style.Height(7)).Style(style.Background(func() style.Color { return style.RGB(uint8(v.Get()), 10, 10) }))
		dyn = Box().Style(style.Dynamic(func() style.Attr { return style.Of(style.Width(float32(v.Get()+7)), style.Height(4)) }))
	}, 400, 400)
	e := tt.e
	e.insp = nil // the two slots are a window's without developer tools
	st := &e.styles
	was := map[uint32]bool{}
	for i := range 4 {
		v.Set(i + 1)
		tt.Frame()
		was[e.n(lay.id).app], was[e.n(dyn.id).app] = true, true
	}
	e.sweepStyles()
	var spare []uint32
	for id := range was {
		// The last id of a slot swept: the generation before its own.
		slot := id & styleSlotMask
		if !st.valid(id) && uint32(st.gens[slot]) == id>>styleSlotBits+1 && id != e.n(lay.id).app && id != e.n(dyn.id).app {
			spare = append(spare, id)
		}
	}
	if len(spare) < 2 {
		t.Fatalf("%d spare slots swept, not 2 or more", len(spare))
	}
	// Each is another binding's own now, under the id kept.
	made := map[uint32]cstyle{}
	for range st.free {
		var s cstyle
		s = resolved(style.Width(float32(1000+len(made))), style.Height(9))
		id := st.addOwn(&s)
		slot := id & styleSlotMask
		for _, x := range spare {
			if x&styleSlotMask == slot {
				st.gens[slot] = uint16(x >> styleSlotBits)
			}
		}
		made[slot] = s
	}
	for i := range 2 {
		v.Set(20 + i)
		tt.Frame()
	}
	for slot, s := range made {
		if !st.list[slot].equal(&s) {
			t.Errorf("a binding wrote over the style in slot %d, another's: width %v, not %v", slot, st.list[slot].Width, s.Width)
		}
	}
}
