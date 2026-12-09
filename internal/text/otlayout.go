//go:build darwin

package text

import "encoding/binary"

// This file reads which glyphs the OpenType layout tables of a font may
// change, for engines that do not tell it (Core Text): System.Alone lays
// out text of the other glyphs without shaping it.

// shapingOn returns the tags of the features shaping applies with a
// feature list (Style.Features): the default ones, turned on or off by
// the list, and the others the list turns on. The mark features attach
// marks to what comes before them: a text without marks, which Alone
// leaves out, never reaches them.
func shapingOn(list string) map[[4]byte]bool {
	on := map[[4]byte]bool{}
	for _, t := range hbDefaultFeatures {
		on[[4]byte([]byte(t))] = true
	}
	for _, f := range features(list) {
		on[f.tag] = f.value != 0
	}
	delete(on, [4]byte{'m', 'a', 'r', 'k'})
	delete(on, [4]byte{'m', 'k', 'm', 'k'})
	return on
}

// glyphSet is a set of glyph IDs.
type glyphSet struct {
	bits []uint64
	all  bool // every glyph
	// gdef is the font's GDEF table, which tells marks: a rule that needs
	// a mark never matches in the text Alone takes, which has none.
	gdef otTable
}

func (s *glyphSet) add(g uint16) {
	if int(g)>>6 >= len(s.bits) {
		s.bits = append(s.bits, make([]uint64, int(g)>>6+1-len(s.bits))...)
	}
	s.bits[g>>6] |= 1 << (g & 63)
}

func (s *glyphSet) has(g uint16) bool {
	return s.all || int(g)>>6 < len(s.bits) && s.bits[g>>6]&(1<<(g&63)) != 0
}

// otTable reads big-endian fields of an OpenType table, giving 0 past its
// end, so that a malformed table reads as empty.
type otTable []byte

func (t otTable) u16(at int) uint16 {
	if at < 0 || at+2 > len(t) {
		return 0
	}
	return binary.BigEndian.Uint16(t[at:])
}

func (t otTable) u32(at int) uint32 {
	if at < 0 || at+4 > len(t) {
		return 0
	}
	return binary.BigEndian.Uint32(t[at:])
}

// at returns the table at offset off of t, or nil.
func (t otTable) at(off int) otTable {
	if off <= 0 || off >= len(t) {
		return nil
	}
	return t[off:]
}

// coverage adds the glyphs of a Coverage table to s.
func (s *glyphSet) coverage(c otTable) {
	eachCovered(c, func(_ int, g uint16) bool {
		s.add(g)
		return true
	})
}

// eachCovered calls f with each glyph of a Coverage table and its index,
// in order, until f returns false.
func eachCovered(c otTable, f func(i int, g uint16) bool) {
	switch c.u16(0) {
	case 1:
		for i := range int(c.u16(2)) {
			if !f(i, c.u16(4+2*i)) {
				return
			}
		}
	case 2:
		i := 0
		for k := range int(c.u16(2)) {
			r := 4 + 6*k
			for g := int(c.u16(r)); g <= int(c.u16(r+2)); g++ {
				if !f(i, uint16(g)) {
					return
				}
				i++
			}
		}
	}
}

// isMark tells whether GDEF makes glyph g a mark.
func (s *glyphSet) isMark(g uint16) bool { return glyphClass(s.gdef, g) == 3 }

// needsMark tells whether a Coverage table holds no glyph but marks, so
// that the place of a rule it stands for only a mark fills.
func (s *glyphSet) needsMark(c otTable) bool {
	other := false
	eachCovered(c, func(_ int, g uint16) bool {
		other = !s.isMark(g)
		return !other
	})
	return !other
}

// classes adds to s the glyphs a ClassDef table puts in a class of want,
// and returns false when want holds class 0, which every other glyph is
// in.
func (s *glyphSet) classes(c otTable, want map[uint16]bool) bool {
	if want[0] {
		return false
	}
	switch c.u16(0) {
	case 1:
		start := int(c.u16(2))
		for i := range int(c.u16(4)) {
			if want[c.u16(6+2*i)] {
				s.add(uint16(start + i))
			}
		}
	case 2:
		for i := range int(c.u16(2)) {
			r := 4 + 6*i
			if want[c.u16(r+4)] {
				for g := int(c.u16(r)); g <= int(c.u16(r+2)); g++ {
					s.add(uint16(g))
				}
			}
		}
	}
	return true
}

// glyphClass returns the class GDEF gives glyph g (3 for a mark), or 0.
func glyphClass(gdef otTable, g uint16) uint16 {
	c := gdef.at(int(gdef.u16(4)))
	switch c.u16(0) {
	case 1:
		if i := int(g) - int(c.u16(2)); i >= 0 && i < int(c.u16(4)) {
			return c.u16(6 + 2*i)
		}
	case 2:
		for i := range int(c.u16(2)) {
			r := 4 + 6*i
			if g >= c.u16(r) && g <= c.u16(r+2) {
				return c.u16(r + 4)
			}
		}
	}
	return 0
}

// layoutInputs adds to s the glyphs that the lookups of the features on
// reach in a GSUB or GPOS table (gpos tells which) take as input: the
// glyphs they may match at, substitute or move. Lookups only match at a
// glyph of their input, so text of glyphs outside the set shapes as each
// of them does alone. The context of chained lookups, before and after
// the input, is left out, as HarfBuzz's collect_glyphs leaves it out of
// the input set, and so are rules that need a mark. Only the features of
// each script's default language system count, unless anyLang: Core Text
// applies those of a language only when the text names it.
func (s *glyphSet) layoutInputs(t otTable, gpos bool, on map[[4]byte]bool, anyLang bool) {
	if len(t) < 10 {
		return
	}
	lookups := t.at(int(t.u16(8)))
	n := int(lookups.u16(0))
	use := make([]bool, n)
	if t.u16(2) >= 1 && t.u32(10) != 0 {
		// Feature variations may put other lookups in a feature: take
		// them all.
		for i := range use {
			use[i] = true
		}
	}
	feats := t.at(int(t.u16(6)))
	// The features of the language systems that apply, and those they
	// require, which apply whatever their tag.
	langFeats, required := map[int]bool{}, map[int]bool{}
	langSys := func(l otTable) {
		if l == nil {
			return
		}
		if r := l.u16(2); r != 0xffff {
			required[int(r)] = true
		}
		for i := range int(l.u16(4)) {
			langFeats[int(l.u16(6+2*i))] = true
		}
	}
	scripts := t.at(int(t.u16(4)))
	for i := range int(scripts.u16(0)) {
		sc := scripts.at(int(scripts.u16(2 + 6*i + 4)))
		langSys(sc.at(int(sc.u16(0))))
		if anyLang {
			for j := range int(sc.u16(2)) {
				langSys(sc.at(int(sc.u16(4 + 6*j + 4))))
			}
		}
	}
	for i := range int(feats.u16(0)) {
		r := 2 + 6*i
		if len(feats) < r+6 || !required[i] && (!langFeats[i] || !on[[4]byte(feats[r:r+4])]) {
			continue
		}
		f := feats.at(int(feats.u16(r + 4)))
		for j := range int(f.u16(2)) {
			if k := int(f.u16(4 + 2*j)); k < n {
				use[k] = true
			}
		}
	}
	for i, ok := range use {
		if !ok || s.all {
			continue
		}
		l := lookups.at(int(lookups.u16(2 + 2*i)))
		typ := l.u16(0)
		for j := range int(l.u16(4)) {
			sub := l.at(int(l.u16(6 + 2*j)))
			st := typ
			if (!gpos && st == 7) || (gpos && st == 9) {
				st = sub.u16(2)
				sub = sub.at(int(sub.u32(4)))
			}
			s.subtableInputs(sub, st, gpos)
		}
	}
}

// subtableInputs adds the input glyphs of one lookup subtable of type
// typ, in GSUB or GPOS.
func (s *glyphSet) subtableInputs(t otTable, typ uint16, gpos bool) {
	if t == nil {
		return
	}
	context, chained := uint16(5), uint16(6)
	if gpos {
		context, chained = 7, 8
	}
	switch {
	case typ == context:
		s.contextInputs(t, false)
		return
	case typ == chained:
		s.contextInputs(t, true)
		return
	}
	s.coverage(t.at(int(t.u16(2))))
	switch {
	case !gpos && typ == 4: // ligatures: their other components
		for i := range int(t.u16(4)) {
			set := t.at(int(t.u16(6 + 2*i)))
			for j := range int(set.u16(0)) {
				lig := set.at(int(set.u16(2 + 2*j)))
				for k := range int(lig.u16(2)) - 1 {
					s.add(lig.u16(4 + 2*k))
				}
			}
		}
	case gpos && typ == 2: // pairs: their second glyphs
		s.pairInputs(t)
	case gpos && typ >= 4 && typ <= 6: // marks on bases, ligatures and marks
		s.coverage(t.at(int(t.u16(4))))
	}
}

// pairInputs adds the second glyphs of a PairPos subtable.
func (s *glyphSet) pairInputs(t otTable) {
	size := func(format uint16) int {
		n := 0
		for ; format != 0; format &= format - 1 {
			n += 2
		}
		return n
	}
	v1, v2 := size(t.u16(4)), size(t.u16(6))
	switch t.u16(0) {
	case 1:
		for i := range int(t.u16(8)) {
			set := t.at(int(t.u16(10 + 2*i)))
			for j := range int(set.u16(0)) {
				s.add(set.u16(2 + j*(2+v1+v2)))
			}
		}
	case 2:
		// Each class of the second glyph a value applies to; class 0
		// holds every glyph the class definition leaves out.
		c1, c2 := int(t.u16(12)), int(t.u16(14))
		want := map[uint16]bool{}
		for a := range c1 {
			for b := range c2 {
				r := 16 + (a*c2+b)*(v1+v2)
				for k := 0; k < v1+v2; k += 2 {
					if t.u16(r+k) != 0 {
						want[uint16(b)] = true
					}
				}
			}
		}
		if !s.classes(t.at(int(t.u16(10))), want) {
			s.all = true
		}
	}
}

// contextInputs adds the input glyphs of a contextual or chained
// contextual subtable, of any format.
func (s *glyphSet) contextInputs(t otTable, chained bool) {
	switch t.u16(0) {
	case 1:
		s.glyphRules(t, chained)
	case 2:
		// Rules of classes: the coverage holds each rule's first glyph,
		// and the input class definition the rest of its input.
		s.coverage(t.at(int(t.u16(2))))
		sets, setsAt, classDef := int(t.u16(6)), 8, t.at(int(t.u16(4)))
		if chained {
			sets, setsAt, classDef = int(t.u16(10)), 12, t.at(int(t.u16(6)))
		}
		want := map[uint16]bool{}
		for i := range sets {
			set := t.at(int(t.u16(setsAt + 2*i)))
			for j := range int(set.u16(0)) {
				rule := set.at(int(set.u16(2 + 2*j)))
				count, at := int(rule.u16(0)), 4
				if chained {
					back := int(rule.u16(0))
					count, at = int(rule.u16(2+2*back)), 4+2*back
				}
				for k := range count - 1 {
					want[rule.u16(at+2*k)] = true
				}
			}
		}
		if !s.classes(classDef, want) {
			s.all = true
		}
	case 3:
		// One rule, a coverage for each place.
		var places, input []otTable
		if chained {
			back := int(t.u16(2))
			in := 4 + 2*back
			ahead := in + 2 + 2*int(t.u16(in))
			for i := range back {
				places = append(places, t.at(int(t.u16(4+2*i))))
			}
			for i := range int(t.u16(in)) {
				input = append(input, t.at(int(t.u16(in+2+2*i))))
			}
			for i := range int(t.u16(ahead)) {
				places = append(places, t.at(int(t.u16(ahead+2+2*i))))
			}
		} else {
			for i := range int(t.u16(2)) {
				input = append(input, t.at(int(t.u16(6+2*i))))
			}
		}
		for _, c := range append(places, input...) {
			if s.needsMark(c) {
				return
			}
		}
		for _, c := range input {
			s.coverage(c)
		}
	}
}

// glyphRules adds the input glyphs of a contextual or chained contextual
// subtable of format 1, whose rules name glyphs: each rule's first glyph,
// of the coverage, and the rest of its input, unless it needs a mark.
func (s *glyphSet) glyphRules(t otTable, chained bool) {
	eachCovered(t.at(int(t.u16(2))), func(i int, first uint16) bool {
		if i >= int(t.u16(4)) {
			return false
		}
		set := t.at(int(t.u16(6 + 2*i)))
		for j := range int(set.u16(0)) {
			rule := set.at(int(set.u16(2 + 2*j)))
			// The glyphs of the rule's places but the first, and which of
			// them are its input.
			var glyphs []uint16
			var inputFrom, inputTo int
			if chained {
				back := int(rule.u16(0))
				in := 2 + 2*back
				count := max(int(rule.u16(in))-1, 0)
				ahead := in + 2 + 2*count
				for k := range back {
					glyphs = append(glyphs, rule.u16(2+2*k))
				}
				inputFrom = len(glyphs)
				for k := range count {
					glyphs = append(glyphs, rule.u16(in+2+2*k))
				}
				inputTo = len(glyphs)
				for k := range int(rule.u16(ahead)) {
					glyphs = append(glyphs, rule.u16(ahead+2+2*k))
				}
			} else {
				for k := range max(int(rule.u16(0))-1, 0) {
					glyphs = append(glyphs, rule.u16(4+2*k))
				}
				inputTo = len(glyphs)
			}
			if s.isMark(first) || slicesContainsFunc(glyphs, s.isMark) {
				continue
			}
			s.add(first)
			for _, g := range glyphs[inputFrom:inputTo] {
				s.add(g)
			}
		}
		return true
	})
}

func slicesContainsFunc(gs []uint16, f func(uint16) bool) bool {
	for _, g := range gs {
		if f(g) {
			return true
		}
	}
	return false
}
