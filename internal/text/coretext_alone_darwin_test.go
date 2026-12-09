package text

import (
	"os"
	"testing"
)

// TestAloneTakesTheLanguage checks that a letter a language's locl lookup
// changes, as i in Turkish in JetBrains Mono, is laid out alone in text
// that names no language and shaped in text that names one, and that the
// letter takes the glyph Shape gives it either way.
func TestAloneTakesTheLanguage(t *testing.T) {
	path := os.Getenv("MYGO_TEST_MONO_FONT")
	if path == "" {
		t.Skip("MYGO_TEST_MONO_FONT names no font file")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	s := Shared()
	if err := s.RegisterFont(data, "Alone Lang Mono"); err != nil {
		t.Fatal(err)
	}
	for _, lang := range []string{"", "tr"} {
		style := Style{Family: "Alone Lang Mono", Size: 13, Lang: lang}
		var alone []Glyph
		ok := s.Alone([]rune("fix it"), style, func(g Glyph) { alone = append(alone, g) })
		shaped := s.Shape(Params{Text: "fix it", Style: style, NoWrap: true, KeepSpaces: true}).Lines[0].Glyphs
		if ok && (len(alone) != len(shaped) || alone[1].ID != shaped[1].ID) {
			t.Errorf("lang %q: alone %v, Shape %v", lang, alone, shaped)
		}
		if lang == "" && !ok {
			t.Errorf("lang %q: not laid out alone", lang)
		}
		if lang == "tr" && ok {
			t.Errorf("lang %q: laid out alone, but locl changes i", lang)
		}
	}
}
