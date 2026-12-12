//go:build linux && !android && (amd64 || arm64)

package linux

import (
	"image"
	"slices"
	"sync"
	"syscall"
	"time"
	"unsafe"

	"github.com/ebitengine/purego"
)

// A frame drawn in memory reaches GTK without a copy of the whole window:
// g_bytes_new copied all of it each frame, 20 MB at 2880×1800, which took
// most of a frame's time while typing. The surface keeps a few buffers
// that GTK's textures wrap (g_bytes_new_with_free_func), brings the one
// GTK let go of up to date by copying only what changed since its frame,
// and reuses it once GTK frees the texture's bytes. Where every buffer is
// still held, the frame is copied as before.

// trimAfter is how long after its last frame a surface keeps the buffers
// GTK does not hold: memory of frames that no longer change.
const trimAfter = 2 * time.Second

// maxShared is how many buffers a surface keeps: the frame GTK shows, the
// one its last render still holds, and the one drawn next.
const maxShared = 3

// shareHistory is how many frames of damage a surface remembers.
const shareHistory = 8

// sharedBuf is a frame's buffer that GTK's texture of it reads in place.
type sharedBuf struct {
	mem          []byte // mapped, outside the Go heap
	stride, w, h int
	frame        uint64 // the frame its pixels are of, 0 for none
	held, dead   bool   // GTK holds bytes of it; the surface dropped it
}

// frameShare is a surface's buffers and the damage of its last frames.
type frameShare struct {
	bufs  []*sharedBuf
	frame uint64
	// damage[i] is the damage of frame frame-len(damage)+1+i, nil for a
	// frame that changed everything.
	damage [][]image.Rectangle
	// last is when the last frame was presented.
	last time.Time
}

var (
	shareMu      sync.Mutex
	shareByID    = map[uintptr]*sharedBuf{}
	shareNextID  uintptr
	shareRelease uintptr
	shareOnce    sync.Once
	// trimming are the shares a timeout trims once their frames stop,
	// on the main thread (trimShares).
	trimming    []*frameShare
	trimTimeout uintptr

	gBytesNewWithFreeFunc func(data unsafe.Pointer, size uintptr, free, user uintptr) ptr
)

func initShare() {
	mustBind(libGLib, &gBytesNewWithFreeFunc, "g_bytes_new_with_free_func")
	trimTimeout = purego.NewCallback(func(ptr) int32 { return trimShares() })
	shareRelease = purego.NewCallback(func(id uintptr) {
		shareMu.Lock()
		defer shareMu.Unlock()
		b := shareByID[id]
		delete(shareByID, id)
		if b == nil {
			return
		}
		b.held = false
		if b.dead {
			b.unmap()
		}
	})
}

func (b *sharedBuf) unmap() {
	if b.mem != nil {
		syscall.Munmap(b.mem)
		b.mem = nil
	}
}

// bytes returns a GBytes of pix, a frame of the given size whose damage
// since the last frame is damage (nil for all of it), that reads the
// pixels in place, or 0 where no buffer is free.
func (f *frameShare) bytes(pix []byte, stride, w, h int, damage []image.Rectangle) ptr {
	shareOnce.Do(initShare)
	f.frame++
	f.last = time.Now()
	if !slices.Contains(trimming, f) {
		if len(trimming) == 0 {
			gTimeoutAdd(uint32(trimAfter/time.Millisecond), trimTimeout, 0)
		}
		trimming = append(trimming, f)
	}
	var d []image.Rectangle
	if damage != nil {
		d = append(make([]image.Rectangle, 0, len(damage)), damage...)
	}
	f.damage = append(f.damage, d)
	if len(f.damage) > shareHistory {
		f.damage = f.damage[1:]
	}
	shareMu.Lock()
	defer shareMu.Unlock()
	var b *sharedBuf
	kept := f.bufs[:0]
	for _, c := range f.bufs {
		if c.stride != stride || c.w != w || c.h != h {
			c.dead = true
			if !c.held {
				c.unmap()
			}
			continue
		}
		kept = append(kept, c)
		if !c.held && (b == nil || c.frame > b.frame) {
			b = c
		}
	}
	f.bufs = kept
	n := stride * h
	if b == nil {
		if len(f.bufs) >= maxShared {
			return 0
		}
		mem, err := syscall.Mmap(-1, 0, n, syscall.PROT_READ|syscall.PROT_WRITE, syscall.MAP_ANON|syscall.MAP_PRIVATE)
		if err != nil {
			return 0
		}
		b = &sharedBuf{mem: mem, stride: stride, w: w, h: h}
		f.bufs = append(f.bufs, b)
	}
	f.update(b, pix)
	b.frame, b.held = f.frame, true
	shareNextID++
	shareByID[shareNextID] = b
	return gBytesNewWithFreeFunc(unsafe.Pointer(&b.mem[0]), uintptr(n), shareRelease, shareNextID)
}

// update copies into b what changed since its frame: all of pix where its
// frame is too old, or a frame since changed everything.
func (f *frameShare) update(b *sharedBuf, pix []byte) {
	behind := f.frame - b.frame
	if b.frame == 0 || behind > uint64(len(f.damage)) {
		copy(b.mem, pix[:b.stride*b.h])
		return
	}
	bounds := image.Rect(0, 0, b.w, b.h)
	for _, d := range f.damage[len(f.damage)-int(behind):] {
		if d == nil {
			copy(b.mem, pix[:b.stride*b.h])
			return
		}
	}
	for _, d := range f.damage[len(f.damage)-int(behind):] {
		for _, r := range d {
			r = r.Intersect(bounds)
			if r.Empty() {
				continue
			}
			for y := r.Min.Y; y < r.Max.Y; y++ {
				o := y*b.stride + r.Min.X*4
				copy(b.mem[o:o+r.Dx()*4], pix[o:o+r.Dx()*4])
			}
		}
	}
}

// trimShares drops the buffers GTK does not hold of the shares whose
// frames stopped, and reports whether to run again, for those that did not.
func trimShares() int32 {
	now := time.Now()
	trimming = slices.DeleteFunc(trimming, func(f *frameShare) bool {
		if now.Sub(f.last) < trimAfter {
			return false
		}
		f.trim()
		return true
	})
	if len(trimming) == 0 {
		return 0 // G_SOURCE_REMOVE
	}
	return 1
}

// trim drops the buffers GTK does not hold.
func (f *frameShare) trim() {
	shareMu.Lock()
	defer shareMu.Unlock()
	f.bufs = slices.DeleteFunc(f.bufs, func(b *sharedBuf) bool {
		if b.held {
			return false
		}
		b.unmap()
		return true
	})
}

// release drops the buffers, once GTK lets go of those it holds.
func (f *frameShare) release() {
	shareMu.Lock()
	defer shareMu.Unlock()
	for _, b := range f.bufs {
		b.dead = true
		if !b.held {
			b.unmap()
		}
	}
	f.bufs, f.damage = nil, nil
	trimming = slices.DeleteFunc(trimming, func(g *frameShare) bool { return g == f })
}
