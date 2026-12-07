package mobile

import (
	"testing"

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
