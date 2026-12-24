package editor

import (
	"strings"
	"testing"
	"time"

	"github.com/Gaurav-Gosain/mygo/v2/ui"
)

func numbered(n int) string {
	var b strings.Builder
	for range n {
		b.WriteString("some words of a line that is long enough to pass the edge of a small screen\n")
	}
	return b.String()
}

func chosen(st *State) string {
	x := st.ed.sels[0]
	return st.Buffer.text.String()[x.start():x.end()]
}

// TestFingerScrollsTheText: a finger that moves scrolls, flings on as it
// lifts, and selects nothing.
func TestFingerScrollsTheText(t *testing.T) {
	st := &State{Buffer: NewBuffer(numbered(300)), ReadOnly: true}
	tt := newTester(func() { View(st).Style(fillStyle) }, 300, 400)
	tt.Frame()
	tt.FingerDown(ui.Point{X: 150, Y: 300})
	for y := float32(290); y >= 100; y -= 10 {
		tt.Advance(8 * time.Millisecond)
		tt.FingerMove(ui.Point{X: 150, Y: y})
	}
	if s := chosen(st); s != "" {
		t.Fatalf("the finger selected %q", s)
	}
	at := st.ed.scrollY
	if at < 150 {
		t.Fatalf("the text scrolled by %v", at)
	}
	tt.FingerUp(ui.Point{X: 150, Y: 100})
	tt.Advance(200 * time.Millisecond)
	if st.ed.scrollY <= at {
		t.Fatal("the text stopped as the finger lifted")
	}
}

// TestFingerKeepsStraight: a finger going down does not move the lines
// across, and one going across moves them.
func TestFingerKeepsStraight(t *testing.T) {
	st := &State{Buffer: NewBuffer(numbered(300)), ReadOnly: true}
	tt := newTester(func() { View(st).Style(fillStyle) }, 300, 400)
	tt.Frame()
	drag := func(dx, dy float32) {
		tt.FingerDown(ui.Point{X: 200, Y: 300})
		for i := range 20 {
			tt.Advance(20 * time.Millisecond)
			tt.FingerMove(ui.Point{X: 200 + dx*float32(i), Y: 300 + dy*float32(i)})
		}
		tt.Advance(300 * time.Millisecond)
		tt.FingerCancel()
	}
	drag(-2, -8)
	if st.ed.scrollX != 0 || st.ed.scrollY == 0 {
		t.Fatalf("down: scrolled to %v, %v", st.ed.scrollX, st.ed.scrollY)
	}
	y := st.ed.scrollY
	drag(-7, 1)
	if st.ed.scrollX == 0 || st.ed.scrollY != y {
		t.Fatalf("across: scrolled to %v, %v", st.ed.scrollX, st.ed.scrollY)
	}
}

// TestFingerHeldChoosesAWord: a finger held still chooses the word under it
// in a read-only text, with the edit menu, and its end drags on.
func TestFingerHeldChoosesAWord(t *testing.T) {
	st := &State{Buffer: NewBuffer(numbered(300)), ReadOnly: true, LineNumbers: LineNumbersOff}
	tt := newTester(func() { View(st).Style(fillStyle) }, 300, 400)
	tt.Frame()
	p := ui.Point{X: 60, Y: 30}
	tt.FingerDown(p)
	tt.Advance(700 * time.Millisecond)
	tt.FingerUp(p)
	word := chosen(st)
	if word == "" || strings.Contains(word, " ") {
		t.Fatalf("held on a word: %q", word)
	}
	menu, _ := tt.EditMenu()
	if len(menu) == 0 || menu[0] != "copy" {
		t.Fatalf("the edit menu has %q", menu)
	}
	end, _, ok := st.ed.BoundsForRange(ui.TextInputRange{Start: st.ed.view.text.UTF16(st.ed.sels[0].end()), End: st.ed.view.text.UTF16(st.ed.sels[0].end())})
	if !ok {
		t.Fatal("no place for the end")
	}
	tt.FingerDown(ui.Point{X: end.X, Y: end.Y + end.H + 4})
	for y := end.Y; y < 398; y += 20 {
		tt.FingerMove(ui.Point{X: 200, Y: y})
	}
	tt.FingerUp(ui.Point{X: 200, Y: 398})
	if s := chosen(st); strings.Count(s, "\n") < 10 || !strings.HasPrefix(s, word) {
		t.Fatalf("dragged to %q", s)
	}
}

// TestFingerScrollsADiff: the same in a diff, whose sides are editors.
func TestFingerScrollsADiff(t *testing.T) {
	old := numbered(120)
	d := &DiffState{Layout: DiffUnified, Old: NewBuffer(old), New: NewBuffer(strings.ReplaceAll(old, "words", "letters"))}
	tt := newTester(func() { DiffView(d).Style(fillStyle) }, 300, 400)
	tt.Frame()
	tt.FingerDown(ui.Point{X: 150, Y: 300})
	for y := float32(290); y >= 100; y -= 10 {
		tt.Advance(20 * time.Millisecond)
		tt.FingerMove(ui.Point{X: 150, Y: y})
	}
	if at := d.ScrollY(); at < 150 {
		t.Fatalf("the diff scrolled by %v", at)
	}
}
