package ui

import (
	"fmt"
	"testing"
	"time"

	"github.com/Gaurav-Gosain/mygo/v2/style"
)

// optionsMenuApp is a view with a menu button whose menu is drawn in the
// window with options, placed where justify and align put it, another
// such button, and what their items did.
type optionsMenuApp struct {
	o, other         PopoverMenuButtonOptions
	justify, align   style.Alignment
	chosen           []string
	disabled, hidden *Signal[bool]
}

func newOptionsMenuApp(o, other PopoverMenuButtonOptions, justify, align style.Alignment) *optionsMenuApp {
	return &optionsMenuApp{o: o, other: other, justify: justify, align: align, disabled: NewSignal(false), hidden: NewSignal(false)}
}

func (a *optionsMenuApp) view() {
	Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Padding(20), style.Gap(10), style.Justify(a.justify), style.Align(a.align)).Children(func() {
		Button("Edit")
		Show(func() bool { return !a.hidden.Get() }, func() {
			PopoverMenuButton("Actions", func(m *Menu) {
				for _, s := range []string{"Open", "Rename", "Delete"} {
					m.Item(s).OnClick(func() { a.chosen = append(a.chosen, s) })
				}
			}, a.o).Disabled(a.disabled.Get)
		})
		PopoverMenuButton("Other", func(m *Menu) {
			m.Item("Elsewhere").OnClick(func() { a.chosen = append(a.chosen, "Elsewhere") })
		}, a.other)
	})
}

func TestPopoverMenuButtonPlacement(t *testing.T) {
	tests := []struct {
		name           string
		place          Placement
		justify, align style.Alignment
		rtl            bool
		// check says what is wrong with the menu's first item at open and
		// its last at last, for the button at b, or "".
		check func(open, last, b Rect) string
	}{
		{name: "below, at the end", place: Placement{Align: style.End}, justify: style.Center, align: style.Center,
			check: func(open, last, b Rect) string {
				if open.Y < b.Y+b.H || open.X+open.W > b.X+b.W || open.X+open.W < b.X+b.W-20 {
					return "not below the button, lined up with its end"
				}
				return ""
			}},
		{name: "above, at the start", place: Placement{Side: SideTop, Offset: 8}, justify: style.Center, align: style.Center,
			check: func(open, last, b Rect) string {
				if last.Y+last.H > b.Y-8 || open.X < b.X || open.X > b.X+20 {
					return "not above the button, apart from it, lined up with its start"
				}
				return ""
			}},
		{name: "above, at the end", place: Placement{Side: SideTop, Align: style.End, Offset: 8}, justify: style.Center, align: style.Center,
			check: func(open, last, b Rect) string {
				if last.Y+last.H > b.Y-8 || open.X+open.W > b.X+b.W || open.X+open.W < b.X+b.W-20 {
					return "not above the button, lined up with its end"
				}
				return ""
			}},
		{name: "after", place: Placement{Side: SideRight, Offset: 8}, justify: style.Center, align: style.Start,
			check: func(open, last, b Rect) string {
				if open.X < b.X+b.W+8 || open.Y < b.Y || open.Y > b.Y+20 {
					return "not after the button, apart from it, lined up with its top"
				}
				return ""
			}},
		{name: "above with no room above flips below", place: Placement{Side: SideTop, Align: style.End}, justify: style.Start, align: style.End,
			check: func(open, last, b Rect) string {
				if open.Y < b.Y+b.H || open.X+open.W > b.X+b.W || open.X+open.W < b.X+b.W-20 {
					return "not below the button, lined up with its end"
				}
				return ""
			}},
		{name: "at the end, right to left", place: Placement{Align: style.End}, justify: style.Center, align: style.Center, rtl: true,
			check: func(open, last, b Rect) string {
				if open.Y < b.Y+b.H || open.X < b.X || open.X > b.X+20 {
					return "not below the button, lined up with its left, its end"
				}
				return ""
			}},
		{name: "the default", justify: style.Center, align: style.Center,
			check: func(open, last, b Rect) string {
				if open.Y < b.Y+b.H || open.Y > b.Y+b.H+20 || open.X < b.X || open.X > b.X+20 {
					return "not below the button, lined up with its start"
				}
				return ""
			}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			a := newOptionsMenuApp(PopoverMenuButtonOptions{Placement: tc.place}, PopoverMenuButtonOptions{}, tc.justify, tc.align)
			tt := NewTester(a.view, 500, 400)
			if tc.rtl {
				tt.SetDirection(RightToLeft)
			}
			if err := tt.Click("Actions"); err != nil {
				t.Fatal(err)
			}
			// Where it rests, its Enter over.
			tt.Advance(time.Second)
			btn, ok := tt.AccessByRole(RoleMenuButton, "Actions")
			if !ok {
				t.Fatal("no menu button")
			}
			b := btn.Bounds
			open := box(t, tt, "Open")
			last := box(t, tt, "Delete")
			if msg := tc.check(open, last, b); msg != "" {
				t.Errorf("Open at %+v, Delete at %+v: %s at %+v", open, last, msg, b)
			}
			// It stays there over the frames after.
			tt.Frame()
			if again, _ := tt.Find("Open"); again != open {
				t.Errorf("Open moved from %+v to %+v", open, again)
			}
		})
	}
}

func TestPopoverMenuButtonOpenState(t *testing.T) {
	open, other := NewSignal(false), NewSignal(false)
	a := newOptionsMenuApp(PopoverMenuButtonOptions{Open: open}, PopoverMenuButtonOptions{Open: other}, 0, 0)
	tt := NewTester(a.view, 400, 400)
	tt.Click("Edit")
	if tt.HasText("Open") || open.Peek() {
		t.Fatal("the menu shows before it is opened")
	}
	expanded := func() bool {
		b, _ := tt.AccessByRole(RoleMenuButton, "Actions")
		return b.Expanded
	}

	// The app opens it: it takes the focus, with no item highlighted.
	open.Set(true)
	tt.Frame()
	if !tt.HasText("Open") || !open.Peek() {
		t.Fatalf("the app opened the menu, which does not show (open %v): texts %q", open.Peek(), tt.Texts())
	}
	if m, ok := tt.AccessByRole(RoleMenu, ""); !ok || !m.Focused {
		t.Error("the focus is not on the menu the app opened")
	}
	if !expanded() {
		t.Error("the button is not expanded with its menu open")
	}
	tt.Key(0, KeyDown)
	tt.Key(0, KeyEnter)
	if len(a.chosen) != 1 || a.chosen[0] != "Open" {
		t.Errorf("chosen = %q, want Open, the first item, as Down moved to it", a.chosen)
	}
	if open.Peek() || tt.HasText("Open") {
		t.Errorf("choosing an item left open %v, the menu showing %v", open.Peek(), tt.HasText("Open"))
	}
	if !tt.Focused("Edit") {
		t.Error("the focus did not go back to Edit, which had it as the menu opened")
	}

	// The app closes it, as from an event in the background.
	open.Set(true)
	tt.Frame()
	open.Set(false)
	tt.Frame()
	if tt.HasText("Open") {
		t.Error("the app closed the menu, which still shows")
	}
	if !tt.Focused("Edit") {
		t.Error("the focus did not go back to Edit as the app closed the menu")
	}
	if expanded() {
		t.Error("the button is expanded with its menu closed")
	}

	// The user opens and closes it: open follows.
	tt.Click("Actions")
	if !open.Peek() {
		t.Error("open is false with the menu the user opened")
	}
	tt.Key(0, KeyEscape)
	if open.Peek() || tt.HasText("Open") {
		t.Errorf("Escape left open %v, the menu showing %v", open.Peek(), tt.HasText("Open"))
	}
	tt.Click("Actions")
	tt.Click("Actions")
	if open.Peek() {
		t.Error("open is true once the button closed its menu")
	}

	// Another menu opening closes it.
	open.Set(true)
	tt.Frame()
	other.Set(true)
	tt.Frame()
	if open.Peek() || !other.Peek() || tt.HasText("Open") || !tt.HasText("Elsewhere") {
		t.Errorf("the other menu opening left open %v, other %v, texts %q", open.Peek(), other.Peek(), tt.Texts())
	}
	other.Set(false)
	tt.Frame()
	if tt.HasText("Elsewhere") {
		t.Error("the other menu still shows")
	}

	// A disabled button's does not open, and one that goes away closes.
	a.disabled.Set(true)
	tt.Frame()
	open.Set(true)
	tt.Frame()
	if open.Peek() || tt.HasText("Open") {
		t.Errorf("a disabled button's menu opened: open %v", open.Peek())
	}
	a.disabled.Set(false)
	tt.Frame()
	open.Set(true)
	tt.Frame()
	if !tt.HasText("Open") {
		t.Fatal("the menu does not open again")
	}
	a.hidden.Set(true)
	tt.Frame()
	if tt.HasText("Open") {
		t.Error("the menu shows without its button")
	}
}

func TestPopoverMenuButtonOptionsCount(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Error("two options did not panic")
		}
	}()
	NewTester(func() {
		Button("More").PopoverMenuButton(func(m *Menu) { m.Item("A") }, PopoverMenuButtonOptions{}, PopoverMenuButtonOptions{})
	}, 200, 200)
}

// TestPopoverMenuButtonPanel: Panel styles the menu's panel and its
// submenus' over the theme's look, which the items keep, painted.
func TestPopoverMenuButtonPanel(t *testing.T) {
	red := style.RGB(200, 30, 30)
	styled := NewSignal(false)
	tt := NewTester(func() {
		Column().Style(style.Padding(20)).Children(func() {
			Dynamic(func() {
				var opts []PopoverMenuButtonOptions
				if styled.Get() {
					opts = append(opts, PopoverMenuButtonOptions{Panel: style.Of(style.Background(red), style.Radius(12))})
				}
				PopoverMenuButton("Actions", func(m *Menu) {
					m.Item("Open")
					m.Submenu("More", func(m *Menu) { m.Item("Elsewhere") })
				}, opts...)
			})
		})
	}, 400, 400)
	theme := tt.e.theme
	// panelPixel is the color of the menu's panel, beside the row of item.
	panelPixel := func(item string) style.Color {
		r := box(t, tt, item)
		c := tt.Image().RGBAAt(int(r.X+r.W/2), int(r.Y+r.H+2))
		return style.RGBA(c.R, c.G, c.B, float32(c.A)/255)
	}

	tt.Click("Actions")
	tt.Advance(time.Second)
	plain := box(t, tt, "Open")
	if got := panelPixel("Open"); got != theme.Background {
		t.Errorf("without Panel the panel paints %v, want the theme's %v", got, theme.Background)
	}
	tt.Key(0, KeyEscape)

	styled.Set(true)
	tt.Frame()
	tt.Click("Actions")
	tt.Advance(time.Second) // past the fade in
	if got := panelPixel("Open"); got != red {
		t.Errorf("with Panel the panel paints %v, want %v", got, red)
	}
	// The items stay where the theme's panel put them.
	if open := box(t, tt, "Open"); open != plain {
		t.Errorf("Open at %+v with Panel, %+v without", open, plain)
	}
	// A submenu's panel is styled so too.
	tt.Key(0, KeyDown)
	tt.Key(0, KeyDown)
	tt.Key(0, KeyRight)
	if !tt.HasText("Elsewhere") {
		t.Fatalf("the submenu did not open: texts %q", tt.Texts())
	}
	tt.Advance(time.Second)
	if got := panelPixel("Elsewhere"); got != red {
		t.Errorf("the submenu's panel paints %v, want %v", got, red)
	}
}

// TestPopoverMenuButtonItem: Item styles the rows of the menu and of its
// submenus.
func TestPopoverMenuButtonItem(t *testing.T) {
	styled := NewSignal(false)
	tt := NewTester(func() {
		Column().Style(style.Padding(20)).Children(func() {
			Dynamic(func() {
				var opts []PopoverMenuButtonOptions
				if styled.Get() {
					opts = append(opts, PopoverMenuButtonOptions{Item: style.Of(style.Padding(1, 8), style.MinHeight(0))})
				}
				PopoverMenuButton("Actions", func(m *Menu) {
					m.Item("Open")
					m.Submenu("More", func(m *Menu) { m.Item("Elsewhere") })
				}, opts...)
			})
		})
	}, 400, 400)
	row := func(label string) Rect {
		a, ok := tt.AccessByRole(RoleMenuItem, label)
		if !ok {
			t.Fatalf("no item %q: %q", label, tt.Texts())
		}
		return a.Bounds
	}
	tt.Click("Actions")
	plain := row("Open")
	tt.Key(0, KeyEscape)

	styled.Set(true)
	tt.Frame()
	tt.Click("Actions")
	if slim := row("Open"); slim.H >= plain.H {
		t.Errorf("row %v high with Item's padding, %v with the theme's", slim.H, plain.H)
	}
	tt.Key(0, KeyDown)
	tt.Key(0, KeyDown)
	tt.Key(0, KeyRight)
	if sub := row("Elsewhere"); sub.H >= plain.H {
		t.Errorf("the submenu's row is %v high, not styled by Item (%v)", sub.H, plain.H)
	}
}

// menuBounds returns the bounds of the elements of role r in the drawn
// menus, in order.
func menuBounds(tt *Tester, r AccessRole, name string) []Rect {
	var rs []Rect
	for _, a := range tt.AccessAll() {
		if a.Role == r && (name == "" || a.Name == name) {
			rs = append(rs, a.Bounds)
		}
	}
	return rs
}

// TestContextMenuItemStyle: a context menu drawn in the window styles its
// rows with Menu.ItemStyle, as PopoverMenuOptions.Item did before 1.0,
// and its submenus made after take it.
func TestContextMenuItemStyle(t *testing.T) {
	styled := NewSignal(false)
	tt := NewTester(func() {
		Box().Style(style.Width(200), style.Height(100)).Label("Area").PopoverMenu(func(m *Menu) {
			if styled.Peek() {
				m.ItemStyle(style.Padding(1, 8)).ItemStyle(style.MinHeight(0))
			}
			m.Item("Open")
			m.Submenu("More", func(m *Menu) { m.Item("Elsewhere") })
		})
	}, 400, 400)
	row := func(label string) Rect {
		a, ok := tt.AccessByRole(RoleMenuItem, label)
		if !ok {
			t.Fatalf("no item %q: %q", label, tt.Texts())
		}
		return a.Bounds
	}
	tt.RightClick("Area")
	plain := row("Open")
	tt.Key(0, KeyEscape)

	styled.Set(true)
	tt.RightClick("Area")
	// Both calls layer: under the theme's MinHeight, or with its
	// padding, the row would be 24 or more.
	slim := row("Open")
	if slim.H >= plain.H {
		t.Errorf("row %v high with ItemStyle, %v with the theme's", slim.H, plain.H)
	}
	tt.Key(0, KeyDown)
	tt.Key(0, KeyDown)
	tt.Key(0, KeyRight)
	if sub := row("Elsewhere"); sub.H != slim.H {
		t.Errorf("the submenu's row is %v high, not styled by ItemStyle (%v)", sub.H, slim.H)
	}
}

// TestPopoverMenuButtonItemUnderMenu: a menu button's Item styles its
// rows under the menu's own ItemStyle, as Panel does under Style.
func TestPopoverMenuButtonItemUnderMenu(t *testing.T) {
	o := PopoverMenuButtonOptions{Item: style.Of(style.Padding(1, 8), style.MinHeight(0))}
	tt := NewTester(func() {
		Column().Style(style.Padding(20), style.Gap(8), style.Align(style.Start)).Children(func() {
			PopoverMenuButton("Options", func(m *Menu) { m.Item("Open") }, o)
			PopoverMenuButton("Both", func(m *Menu) {
				m.ItemStyle(style.Padding(3, 8))
				m.Item("Open")
			}, o)
		})
	}, 400, 400)
	row := func(button string) float32 {
		tt.Click(button)
		a, ok := tt.AccessByRole(RoleMenuItem, "Open")
		if !ok {
			t.Fatalf("no item: %q", tt.Texts())
		}
		tt.Key(0, KeyEscape)
		return a.Bounds.H
	}
	// MinHeight(0) from Item, the padding of 3 from the menu's ItemStyle.
	if item, both := row("Options"), row("Both"); both != item+4 {
		t.Errorf("row %v high with ItemStyle over Item, %v with Item alone; want 4 more", both, item)
	}
}

// TestMenuSeparatorStyle: Menu.SeparatorStyle and
// PopoverMenuButtonOptions.Separator style the line of a drawn menu's
// separators, and of its submenus', over the theme's look.
func TestMenuSeparatorStyle(t *testing.T) {
	red := style.RGB(255, 0, 0)
	tt := NewTester(func() {
		Column().Style(style.Padding(20), style.Gap(8), style.Align(style.Start)).Children(func() {
			Box().Style(style.Width(200), style.Height(60)).Label("Area").PopoverMenu(func(m *Menu) {
				m.Item("Open")
				m.Separator()
				m.Item("Close")
			})
			Box().Style(style.Width(200), style.Height(60)).Label("Inset").PopoverMenu(func(m *Menu) {
				m.SeparatorStyle(style.Margin(2, 12), style.Background(red))
				m.Item("Open")
				m.Separator()
				m.Submenu("More", func(m *Menu) {
					m.Item("A")
					m.Separator()
					m.Item("B")
				})
			})
			PopoverMenuButton("Actions", func(m *Menu) {
				m.Item("Open")
				m.Separator()
				m.Item("Close")
			}, PopoverMenuButtonOptions{Separator: style.MarginX(12)})
		})
	}, 600, 600)
	line := func() Rect {
		rs := menuBounds(tt, RoleSeparator, "")
		if len(rs) == 0 {
			t.Fatalf("no separator: %q", tt.Texts())
		}
		return rs[len(rs)-1]
	}
	tt.RightClick("Area")
	plain := line()
	open, _ := tt.AccessByRole(RoleMenuItem, "Open")
	if plain.H != 1 || plain.Y != open.Bounds.Y+open.Bounds.H+4 {
		t.Errorf("the theme's separator is at %v, below a row at %v", plain, open.Bounds)
	}
	tt.Key(0, KeyEscape)

	tt.RightClick("Inset")
	inset := line()
	open, _ = tt.AccessByRole(RoleMenuItem, "Open")
	if inset.X != plain.X+12 || inset.W != plain.W-24 || inset.H != 1 || inset.Y != open.Bounds.Y+open.Bounds.H+2 {
		t.Errorf("the styled separator is at %v, the theme's at %v", inset, plain)
	}
	tt.Advance(time.Second)
	// The line snaps to whole pixels: sample its middle, as inset.Y has a
	// fraction where the fonts' metrics do (Windows).
	c := tt.Image().RGBAAt(int(inset.X+inset.W/2), int(inset.Y+inset.H/2))
	if got := style.RGBA(c.R, c.G, c.B, float32(c.A)/255); got != red {
		t.Errorf("the styled separator paints %v, want %v", got, red)
	}
	tt.Key(0, KeyDown)
	tt.Key(0, KeyDown)
	tt.Key(0, KeyRight)
	if !tt.HasText("B") {
		t.Fatalf("the submenu did not open: %q", tt.Texts())
	}
	if sub := line(); sub.W != plain.W-24 {
		t.Errorf("the submenu's separator is %v wide, want %v", sub.W, plain.W-24)
	}
	tt.Key(0, KeyEscape)
	tt.Key(0, KeyEscape)

	tt.Click("Actions")
	if b := line(); b.W != plain.W-24 || b.H != 1 {
		t.Errorf("the menu button's separator is %v, want %v wide", b, plain.W-24)
	}
}

// TestMenuUnderAFinger: a menu that a finger opens highlights no item until
// one is touched, and Menu.HighlightStyle takes the place of the theme's
// highlight.
func TestMenuUnderAFinger(t *testing.T) {
	var lit []bool
	red := style.RGB(200, 10, 10)
	tt := NewTester(func() {
		Box().Style(style.Width(200), style.Height(40)).Label("Area").PopoverMenuButton(func(m *Menu) {
			m.HighlightStyle(style.Background(red))
			m.Item("Open").OnHighlight(func(on bool) { lit = append(lit, on) })
			m.Item("Close")
		})
	}, 400, 400)
	tt.FingerDown(Point{X: 20, Y: 20})
	tt.FingerUp(Point{X: 20, Y: 20})
	row, ok := tt.AccessByRole(RoleMenuItem, "Open")
	if !ok {
		t.Fatalf("a tap did not open the menu: %q", tt.Texts())
	}
	if len(lit) != 0 {
		t.Errorf("a tap highlighted the first item: %v", lit)
	}
	tt.Key(0, KeyDown)
	if len(lit) != 1 || !lit[0] {
		t.Fatalf("the down key told %v, not one highlight", lit)
	}
	r, g, b, _ := tt.Image().At(int(row.Bounds.X+row.Bounds.W-14), int(row.Bounds.Y+row.Bounds.H/2)).RGBA()
	if r>>8 != 200 || g>>8 != 10 || b>>8 != 10 {
		t.Errorf("the highlight is %d %d %d, not the menu's own", r>>8, g>>8, b>>8)
	}
}

// TestMenuLeavesTheKeyboard: a menu that a finger opens from a button that
// keeps the focus leaves it with the text input, so the screen's keyboard
// stays, also as an item is chosen. The arrows still reach the menu, and
// Escape closes it.
func TestMenuLeavesTheKeyboard(t *testing.T) {
	text := NewSignal("")
	chosen := ""
	tt := NewTester(func() {
		Box().Style(style.Direction(style.Vertical)).Children(func() {
			TextInput(text).Label("Note")
			Box().Style(style.Width(200), style.Height(40)).Label("Area").KeepFocus().PopoverMenuButton(func(m *Menu) {
				m.Item("Open").OnClick(func() { chosen = "Open" })
				m.Submenu("More", func(m *Menu) {
					m.Item("Deep").OnClick(func() { chosen = "Deep" })
				})
			})
		})
	}, 400, 400)
	tap := func(role AccessRole, name string) {
		t.Helper()
		n, ok := tt.AccessByRole(role, name)
		if !ok {
			t.Fatalf("no %s: %q", name, tt.Texts())
		}
		p := Point{X: n.Bounds.X + n.Bounds.W/2, Y: n.Bounds.Y + n.Bounds.H/2}
		tt.FingerDown(p)
		tt.FingerUp(p)
	}
	typing := func(when string) {
		t.Helper()
		if on, _ := tt.TextInputActive(); !on {
			t.Fatalf("the keyboard goes as %s", when)
		}
	}
	open := func() bool { _, ok := tt.AccessByRole(RoleMenuItem, "Open"); return ok }
	tap(RoleTextField, "Note")
	typing("the input takes the focus")

	tap(RoleMenuButton, "Area")
	typing("the menu opens")
	tap(RoleMenuItem, "Open")
	typing("an item is chosen")
	if chosen != "Open" || open() {
		t.Fatalf("chose %q, open %v", chosen, open())
	}

	tap(RoleMenuButton, "Area")
	tap(RoleMenuItem, "More")
	typing("a submenu opens")
	tap(RoleMenuItem, "Deep")
	typing("an item of the submenu is chosen")
	if chosen != "Deep" || open() {
		t.Fatalf("chose %q, open %v", chosen, open())
	}

	tap(RoleMenuButton, "Area")
	tt.Key(0, KeyEscape)
	typing("Escape closes the menu")
	if open() {
		t.Fatal("Escape does not close the menu")
	}

	chosen = ""
	tap(RoleMenuButton, "Area")
	tt.Key(0, KeyDown)
	tt.Key(0, KeyEnter)
	typing("the keys chose an item")
	if chosen != "Open" || open() {
		t.Fatalf("the keys chose %q, open %v", chosen, open())
	}
}

// TestMenuOverTheKeyboard: a menu and its submenu end over what covers the
// bottom of the window, also as it comes while they show, and scroll there.
func TestMenuOverTheKeyboard(t *testing.T) {
	tt := NewTester(func() {
		Box().Style(style.Width(120), style.Height(40), style.MarginTop(30)).Label("Area").PopoverMenuButton(func(m *Menu) {
			for i := range 11 {
				m.Item(fmt.Sprintf("Item %d", i+1))
			}
			m.Submenu("More", func(m *Menu) {
				for i := range 5 {
					m.Item(fmt.Sprintf("Deep %d", i+1))
				}
			})
		})
	}, 500, 500)
	const keyboard = 260
	inside := func(when, first string) {
		t.Helper()
		row, ok := tt.AccessByRole(RoleMenuItem, first)
		if !ok {
			t.Fatalf("%s: no %s: %q", when, first, tt.Texts())
		}
		var menu Rect
		for _, n := range tt.AccessAll() {
			if b := n.Bounds; n.Role == RoleMenu && b.X <= row.Bounds.X && b.X+b.W >= row.Bounds.X+row.Bounds.W {
				menu = b
			}
		}
		if menu.H < 60 || menu.Y < 20 || menu.Y+menu.H > 500-keyboard {
			t.Errorf("%s: the menu is at %v, and the keyboard starts at %d", when, menu, 500-keyboard)
		}
	}
	tt.SetInsets(20, 0, keyboard, 0)
	tt.Click("Area")
	inside("opened over the keyboard", "Item 1")
	tt.Key(0, KeyEscape)
	tt.SetInsets(20, 0, 0, 0)
	tt.Click("Area")
	tt.SetInsets(20, 0, keyboard, 0)
	inside("the keyboard came", "Item 1")
	tt.Key(0, KeyEnd)
	tt.Key(0, KeyRight)
	tt.Frame()
	inside("the submenu", "Deep 1")
	if last, ok := tt.AccessByRole(RoleMenuItem, "More"); !ok || last.Bounds.Y+last.Bounds.H > 500-keyboard {
		t.Errorf("the last item is not in sight: %v", last.Bounds)
	}
}
