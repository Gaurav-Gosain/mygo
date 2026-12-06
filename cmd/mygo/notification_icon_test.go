package main

import (
	"image"
	"image/color"
	"testing"
)

// A colour icon's dark outline is a gap in the status bar icon, and its
// light fill is white.
func TestStatusMask(t *testing.T) {
	img := image.NewNRGBA(image.Rect(0, 0, 3, 1))
	img.SetNRGBA(0, 0, color.NRGBA{17, 17, 27, 255})    // outline
	img.SetNRGBA(1, 0, color.NRGBA{203, 166, 247, 255}) // fill
	img.SetNRGBA(2, 0, color.NRGBA{255, 255, 255, 0})   // ground
	m := statusMask(img)
	if a := m.NRGBAAt(0, 0).A; a != 0 {
		t.Errorf("outline alpha %d, want 0", a)
	}
	if c := m.NRGBAAt(1, 0); c != (color.NRGBA{255, 255, 255, 255}) {
		t.Errorf("fill %v, want opaque white", c)
	}
	if a := m.NRGBAAt(2, 0).A; a != 0 {
		t.Errorf("ground alpha %d, want 0", a)
	}
}
