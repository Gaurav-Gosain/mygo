package text

import "unsafe"

// Tags of the tables alone reads, or that make Core Text shape a font in
// ways it cannot tell.
const (
	ctTagGSUB = 'G'<<24 | 'S'<<16 | 'U'<<8 | 'B'
	ctTagGPOS = 'G'<<24 | 'P'<<16 | 'O'<<8 | 'S'
	ctTagGDEF = 'G'<<24 | 'D'<<16 | 'E'<<8 | 'F'
	ctTagMorx = 'm'<<24 | 'o'<<16 | 'r'<<8 | 'x'
	ctTagMort = 'm'<<24 | 'o'<<16 | 'r'<<8 | 't'
	ctTagKerx = 'k'<<24 | 'e'<<16 | 'r'<<8 | 'x'
	ctTagKern = 'k'<<24 | 'e'<<16 | 'r'<<8 | 'n'
)

// aloneSetKey names a font, a feature list (Style.Features) and whether
// the text names a language (Style.Lang).
type aloneSetKey struct {
	font     *Font
	features string
	lang     bool
}

// aloneSet holds, for a font and a feature list, the glyphs that shaping
// may change, and the font's GDEF table, which tells its marks.
type aloneSet struct {
	shaped glyphSet
}

// alone returns the glyph of r in f, and whether shaping a text in f with
// features gives r that glyph and advance wherever it stands: the font has
// the glyph, it is no mark, and no lookup of a feature shaping applies can
// match at it, as for Pango (pango_alone_linux.go). Core Text gives no
// lookups of its own, so they are read from the font's GSUB and GPOS
// tables. A font with AAT tables (morx, mort) or kerning tables (kern,
// kerx), which Core Text applies in their place or as well, is never
// laid out alone.
func (e *coreText) alone(f *Font, features, lang string, r rune) (uint32, bool) {
	if f == nil || f.native == 0 || r > 0xffff || ct.fontGetGlyphsForChars == nil {
		return 0, false
	}
	key := aloneSetKey{f, features, lang != ""}
	set, ok := e.aloneSets[key]
	if !ok {
		set = shapedGlyphs(f.native, features, lang != "")
		if e.aloneSets == nil {
			e.aloneSets = map[aloneSetKey]*aloneSet{}
		}
		e.aloneSets[key] = set
	}
	if set == nil {
		return 0, false
	}
	c, g := uint16(r), uint16(0)
	if !ct.fontGetGlyphsForChars(f.native, &c, &g, 1) || g == 0 {
		return 0, false
	}
	if set.shaped.isMark(g) || set.shaped.has(g) {
		return 0, false
	}
	return uint32(g), true
}

// aloneAdvance returns the advance of glyph id in f, in doubles, as Core
// Text adds advances up to place glyphs.
func (e *coreText) aloneAdvance(f *Font, id uint32) float64 {
	g, size := uint16(id), cgSize{}
	ct.fontGetAdvances(f.native, ctFontOrientationDefault, &g, &size, 1)
	return size.w
}

// shapedGlyphs reads the glyphs of a CTFont that shaping with a feature
// list, in text that names a language or not, may change, or returns nil
// when it cannot tell.
func shapedGlyphs(font uintptr, features string, lang bool) *aloneSet {
	for _, tag := range [...]uint32{ctTagMorx, ctTagMort, ctTagKerx, ctTagKern} {
		if t := ct.fontCopyTable(font, tag, 0); t != 0 {
			ct.release(t)
			return nil
		}
	}
	table := func(tag uint32) otTable {
		t := ct.fontCopyTable(font, tag, 0)
		if t == 0 {
			return nil
		}
		defer ct.release(t)
		n := ct.dataGetLength(t)
		if n <= 0 {
			return nil
		}
		return append(otTable(nil), unsafe.Slice(ct.dataGetBytePtr(t), n)...)
	}
	on := shapingOn(features)
	s := &aloneSet{shaped: glyphSet{gdef: table(ctTagGDEF)}}
	s.shaped.layoutInputs(table(ctTagGSUB), false, on, lang)
	s.shaped.layoutInputs(table(ctTagGPOS), true, on, lang)
	if s.shaped.all {
		return nil
	}
	return s
}
