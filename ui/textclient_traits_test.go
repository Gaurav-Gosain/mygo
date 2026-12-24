package ui

import (
	"testing"

	"github.com/Gaurav-Gosain/mygo/v2/internal/platform"
	"github.com/Gaurav-Gosain/mygo/v2/style"
)

type plainTyper struct{}

func (plainTyper) InsertText(string, bool, int, int)   {}
func (plainTyper) Compose(string, int, bool, int, int) {}
func (plainTyper) EndComposition()                     {}
func (plainTyper) TextInputState() TextInputState      { return TextInputState{Multiline: true} }

type rawTyper struct{ plainTyper }

func (rawTyper) Keyboard() (autocorrect, capitalize bool) { return false, false }

// A TextClient that says so keeps on-screen keyboards from correcting and
// capitalizing, and one that says nothing leaves them as they are.
func TestTextClientKeyboard(t *testing.T) {
	for _, tc := range []struct {
		client TextClient
		want   platform.TextTraits
	}{
		{plainTyper{}, platform.TextTraits{Multiline: true}},
		{rawTyper{}, platform.TextTraits{Multiline: true, Autocorrect: platform.AutocorrectOff, Capitalize: platform.CapitalizeNone}},
	} {
		tt := NewTester(func() { Box().Style(style.Size(style.Px(80))).TextClient(tc.client).AutoFocus() }, 100, 100)
		if got := tt.TextInputState().Traits; got != tc.want {
			t.Errorf("%T: the traits are %+v, want %+v", tc.client, got, tc.want)
		}
		tt.Close()
	}
}
