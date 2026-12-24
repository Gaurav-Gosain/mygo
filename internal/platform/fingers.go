package platform

import "math"

// Fingers makes the events of the fingers on a phone's or a tablet's screen
// out of what its system tells of each: the first finger is the pointer, a
// second pinches, a tap soon after another near it counts as a double tap,
// and each finger also comes as a touch of its own (TouchDown). The mobile
// backend and ui.Tester both make them here, so that a test sends a view
// what a phone does. The zero value, with Send set, has no finger down.
type Fingers struct {
	// Send gives an event to the content.
	Send func(SurfaceEvent)

	at        map[int][2]float64
	primary   int
	touching  bool
	pinchDist float64
	// tapX, tapY and tapTime are where and when the last tap ended.
	tapX, tapY, tapTime float64
	taps                int
}

// doubleTap is how soon after a tap, in seconds, and how near it, in DIPs,
// another counts with it.
const (
	doubleTapTime = 0.3
	doubleTapNear = 24
)

// Count is how many fingers are down.
func (f *Fingers) Count() int { return len(f.at) }

// Down is the finger id landing at x, y, pressing with pressure, from 0 to
// 1, or 0 where the system tells none, at time, in seconds.
func (f *Fingers) Down(id int, x, y, pressure, time float64) {
	if f.at == nil {
		f.at = map[int][2]float64{}
	}
	f.at[id] = [2]float64{x, y}
	f.touch(TouchDown, id, x, y, pressure)
	switch {
	case len(f.at) == 2:
		f.pinchDist = f.spread()
		if f.touching {
			// Pinching, not pressing: the press ends without a click.
			f.cancel()
		}
		return
	case len(f.at) > 2:
		return
	}
	f.primary, f.touching = id, true
	if time-f.tapTime < doubleTapTime && math.Hypot(x-f.tapX, y-f.tapY) < doubleTapNear {
		f.taps++
	} else {
		f.taps = 1
	}
	f.pointer(PointerMove, x, y, pressure, 0)
	f.pointer(PointerDown, x, y, pressure, f.taps)
}

// Move is the finger id moving to x, y.
func (f *Fingers) Move(id int, x, y, pressure float64) {
	was, ok := f.at[id]
	if !ok {
		return
	}
	f.at[id] = [2]float64{x, y}
	f.touch(TouchMove, id, x, y, pressure)
	if len(f.at) == 2 {
		if was == f.at[id] {
			// Android tells of every finger as one moves.
			return
		}
		d := f.spread()
		if f.pinchDist > 0 && d > 0 {
			cx, cy := f.center()
			f.pointer(PointerMove, cx, cy, pressure, 0)
			f.Send(SurfaceEvent{Kind: PointerZoom, X: cx, Y: cy, Scale: d / f.pinchDist, Pointer: PointerTouch, Touch: true})
		}
		f.pinchDist = d
		return
	}
	if f.touching && id == f.primary {
		f.pointer(PointerMove, x, y, pressure, 0)
	}
}

// Up is the finger id lifting at x, y, at time, in seconds.
func (f *Fingers) Up(id int, x, y, time float64) {
	if f.lift(id, TouchUp, x, y) {
		f.touching = false
		f.pointer(PointerUp, x, y, 0, f.taps)
		f.leave()
		f.tapX, f.tapY, f.tapTime = x, y, time
	}
}

// Cancel is the system taking the finger id, as for a gesture of its own.
func (f *Fingers) Cancel(id int) {
	at := f.at[id]
	if f.lift(id, TouchCancel, at[0], at[1]) {
		f.cancel()
	}
}

// lift forgets the finger id, and reports whether it was the pointer.
func (f *Fingers) lift(id int, kind SurfaceEventKind, x, y float64) bool {
	if _, ok := f.at[id]; !ok {
		return false
	}
	delete(f.at, id)
	f.touch(kind, id, x, y, 0)
	f.pinchDist = 0
	if len(f.at) == 2 {
		f.pinchDist = f.spread() // from where the two left are now
	}
	return f.touching && id == f.primary
}

// cancel ends the finger's press without a click: it lets go far outside
// what it pressed.
func (f *Fingers) cancel() {
	f.touching = false
	f.Send(SurfaceEvent{Kind: PointerUp, X: -1e6, Y: -1e6, Pointer: PointerTouch, Touch: true, Canceled: true})
	f.leave()
	f.taps = 0
}

func (f *Fingers) leave() {
	f.Send(SurfaceEvent{Kind: PointerLeave, Pointer: PointerTouch, Touch: true})
}

func (f *Fingers) pointer(kind SurfaceEventKind, x, y, pressure float64, clicks int) {
	f.Send(SurfaceEvent{Kind: kind, X: x, Y: y, Clicks: clicks, Pointer: PointerTouch, Pressure: pressure, Touch: true})
}

func (f *Fingers) touch(kind SurfaceEventKind, id int, x, y, pressure float64) {
	f.Send(SurfaceEvent{Kind: kind, ID: uint64(id), X: x, Y: y, Pressure: pressure})
}

// spread is how far apart two fingers are.
func (f *Fingers) spread() float64 {
	var p [][2]float64
	for _, at := range f.at {
		p = append(p, at)
	}
	if len(p) != 2 {
		return 0
	}
	return math.Hypot(p[0][0]-p[1][0], p[0][1]-p[1][1])
}

func (f *Fingers) center() (x, y float64) {
	for _, at := range f.at {
		x += at[0]
		y += at[1]
	}
	n := float64(len(f.at))
	return x / n, y / n
}
