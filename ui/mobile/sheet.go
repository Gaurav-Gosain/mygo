package mobile

import (
	"time"

	"github.com/Gaurav-Gosain/mygo/v2/style"
	"github.com/Gaurav-Gosain/mygo/v2/ui"
)

// SheetOptions are how a Sheet rests.
type SheetOptions struct {
	// Detents are the heights it rests at, as fractions of the window's,
	// in any order: UISheetPresentationController's medium and large are
	// {0.5, 0.92}. It opens at the first, and at 0.5 when there is none.
	Detents []float32
	// DetentsFunc returns the detents in place of Detents, which the sheet
	// follows while it shows, as one fitting a list that grows: a change
	// moves it, in the same order, to the detent it rests at, or the last.
	DetentsFunc func() []float32
	// NoGrabber hides the grabber at its top.
	NoGrabber bool
	// NoDismiss keeps it from going away by a drag, a tap outside or back.
	NoDismiss bool
	// Background is its color, the theme's Background when not set.
	Background style.Color
	// Label names it for assistive technology.
	Label string
	// Animation is how it comes up, goes to a detent and leaves, Snappy
	// when nil. A spring goes on at the speed of the finger that let go.
	Animation *ui.Animation
	// Shown, if set, follows how far in it shows, frame by frame: 0 out of
	// the window, 1 at its tallest detent, as for what is under it to step
	// back with it.
	Shown *ui.Signal[float32]
}

// fading is how long a sheet takes to fade while the system asks for less
// motion.
const fading = 150 * time.Millisecond

// closing is how long a sheet or a drawer takes to go, before it leaves
// the window.
const closing = 400 * time.Millisecond

// Sheet shows a panel coming up from the bottom of the window while open
// is true, over what is under it, dimmed: a finger drags it among its
// detents, and down and away, which sets open to false, as do a tap
// outside it and back (Android's, and Escape). What it holds that scrolls
// scrolls first.
//
//	mobile.Sheet(app.filters, mobile.SheetOptions{Detents: []float32{0.5, 0.92}}, func() {
//		ui.Text("Filters")
//	})
func Sheet(open *ui.Signal[bool], o SheetOptions, content func()) {
	c := ui.Current()
	// detents are the heights it rests at now, and tall the tallest.
	detents := func() []float32 {
		ds := o.Detents
		if o.DetentsFunc != nil {
			ds = o.DetentsFunc()
		}
		if len(ds) == 0 {
			ds = []float32{0.5}
		}
		return ds
	}
	tall := func() float32 {
		t := float32(0)
		for _, d := range detents() {
			t = max(t, d)
		}
		return t
	}
	bg := o.Background
	if !bg.IsSet() {
		bg = style.Palette.Background
	}
	// A clear panel, as iOS's action sheet's, casts no shadow.
	var shadow style.Attr
	if bg != style.Transparent {
		shadow = style.Shadow(style.BoxShadow{Y: -2, Blur: 16, Color: style.RGBA(0, 0, 0, 0.18)})
	}
	motion := ui.Snappy
	if o.Animation != nil {
		motion = *o.Animation
	}
	// detent is the detent it rests at, closed for none; shown says it is
	// in the window. It leaves the window as it closes, so that what is
	// under it takes the pointer at once, and goes down as it leaves.
	const closed = -1
	detent := ui.NewSignal(closed)
	shown := ui.NewSignal(false)
	size := c.Size()
	// place is where it rests: to is how far down from its tallest detent,
	// span its height, both of a window as high as window.
	type place struct{ to, span, window float32 }
	at := func() place {
		h, t, i := size.Get().Height, tall(), detent.Get()
		if i == closed {
			return place{t * h, t * h, h}
		}
		ds := detents()
		return place{(t - ds[min(i, len(ds)-1)]) * h, t * h, h}
	}
	now := func() place { return ui.Untrack(at) }
	// y is how far down it shows and dim how dark it is behind it. They are
	// painted without a binding, so they go on as it leaves the window.
	y, dim := ui.NewAnimated(now().to, motion), ui.NewAnimated(0, motion)
	d := newDrag(c, style.Vertical)
	d.pos = y
	send := func(velocity float32) {
		a := motion
		if a.Duration == 0 && velocity != 0 {
			a.Spring.Velocity = velocity
		}
		y.Animate(now().to, a)
	}
	thrown := float32(0)
	ui.Watch(at, func(p, was place) {
		switch v := y.Velocity(); {
		case p.window != was.window:
			d.dragging.Set(false)
			y.Jump(p.to)
			y.Stop()
		case p.span != was.span:
			// Its top stays where it shows as its height changes.
			y.Jump(y.Peek() + p.span - was.span)
			if d.dragging.Peek() {
				d.start -= p.span - was.span
				d.lo, d.hi = d.bounds()
				return
			}
			send(v)
		case p.to != was.to && !d.dragging.Peek():
			send(thrown)
		}
		thrown = 0
	})
	ui.Watch(func() float32 {
		span := tall() * size.Get().Height
		if span <= 0 {
			return 0
		}
		return max(0, min(1-y.Get()/span, 1))
	}, func(in, _ float32) {
		dim.Jump(in)
		if o.Shown != nil {
			o.Shown.Set(in)
		}
	})
	ui.Watch(open.Get, func(o, _ bool) {
		if !o {
			d.dragging.Set(false)
		}
		shown.Set(o)
		if o {
			detent.Set(0)
		} else {
			detent.Set(closed)
		}
	})
	dismiss := func() {
		if !o.NoDismiss {
			open.Set(false)
		}
	}
	safe := c.SafeArea()
	ui.Show(shown, func() {
		// It stays painted for as long as it takes to go down. While the
		// system asks for less motion it fades instead.
		stays := style.Exit(style.Opacity(0.99))
		leaves := &ui.Transition{Opacity: true, Animation: ui.Animation{Duration: fading}, ExitDuration: closing}
		if ui.Untrack(c.Preferences).ReduceMotion {
			stays = style.Of(style.Enter(style.Opacity(0)), style.Exit(style.Opacity(0)))
			leaves.ExitDuration = fading
		}
		stays = style.Of(stays, ui.Animate(leaves))
		ui.Overlay(func() {
			back := ui.Box().Style(style.Position(style.Absolute), style.Left(0), style.Top(0), style.Right(0), style.Bottom(0), stays).
				Modal().OverlayShortcut(0, ui.KeyEscape, dismiss).OnClick(dismiss)
			back.Children(func() {
				ui.Box().Style(style.Position(style.Absolute), style.Left(0), style.Top(0), style.Right(0), style.Bottom(0),
					style.Background(scrim(1)), ui.LiveOpacity(dim)).IgnoreInput(true)
				panel := ui.Column().Style(style.Position(style.Absolute), style.Left(0), style.Right(0), style.Bottom(0),
					style.Height(func() style.Length { return style.Percent(tall() * 100) }),
					style.Background(bg), style.Radius(overlayRadius()), shadow, ui.LivePose(ui.AnimatedPose{Y: y})).
					Role(ui.RoleDialog).Label(o.Label).OnClick(func() {}) // clicks in it stay in it
				d.on(panel)
				d.bounds = func() (float32, float32) {
					p := now()
					if o.NoDismiss {
						hi := float32(0)
						for _, v := range ui.Untrack(detents) {
							hi = max(hi, p.span-v*p.window)
						}
						return 0, hi
					}
					return 0, p.span
				}
				d.release = func(pos, velocity float32) {
					p := now()
					if !d.moved {
						send(0)
						return
					}
					// Twice as far as a page: a sheet is long, and a short
					// throw takes it away.
					to := pos + 2*throw(velocity)
					var points []float32
					for _, v := range ui.Untrack(detents) {
						points = append(points, p.span-v*p.window)
					}
					n := len(points)
					if !o.NoDismiss {
						points = append(points, p.span)
					}
					i := nearest(to, points)
					switch {
					case i == n:
						thrown = velocity
						open.Set(false)
					case i == detent.Peek():
						send(velocity)
					default:
						thrown = velocity
						detent.Set(i)
					}
				}
				panel.Children(func() {
					// Its color goes on a window down from its middle, past
					// its round corners: pulled up past its last detent,
					// as far as band lets it, it leaves no gap at the
					// window's bottom.
					ui.Box().Style(style.Position(style.Absolute), style.Left(0), style.Right(0), style.Top(style.Percent(50)),
						style.Background(bg), style.Dynamic(func() style.Attr { return style.Height(style.Percent(50 + 100/tall())) }))
					if !o.NoGrabber {
						ui.Box().Style(style.Width(36), style.Height(5), style.Radius(2.5), style.Background(style.Palette.TextMuted.Alpha(0.35)),
							style.AlignSelf(style.Center), style.NoShrink(true), style.Top(8))
						ui.Box().Style(style.Height(12), style.NoShrink(true))
					}
					// Clear of the home indicator, which it reaches down under.
					ui.Column().Style(style.Dynamic(func() style.Attr {
						return style.Of(style.Grow(1), style.Padding(0, 0, safe.Get().Bottom, 0))
					})).Children(content)
				})
			})
		})
	})
}

// Action is a choice of an ActionSheet.
type Action struct {
	Label string
	// Destructive shows that it destroys something, in the theme's Danger.
	Destructive bool
	// Disabled grays it, and it does nothing.
	Disabled bool
	// OnTap runs as it is chosen; the sheet then closes.
	OnTap func()
}

// ActionSheetOptions are what an ActionSheet says.
type ActionSheetOptions struct {
	Title, Message string
	// Cancel is what its button of going back says, "Cancel" by default.
	Cancel string
}

// ActionSheet shows a list of choices coming up from the bottom of the
// window while open is true: iOS's action sheet on Cupertino, a bottom
// sheet's list on Material, which scrolls where there are more than it has
// the room for. Choosing one, or going back, sets open to false.
func ActionSheet(open *ui.Signal[bool], o ActionSheetOptions, actions ...Action) {
	if o.Cancel == "" {
		o.Cancel = "Cancel"
	}
	if Current() == Cupertino {
		Sheet(open, SheetOptions{Detents: []float32{0.6}, NoGrabber: true, Background: style.Transparent, Label: o.Title}, func() {
			// Around its groups the sheet is clear: a tap there is outside it.
			ui.Column().Style(style.Padding(0, 8, 8, 8), style.Gap(8), style.Grow(1), style.Justify(style.End)).
				Role(ui.RoleNone).OnClick(func() { open.Set(false) }).Children(func() {
				ui.Column().Style(style.Background(style.Palette.Surface), style.Radius(14), style.Overflow(style.Clip)).
					Role(ui.RoleNone).OnClick(func() {}).Children(func() {
					if o.Title != "" || o.Message != "" {
						ui.Column().Style(style.Padding(14, 16), style.Align(style.Center), style.Gap(2)).Children(func() {
							if o.Title != "" {
								ui.Text(o.Title).Style(style.FontSize(13), style.FontWeight(style.Bold), style.TextColor(style.Palette.TextMuted))
							}
							if o.Message != "" {
								ui.Text(o.Message).Style(style.FontSize(13), style.TextColor(style.Palette.TextMuted), style.TextAlign(style.Center))
							}
						})
						ui.Divider()
					}
					ui.ScrollView().Children(func() {
						for i, a := range actions {
							if i > 0 {
								ui.Divider()
							}
							actionRow(a, open, 57, true)
						}
					})
				})
				cancel := ui.Row().BaseStyle(style.Direction(style.Horizontal), style.Height(57), style.NoShrink(true), style.Align(style.Center), style.Justify(style.Center),
					style.Background(style.Palette.Surface), style.Radius(14), pressStyle()).Role(ui.RoleButton).Label(o.Cancel).
					OnClick(func() { open.Set(false) })
				cancel.Children(func() {
					ui.Text(o.Cancel).Style(style.FontWeight(style.Bold), style.TextColor(style.Palette.Accent), style.FontSize(20))
				})
			})
		})
		return
	}
	Sheet(open, SheetOptions{Detents: []float32{0.5}, Label: o.Title}, func() {
		ui.Column().Style(style.Grow(1)).Children(func() {
			if o.Title != "" {
				ui.Text(o.Title).Style(style.TextColor(style.Palette.TextMuted), style.Padding(12, 24))
			}
			ui.ScrollView().Style(style.Grow(1)).Children(func() {
				for _, a := range actions {
					actionRow(a, open, 52, false)
				}
			})
		})
	})
}

func actionRow(a Action, open *ui.Signal[bool], height float32, centered bool) {
	color := style.Palette.Accent
	size := float32(20)
	justify := style.Center
	if !centered {
		color, size, justify = style.Palette.Text, 16, style.Start
	}
	if a.Destructive {
		color = style.Palette.Danger
	}
	row := ui.Row().BaseStyle(style.Direction(style.Horizontal), style.Height(height), style.Align(style.Center), style.Justify(justify),
		style.Padding(0, 24), pressStyle(), style.Disabled(style.Opacity(0.4))).
		Role(ui.RoleButton).Label(a.Label).Disabled(a.Disabled).OnClick(func() {
		open.Set(false)
		if a.OnTap != nil {
			a.OnTap()
		}
	})
	row.Children(func() { ui.Text(a.Label).Style(style.TextColor(color), style.FontSize(size)) })
	press(row)
}
