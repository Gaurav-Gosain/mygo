package terminal

import (
	"strconv"
	"testing"

	"github.com/Gaurav-Gosain/mygo/ui"
)

// TestShapedTextKeepsToItsGlyphs checks that the cache of shaped text lets
// go of its oldest rows once they hold more glyphs than it may keep, as
// a log of unique lines fills it, and keeps the newest.
func TestShapedTextKeepsToItsGlyphs(t *testing.T) {
	var c lru
	c.init(4096, 1000)
	row := make([]ui.Glyph, 80)
	for i := range 100 {
		c.put("row "+strconv.Itoa(i), row)
		if c.glyphs > 1000 {
			t.Fatalf("after %d rows: %d glyphs, want at most 1000", i+1, c.glyphs)
		}
	}
	if len(c.m) != 12 {
		t.Errorf("%d rows kept, want 12", len(c.m))
	}
	if _, ok := c.get([]byte("row 99")); !ok {
		t.Error("the newest row is gone")
	}
	if _, ok := c.get([]byte("row 87")); ok {
		t.Error("row 87 is kept past the limit")
	}
	c.limit(400)
	if c.glyphs > 400 || len(c.m) != 5 {
		t.Errorf("after limit(400): %d glyphs in %d rows, want 400 in 5", c.glyphs, len(c.m))
	}
	// A row larger than the limit is still kept, alone.
	c.put("wide", make([]ui.Glyph, 500))
	if len(c.m) != 1 {
		t.Errorf("%d rows kept with a wide row, want 1", len(c.m))
	}
}
