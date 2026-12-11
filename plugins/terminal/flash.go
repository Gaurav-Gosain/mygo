package terminal

import (
	"math"
	"time"

	"github.com/Gaurav-Gosain/mygo/v2/style"
	"github.com/Gaurav-Gosain/mygo/v2/ui"
)

// copyFlash is the sweep over text the user just copied: the rows of the
// selection as the last refresh saw them, their box in cells, and when
// the sweep started (zero until the first row paints it).
type copyFlash struct {
	at             time.Time
	rows           []flashRow
	x0, y0, x1, y1 int
}

type flashRow struct{ y, a, b int }

// noteFlash keeps the selection the last refresh saw, for a sweep over it
// that starts as its rows paint again, and repaints those rows.
func (v *view) noteFlash() {
	if v.t.opts.CopyFlash <= 0 {
		return
	}
	f := copyFlash{rows: v.flash.rows[:0], x0: math.MaxInt, y0: math.MaxInt, x1: -1, y1: -1}
	for y := range v.lines {
		if l := &v.lines[y]; l.sel && l.selB >= l.selA {
			f.rows = append(f.rows, flashRow{y, l.selA, l.selB})
			f.x0, f.x1 = min(f.x0, l.selA), max(f.x1, l.selB+1)
			f.y0, f.y1 = min(f.y0, y), max(f.y1, y+1)
		}
	}
	v.flash = f
	for _, r := range f.rows {
		if r.y < len(v.rowEls) {
			v.rowEls[r.y].Repaint()
		}
	}
}

// flashProgress is how far the sweep is at now, from 0 to 1, and false
// once it ended or when there is none.
func (v *view) flashProgress(now time.Time) (float64, bool) {
	d := v.t.opts.CopyFlash
	if d <= 0 || len(v.flash.rows) == 0 {
		return 0, false
	}
	if v.flash.at.IsZero() {
		v.flash.at = now
	}
	p := float64(now.Sub(v.flash.at)) / float64(d)
	if p < 0 || p >= 1 {
		return 0, false
	}
	return p, true
}

// flashEnvelope fades the sweep in and out.
func flashEnvelope(p float64) float64 {
	const in, out = 0.15, 0.25
	switch {
	case p < in:
		return p / in
	case p > 1-out:
		return (1 - p) / out
	}
	return 1
}

// drawFlash lights row y's copied cells as a band of light moves over the
// selection, from the top left to the bottom right, under the text: one
// gradient at 45 degrees over the selection's box, clipped to the row. A
// row the sweep crosses paints again each frame until it ends.
func (v *view) drawFlash(p *ui.Painter, y int, ox, oy, cw, ch float32) {
	prog, ok := v.flashProgress(p.Now())
	if !ok {
		return
	}
	i := -1
	for j, r := range v.flash.rows {
		if r.y == y {
			i = j
			break
		}
	}
	if i < 0 {
		return
	}
	p.RepaintNext()
	light := v.t.opts.CopyFlashColor
	if light.A == 0 {
		light = color(v.colors.Foreground).Alpha(0.45)
	}
	f := &v.flash
	box := ui.Rect{X: ox + float32(f.x0)*cw, Y: oy + float32(f.y0)*ch, W: float32(f.x1-f.x0) * cw, H: float32(f.y1-f.y0) * ch}
	// Along the gradient's line, at 45 degrees, the band starts before
	// the box and ends after it.
	span := box.W + box.H
	reach := max(span*0.3, 4*cw) / span
	centre := -reach + float32(prog)*(1+2*reach)
	amp := float32(flashEnvelope(prog))
	at := func(t float32) style.Color {
		d := min(abs32(t-centre)/reach, 1)
		k := (1 - d*d) * (1 - d*d)
		return light.Alpha(float32(light.A) / 255 * amp * k)
	}
	lo, hi := max(centre-reach, 0), min(centre+reach, 1)
	if hi <= lo {
		return
	}
	stops := []ui.GradientStop{{Color: at(0), At: 0}}
	const n = 8
	for k := range n + 1 {
		t := lo + (hi-lo)*float32(k)/n
		stops = append(stops, ui.GradientStop{Color: at(t), At: t})
	}
	stops = append(stops, ui.GradientStop{Color: at(1), At: 1})
	g := ui.LinearGradient{Angle: 135, Stops: stops}
	r := f.rows[i]
	row := ui.Rect{X: ox + float32(r.a)*cw, Y: oy + float32(r.y)*ch, W: float32(r.b-r.a+1) * cw, H: ch}
	p.Clip(row, 0, func() { p.FillGradient(box, g, 0) })
}

func abs32(f float32) float32 {
	if f < 0 {
		return -f
	}
	return f
}
