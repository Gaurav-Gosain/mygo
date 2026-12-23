package mygo

import "sync"

// FileRequest is a file input of an untrusted page that the user tapped, and
// which waits for Open or Cancel. Both work from any goroutine, once.
type FileRequest struct {
	// Multiple is true for an input that takes more than one file.
	Multiple bool

	once   sync.Once
	answer func(open bool)
}

// Open shows the system's file picker. The page then reads the files that the
// user picks, and no others. It does nothing once the page is gone.
func (r *FileRequest) Open() { r.say(true) }

// Cancel leaves the input as it is.
func (r *FileRequest) Cancel() { r.say(false) }

func (r *FileRequest) say(open bool) {
	r.once.Do(func() { onMain(func() { r.answer(open) }) })
}

// SetFileRequestHandler decides on the file inputs of an untrusted page (see
// PageOptions.Untrusted) on Android, where the page opens no file picker by
// itself: fn runs on the main thread, and asks the user in the app's own UI
// before it opens the picker. The input takes no other tap until the request
// has its answer. nil restores the default, which cancels each request.
func (p *Page) SetFileRequestHandler(fn func(r *FileRequest)) {
	p.w.mu.Lock()
	p.w.fileHandler = fn
	p.w.mu.Unlock()
}

// FilesAsked is of platform.FileAsker.
func (h *windowHandler) FilesAsked(multiple bool, answer func(open bool)) {
	h.w.mu.Lock()
	fn := h.w.fileHandler
	h.w.mu.Unlock()
	if fn == nil {
		answer(false)
		return
	}
	fn(&FileRequest{Multiple: multiple, answer: answer})
}
