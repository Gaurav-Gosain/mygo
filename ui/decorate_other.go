//go:build !linux || android

package ui

import "github.com/Gaurav-Gosain/mygo/v2/internal/text"

// fontUnderline leaves other platforms with decorateAs's own underline
// placement and thickness.
func (p *Painter) fontUnderline(*text.Layout, int) (float32, float32, bool) {
	return 0, 0, false
}
