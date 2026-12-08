//go:build darwin

package metal

import (
	"runtime"
	"sync"
	"unsafe"
)

// Prewarm starts making the shader's library and the general pipelines of
// windows of 8-bit color, with the system's default GPU, on goroutines of
// their own. Package ui calls it as the program starts. With Metal's
// caches cold, as after an install or an update, they take about a fifth
// of a second, which a window's first frame waited for; made while the
// app starts, they are ready, or nearly, by then. A renderer on that GPU
// takes them rather than make them again, so with the caches warm nothing
// is made twice. It does nothing on iOS, nor after its first call.
func Prewarm() {
	warm.once.Do(func() {
		if runtime.GOOS == "ios" {
			return
		}
		warm.done = make(chan struct{})
		go func() {
			defer close(warm.done)
			if load() == nil {
				pool(warm.make)
			}
		}()
	})
}

// prewarmed is what Prewarm made, for the program's life (owned), once
// done is closed: r is nil when it made nothing.
type prewarmed struct {
	once sync.Once
	done chan struct{}
	r    *Renderer
	f    formatState
}

var warm prewarmed

func (w *prewarmed) make() {
	r := &Renderer{}
	if r.init() != nil {
		release(&r.device)
		return
	}
	lib := r.compiledLibrary()
	if lib == 0 {
		var errObj id
		lib = send(r.device, "newLibraryWithSource:options:error:", nsString(shaderSource), 0, uintptr(unsafe.Pointer(&errObj)))
	}
	if lib == 0 {
		release(&r.device)
		return
	}
	w.f.format = pixelFormatBGRA8Unorm
	if r.buildPipelines(lib, &w.f) != nil {
		release(&lib)
		release(&r.device)
		return
	}
	r.lib = lib
	w.r = r
}

// takeWarm gives r, which has no library yet, the library and pipelines
// Prewarm made for f's format, waiting for them, retained, and reports
// whether it did: not for another format or GPU, nor when Prewarm was
// not called or made nothing.
func (r *Renderer) takeWarm(f *formatState) bool {
	if warm.done == nil || f.format != pixelFormatBGRA8Unorm {
		return false
	}
	<-warm.done
	w := warm.r
	if w == nil || w.device != r.device || w.canSpecialize != r.canSpecialize {
		return false
	}
	r.lib = send(w.lib, "retain")
	for _, p := range [...]struct {
		to   *id
		from id
	}{
		{&f.pipeline, warm.f.pipeline}, {&f.holePipe, warm.f.holePipe}, {&f.opaquePipe, warm.f.opaquePipe},
		{&f.downPipe, warm.f.downPipe}, {&f.blurPipe, warm.f.blurPipe},
	} {
		*p.to = send(p.from, "retain")
	}
	return true
}
