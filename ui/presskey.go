package ui

import "github.com/Gaurav-Gosain/mygo/v2/internal/reactive"

// PressKey names what a click on the element, or on anything inside it, acts
// on, where that can change while the element stays: the message a Send
// button answers, the pane a Close button closes. The window reads key as a
// press begins and again as it ends, and clicks nothing if it changed in
// between: a press belongs to what showed as the finger went down, not to
// what took its place under it. Escape hatches need none: a click from
// Enter, assistive technology or Tester.Click has no time between the two.
//
//	ui.Column().PressKey(func() string { return app.asked.Get().ID }).Children(func() {
//		ui.Button("Allow").OnClick(app.allow)
//	})
//
// An element's own PressKey and those of the elements around it all count,
// up to the root of its overlay: a Dialog's panel has one of its own.
func (el Element) PressKey[K comparable](key func() K) Element {
	if id := el.node(); id != 0 {
		el.c.e.x(id).pressKey = func() any { return reactive.Untrack(key) }
	}
	return el
}

// heldKey is an element a press began on or in, with its PressKey then, nil
// for none.
type heldKey struct {
	movingRef
	key any
}

// keysOf returns id and the elements around it, with their keys now.
func (e *engine) keysOf(id nodeID, into []heldKey) []heldKey {
	into = into[:0]
	for a := id; a != 0; a = e.n(a).parent {
		k := heldKey{movingRef: movingRef{a, e.n(a).gen}}
		if x := e.ext[a]; x != nil && x.pressKey != nil {
			k.key = x.pressKey()
		}
		into = append(into, k)
	}
	return into
}

// holdKeys notes the keys of id as a press on it begins.
func (e *engine) holdKeys(id nodeID) { e.pressHolds = e.keysOf(id, e.pressHolds) }

// sameKeys reports whether the press ending on id began on it, with the keys
// that it and what is around it have now.
func (e *engine) sameKeys(id nodeID) bool {
	began := false
	for _, k := range e.pressHolds {
		if !e.alive(k.id, k.gen) {
			continue
		}
		began = began || k.id == id
		x := e.ext[k.id]
		if began && k.key != nil && x != nil && x.pressKey != nil && x.pressKey() != k.key {
			return false
		}
	}
	return began
}
