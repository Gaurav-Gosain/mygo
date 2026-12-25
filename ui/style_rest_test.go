package ui

import (
	"fmt"
	"runtime"
	"testing"
	"time"
	"unsafe"

	"github.com/Gaurav-Gosain/mygo/v2/internal/platform"
	"github.com/Gaurav-Gosain/mygo/v2/style"
)

// TestStyleTableAtRest checks that a window whose content was made anew
// many times keeps, once idle, a style table near the styles its
// elements hold: it sweeps, packs the styles held low and gives back the
// table's free end (restStyles).
func TestStyleTableAtRest(t *testing.T) {
	const n = 200
	s := &pacedSurface{}
	gen := NewSignal(0)
	size := NewMemo(func() float32 { return 13 })
	ramp := style.Of(style.FontSize(size), style.LineHeight(1.4))
	h, frame, _ := pacedHost(t, s, func() {
		Column().Children(func() {
			Dynamic(func() {
				g := gen.Get()
				for i := range n {
					Text(fmt.Sprint(g, ".", i)).Style(ramp, style.TextColor(style.RGB(uint8(g), 0, 0)))
				}
			})
		})
	})
	s.h = h
	h.conn.Post = func(fn func()) { fn() }
	frame()
	busiest := 0
	for i := range 60 {
		gen.Set(i + 1)
		frame()
		busiest = max(busiest, len(h.e.styles.list))
	}
	// What the idle timer runs on the main thread, frameIdle after the
	// last frame.
	h.lastPresent = time.Time{}
	h.idle()
	tb := &h.e.styles
	inUse := len(tb.list) - len(tb.free)
	t.Logf("busiest %d slots; at rest %d (%d in use), cap %d", busiest, len(tb.list), inUse, cap(tb.list))
	if len(tb.list) > 2*inUse+64 {
		t.Errorf("at rest the table has %d slots for %d in use", len(tb.list), inUse)
	}
	if cap(tb.list) > 4*len(tb.list) {
		t.Errorf("at rest the table's array has %d slots for %d", cap(tb.list), len(tb.list))
	}
	if busiest < 2*len(tb.list) {
		t.Fatalf("the busiest table, %d slots, was not much over the table at rest, %d: the test shows nothing", busiest, len(tb.list))
	}
	// It draws on after: a slot made again past the cut keeps its
	// generation, and the window shows what was made last.
	gen.Set(1000)
	frame()
	want := fmt.Sprint(1000, ".", n-1)
	for _, a := range h.e.accessTree().Nodes {
		if a.Role == platform.RoleText && a.Label == want {
			return
		}
	}
	t.Errorf("after the rest, the window does not show %q", want)
}

// TestStyleRestWaitsForTheNextIdle checks that an idle that may not rest
// the style table, as one run under a modal's run loop while an event is
// handled, has the next idle rest it.
func TestStyleRestWaitsForTheNextIdle(t *testing.T) {
	o := newRemadeOutOfSight(t, 50)
	for g := range 30 {
		o.gen.Set(g + 1)
		o.event(platform.SurfaceEvent{Kind: platform.SurfaceFrame})
	}
	n := len(o.e.styles.list)
	o.idleArmed = false
	o.e.handling++
	o.lastPresent = time.Time{}
	o.idle()
	o.e.handling--
	if len(o.e.styles.list) != n {
		t.Fatalf("rested while handling an event: %d slots, was %d", len(o.e.styles.list), n)
	}
	if !o.idleArmed {
		t.Fatal("no idle waits to rest the table")
	}
	o.lastPresent = time.Time{}
	o.idle()
	if 2*len(o.e.styles.list) > n {
		t.Fatalf("the next idle did not rest: %d slots, was %d", len(o.e.styles.list), n)
	}
}

// TestStyleTableShrinksAfterPagesClose checks that a window whose pages open
// and close repeatedly returns dead style rows and shrinks its style table
// once settled, even while a background animation keeps frames running.
func TestStyleTableShrinksAfterPagesClose(t *testing.T) {
	const (
		pagesPerRound = 10
		rounds        = 50
		rowsPerPage   = 60
	)
	slotBytes := int(unsafe.Sizeof(cstyle{}) + unsafe.Sizeof(layMeta{}) + unsafe.Sizeof(uint32(0)) + unsafe.Sizeof(uint64(0)) + unsafe.Sizeof(uint8(0)))
	heapBytes := func() uint64 {
		runtime.GC()
		runtime.GC()
		var ms runtime.MemStats
		runtime.ReadMemStats(&ms)
		return ms.HeapAlloc
	}

	for _, tc := range []struct {
		name      string
		fontFirst bool
		stack     bool
	}{
		{"stacked_ramp_10x50", false, true},
		{"sequential_ramp_10x50", false, false},
		{"stacked_face_10x50", true, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			openPages := NewSignal(0)
			gen := NewSignal(0)
			dot := NewSignal(0)
			size := NewMemo(func() float32 { return 14 })
			var ramp style.Attr
			if tc.fontFirst {
				ramp = style.Of(style.Font("Inter"), style.FontSize(size), style.LineHeight(1.4), style.FontWeight(style.Medium))
			} else {
				ramp = style.Of(style.FontSize(size), style.LineHeight(1.4), style.FontWeight(style.Medium))
			}

			tt := NewTester(func() {
				Column().Children(func() {
					Row().Children(func() {
						Box().Style(style.Size(style.Px(8)), style.Radius(4), style.Opacity(func() float32 {
							return 0.4 + 0.6*float32(dot.Get()%2)
						}))
						for i := range 20 {
							Text(fmt.Sprint("home ", i)).Style(ramp, style.TextColor(style.RGB(220, 220, 220)))
						}
					})
					Dynamic(func() {
						n := openPages.Get()
						g := gen.Get()
						for p := range n {
							Column().Style(style.Padding(12), style.Gap(4), style.Background(style.RGB(uint8(16+p), 18, 24))).Children(func() {
								for i := range rowsPerPage {
									Text(fmt.Sprint("p", g, ".", p, ".", i)).Style(
										ramp,
										style.TextColor(style.RGB(uint8((g+p)%200+30), uint8(100+i%100), 200)),
									)
								}
							})
						}
					})
				})
			}, 393, 852)
			defer tt.Close()

			tt.Frame()
			baseHeap := heapBytes()
			tb := &tt.e.styles
			baseLen, baseCap := len(tb.list), cap(tb.list)

			step := func() {
				dot.Set(dot.Peek() + 1)
				tt.Frame()
			}
			peakLen, peakCap := baseLen, baseCap
			for r := range rounds {
				if tc.stack {
					for p := 1; p <= pagesPerRound; p++ {
						gen.Set(r*pagesPerRound + p)
						openPages.Set(p)
						step()
						peakLen = max(peakLen, len(tb.list))
						peakCap = max(peakCap, cap(tb.list))
					}
					for p := pagesPerRound - 1; p >= 0; p-- {
						openPages.Set(p)
						step()
					}
				} else {
					for p := range pagesPerRound {
						gen.Set(r*pagesPerRound + p + 1)
						openPages.Set(1)
						step()
						peakLen = max(peakLen, len(tb.list))
						peakCap = max(peakCap, cap(tb.list))
					}
					openPages.Set(0)
					step()
				}
				for range 6 {
					step()
				}
			}
			for range 16 {
				step()
			}
			endHeap := heapBytes()
			endLen, endCap, endFree := len(tb.list), cap(tb.list), len(tb.free)
			inUse := endLen - endFree
			t.Logf("base(len=%d cap=%d heap=%.2fMiB) peak(len=%d cap=%d capMem=%.2fMiB) end(len=%d live=%d free=%d cap=%d capMem=%.2fMiB heap=%.2fMiB)",
				baseLen, baseCap, float64(baseHeap)/(1<<20),
				peakLen, peakCap, float64(peakCap*slotBytes)/(1<<20),
				endLen, inUse, endFree, endCap, float64(endCap*slotBytes)/(1<<20), float64(endHeap)/(1<<20))
			if endLen > 2*inUse+64 {
				t.Errorf("after pages closed, table kept %d slots for %d in use", endLen, inUse)
			}
			if endCap > max(4*endLen, 128) {
				t.Errorf("after pages closed, table array kept cap %d for %d slots", endCap, endLen)
			}
			gen.Set(9999)
			openPages.Set(1)
			step()
			want := fmt.Sprintf("p9999.0.%d", rowsPerPage-1)
			if !tt.HasText(want) {
				t.Errorf("after shrink, reopening a page does not show %q", want)
			}
		})
	}
}

// TestStyleTableReleasesOwnSlotsOnRecycle checks that retiring elements with
// private hashOwn layers and ping-pong merge slots returns those slots to the
// free list during recycle so subsequent mounts reuse them without growing.
func TestStyleTableReleasesOwnSlotsOnRecycle(t *testing.T) {
	show := NewSignal(true)
	tick := NewSignal(0)
	tt := NewTester(func() {
		Column().Children(func() {
			Show(show.Get, func() {
				for i := range 120 {
					Box().Style(style.Width(float32(10+i%5)), style.Height(func() style.Length {
						return style.Px(float32(10 + tick.Get() + i%3))
					}), style.Background(style.RGB(10, 20, 30)))
				}
			})
		})
	}, 400, 400)
	defer tt.Close()

	tt.Frame()
	tick.Set(1)
	tt.Frame()
	tick.Set(2)
	tt.Frame()
	tb := &tt.e.styles
	afterMount := len(tb.list)

	for r := range 10 {
		show.Set(false)
		tt.Frame()
		if len(tb.free) < 360 {
			t.Fatalf("round %d: recycle freed %d slots, want at least 360", r, len(tb.free))
		}
		tick.Set(0)
		show.Set(true)
		tt.Frame()
		tick.Set(1)
		tt.Frame()
		tick.Set(2)
		tt.Frame()
	}
	if len(tb.list) > afterMount+16 {
		t.Fatalf("style table grew across 10 mount/unmount cycles: %d slots (started %d)", len(tb.list), afterMount)
	}
}

// TestStyleTableInitialBoundLayersShared checks that multi-layer elements with
// bound properties deduplicate their styles on initial mount and still fork
// private slots cleanly when the bound value changes.
func TestStyleTableInitialBoundLayersShared(t *testing.T) {
	size := NewSignal(float32(14))
	show := NewSignal(true)
	var sample Element
	tt := NewTester(func() {
		Column().Children(func() {
			Show(show.Get, func() {
				for i := range 200 {
					el := Text(fmt.Sprint("row ", i)).Style(
						style.Font("Inter"),
						style.FontSize(size),
						style.LineHeight(1.4),
						style.TextColor(style.RGB(200, 200, 200)),
					)
					if i == 0 {
						sample = el
					}
				}
			})
		})
	}, 400, 800)
	defer tt.Close()

	tt.Frame()
	tb := &tt.e.styles
	if len(tb.list) > 32 {
		t.Fatalf("200 identical multi-layer bound texts used %d style slots, want at most 32", len(tb.list))
	}
	if got := tt.e.style(sample.id).FontSize; got != 14 {
		t.Fatalf("initial FontSize = %v, want 14", got)
	}
	size.Set(18)
	tt.Frame()
	if got := tt.e.style(sample.id).FontSize; got != 18 {
		t.Fatalf("updated FontSize = %v, want 18", got)
	}
	show.Set(false)
	for range 16 {
		tt.Frame()
	}
	if len(tb.list) > 32 {
		t.Fatalf("after removal and settle, table kept %d slots, want at most 32", len(tb.list))
	}
}
