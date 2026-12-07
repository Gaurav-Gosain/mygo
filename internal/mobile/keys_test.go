package mobile

import (
	"testing"

	"github.com/Gaurav-Gosain/mygo/v2/internal/mobile/wire"
	"github.com/Gaurav-Gosain/mygo/v2/internal/platform"
)

// TestKeyOfNamesChordKeys checks that the names a hardware keyboard gives
// for the keys of common chords map to keys, so Ctrl+= and Ctrl+[ reach
// the shortcuts of the content and do not come as an unknown key.
func TestKeyOfNamesChordKeys(t *testing.T) {
	for name, want := range map[string]platform.Key{
		"a": platform.KeyA, "A": platform.KeyA, "7": platform.Key7, "Tab": platform.KeyTab,
		"-": platform.KeyMinus, "=": platform.KeyEqual, ",": platform.KeyComma, ".": platform.KeyPeriod,
		"/": platform.KeySlash, ";": platform.KeySemicolon, "'": platform.KeyQuote,
		"[": platform.KeyBracketLeft, "]": platform.KeyBracketRight, "\\": platform.KeyBackslash, "`": platform.KeyBackquote,
	} {
		if got := keyOf(name); got != want {
			t.Errorf("keyOf(%q) = %v, want %v", name, got, want)
		}
	}
	if got := keyOf("F13"); got != platform.KeyUnknown {
		t.Errorf("keyOf(F13) = %v, want KeyUnknown", got)
	}
}

// TestTypesText checks which key events type their text: a printable key
// with no Control or Meta, as "-" on a view with no input connection.
func TestTypesText(t *testing.T) {
	for _, c := range []struct {
		text string
		mods int
		want bool
	}{
		{"-", 0, true}, {"!", int(platform.ModShift), true}, {"é", int(platform.ModAlt), true},
		{"", 0, false}, {"c", int(platform.ModCtrl), false}, {"v", int(platform.ModSuper), false},
		{"\r", 0, false}, {"\x7f", 0, false},
	} {
		if got := typesText(wire.KeyEvent{Text: c.text, Mods: c.mods}); got != c.want {
			t.Errorf("typesText(%q, mods %d) = %v, want %v", c.text, c.mods, got, c.want)
		}
	}
}
