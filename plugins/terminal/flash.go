package terminal

import (
	"math"
	"time"

	"github.com/Gaurav-Gosain/mygo/ui"
)

// copyFlash is the sweep over text the user just copied: the rows of the
// selection as the last frame drew them, and when the copy was.
type copyFlash struct {
	at   time.Time
	rows []flashRow
}

type flashRow struct{ y, a, b int }

// noteFlash keeps the selection the last frame drew, for a sweep over it
// that starts with the next frame.
func (v *view) noteFlash() {
	if v.t.opts.CopyFlash <= 0 {
		return
	}
	rows := v.flash.rows[:0]
	for y := range v.lines {
		if l := &v.lines[y]; l.sel && l.selB >= l.selA {
			rows = append(rows, flashRow{y, l.selA, l.selB})
		}
	}
	v.flash = copyFlash{rows: rows}
}

// flashProgress is how far the sweep is, from 0 to 1, and false when there
// is none.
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
		v.flash.rows = v.flash.rows[:0]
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

// drawFlash lights the copied cells as a band of light moves over them,
// from the top left to the bottom right, under the text: one gradient at
// 45 degrees over the selection's box, clipped to each row.
func (v *view) drawFlash(p *ui.Painter, ox, oy, cw, ch float32) {
	prog, ok := v.flashProgress(p.Now())
	if !ok {
		return
	}
	p.AnimationFrame()
	light := v.t.opts.CopyFlashColor
	if light.A == 0 {
		light = color(v.colors.Foreground).Alpha(0.45)
	}
	x0, y0 := float32(math.Inf(1)), float32(math.Inf(1))
	x1, y1 := float32(math.Inf(-1)), float32(math.Inf(-1))
	for _, r := range v.flash.rows {
		x0, x1 = min(x0, ox+float32(r.a)*cw), max(x1, ox+float32(r.b+1)*cw)
		y0, y1 = min(y0, oy+float32(r.y)*ch), max(y1, oy+float32(r.y+1)*ch)
	}
	box := ui.Rect{X: x0, Y: y0, W: x1 - x0, H: y1 - y0}
	// Along the gradient's line, at 45 degrees, a point's place is
	// 0.5 + (x - y - (cx - cy)) / (W + H): the band starts before the box
	// and ends after it.
	span := box.W + box.H
	reach := max(span*0.3, 4*cw) / span
	centre := -reach + float32(prog)*(1+2*reach)
	amp := float32(flashEnvelope(prog))
	at := func(t float32) ui.Color {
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
	for i := range n + 1 {
		t := lo + (hi-lo)*float32(i)/n
		stops = append(stops, ui.GradientStop{Color: at(t), At: t})
	}
	stops = append(stops, ui.GradientStop{Color: at(1), At: 1})
	g := ui.LinearGradient{Angle: 45, Stops: stops}
	for _, r := range v.flash.rows {
		row := ui.Rect{X: ox + float32(r.a)*cw, Y: oy + float32(r.y)*ch, W: float32(r.b-r.a+1) * cw, H: ch}
		p.Clip(row, 0, func() { p.FillGradient(box, g, 0) })
	}
}

func abs32(f float32) float32 {
	if f < 0 {
		return -f
	}
	return f
}
