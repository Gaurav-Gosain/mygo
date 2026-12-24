package mobile

import (
	"slices"
	"strings"
	"testing"

	androidHost "github.com/Gaurav-Gosain/mygo/v2/internal/mobile/android"
	"github.com/Gaurav-Gosain/mygo/v2/internal/mobile/wire"
	"github.com/Gaurav-Gosain/mygo/v2/internal/platform"
	"github.com/Gaurav-Gosain/mygo/v2/internal/wait"
)

// The result of a page's script answers no other request: not a plugin's
// call, whose number a page may guess, which takes its own answer after it.
func TestAPageAnswersNoNativeCall(t *testing.T) {
	b, h := startBackend(t)
	got := make(chan string, 2)
	onMain(b, func() {
		b.PluginCall("dictate", "listen", []byte("{}"), func(d []byte, err error) { got <- string(d) })
	})
	wait.Until(t, "the call", func() bool { return h.called(wire.CallPluginCall) })
	for _, op := range []uint64{wire.EventAsyncResult, wire.EventCaptured, wire.EventNotifyDone, wire.EventPluginResult} {
		result := "of the page"
		if op == wire.EventPluginResult {
			result = "of the plugin"
		}
		deliver(encodeEvent(func(w *wire.Writer) {
			w.Uvarint(op)
			w.Int(1)
			w.String(result)
			w.String("")
			w.String("")
		}), false)
	}
	if s := <-got; s != "of the plugin" {
		t.Errorf("the plugin's call was answered with %q", s)
	}
}

// The host hears which pages are untrusted, the origins a page is held to and
// the proxy of its other connections.
func TestTheHostHoldsAPageToItsOrigins(t *testing.T) {
	b, h := startBackend(t)
	only := []string{"http://a.preview.localhost:8080"}
	onMain(b, func() {
		if _, err := b.NewWindow(&platform.WindowOptions{Untrusted: true, OnlyOrigins: only, OriginProxy: "127.0.0.1:9"}, &winHandler{}); err != nil {
			t.Error(err)
		}
	})
	h.mu.Lock()
	defer h.mu.Unlock()
	for _, m := range h.msgs {
		r := wire.Reader{Buf: m}
		if r.Uvarint() != wire.CallCreateWindow {
			continue
		}
		_, _, _, _, _, _, _, _ = r.Int(), r.Bool(), r.Bool(), r.Int(), r.Bool(), r.Strings(), r.Strings(), r.Strings()
		_, _, _, _, _, _, _, _ = r.String(), r.String(), r.Bool(), r.Bool(), r.Bool(), r.Bool(), r.Bool(), r.Bool()
		_, _, _, _ = r.Int(), r.String(), r.String(), r.Int()
		if untrusted, origins, proxy := r.Bool(), r.Strings(), r.String(); !untrusted || !slices.Equal(origins, only) || proxy != "127.0.0.1:9" {
			t.Errorf("the host is asked for a page with Untrusted %v, OnlyOrigins %q and OriginProxy %q", untrusted, origins, proxy)
		}
		return
	}
	t.Error("the host made no window")
}

type askedHandler struct {
	winHandler
	asked func(multiple bool, answer func(open bool))
}

func (h *askedHandler) FilesAsked(multiple bool, answer func(open bool)) { h.asked(multiple, answer) }

// The picker opens for a file input when the app says so, and only for the
// input it was asked for. Without the app's answer it stays closed.
func TestTheAppDecidesOnAFileInput(t *testing.T) {
	b, h := startBackend(t)
	var ids [2]int
	onMain(b, func() {
		for i, wh := range []platform.WindowHandler{&winHandler{}, &askedHandler{asked: func(multiple bool, answer func(bool)) { answer(multiple) }}} {
			w, err := b.NewWindow(&platform.WindowOptions{Untrusted: true}, wh)
			if err != nil {
				t.Error(err)
				return
			}
			ids[i] = w.(*window).id
		}
	})
	answers := func() (got [][3]int) {
		h.mu.Lock()
		defer h.mu.Unlock()
		for _, m := range h.msgs {
			r := wire.Reader{Buf: m}
			if r.Uvarint() == wire.CallAnswerFiles {
				a := [3]int{r.Int(), r.Int()}
				if r.Bool() {
					a[2] = 1
				}
				got = append(got, a)
			}
		}
		return got
	}
	for i, id := range []int{ids[0], ids[1], ids[1], 99} {
		deliver(encodeEvent(func(w *wire.Writer) {
			w.Uvarint(wire.EventFilesAsked)
			w.Int(id)
			w.Int(i + 1)
			w.Bool(i != 2)
		}), false)
	}
	wait.Until(t, "the answers", func() bool { return len(answers()) == 4 })
	want := [][3]int{{ids[0], 1, 0}, {ids[1], 2, 1}, {ids[1], 3, 0}, {99, 4, 0}}
	if got := answers(); !slices.Equal(got, want) {
		t.Errorf("the host is told %v, want %v", got, want)
	}
}

// A window that closed goes nowhere and opens nothing, neither here nor in
// another app.
func TestAClosedWindowOpensNothing(t *testing.T) {
	startBackend(t)
	nav := wire.Reader{Buf: deliver(encodeEvent(func(w *wire.Writer) {
		w.Uvarint(wire.EventWillNavigate)
		w.Int(99)
		w.String("tel:1")
		for range 4 {
			w.Bool(true)
		}
	}), true)}
	if nav.Bool() {
		t.Error("the page of a closed window goes to another app")
	}
	open := wire.Reader{Buf: deliver(encodeEvent(func(w *wire.Writer) {
		w.Uvarint(wire.EventNewWindow)
		w.Int(99)
		w.String("https://a.example/")
		w.Bool(true)
	}), true)}
	if !open.Bool() {
		t.Error("the page of a closed window opens another app")
	}
}

// Nothing runs the Android host's Kotlin here, so its source is read: an
// untrusted page's file input waits for the app, no answer of the app's opens
// nothing, a lock that goes leaves no origin behind, and the interface a page
// can call takes a name of callAsync's in place of a request's number and
// holds the bodies of its own web view.
func TestTheAndroidHostGivesAPageNoWayOut(t *testing.T) {
	src, err := androidHost.Files.ReadFile("mygo/src/main/java/dev/mygo/WebWindow.kt")
	if err != nil {
		t.Fatal(err)
	}
	part := func(from, to string) string {
		_, s, ok := strings.Cut(string(src), from)
		s, _, end := strings.Cut(s, to)
		if !ok || !end {
			t.Fatalf("the host has no %q", from)
		}
		return s
	}
	if s := part("override fun onShowFileChooser(", "\n        }\n"); !strings.Contains(s, "if (!untrusted) return pickFiles(") || strings.Count(s, "pickFiles(") != 1 || strings.Contains(s, "startActivity") {
		t.Errorf("the file picker starts for an untrusted page:\n%s", s)
	}
	for _, line := range strings.Split(string(src), "\n") {
		if strings.Contains(line, "reply != null && !") && !strings.Contains(line, "gesture && reply != null && !NewWindowReply(reply).handled") || strings.Contains(line, "reply == null ||") && strings.Contains(line, "handled") {
			t.Errorf("no answer counts as a yes: %s", line)
		}
	}
	if s := part("override fun onCreateWindow(", "\n        }\n"); !strings.Contains(s, "if (untrusted && !gesture) return false") || !strings.Contains(s, "ui.postDelayed({ endProbe(probe) }") {
		t.Errorf("the web view of a new window stays:\n%s", s)
	}
	if s := part("fun release(", "\n    }\n"); !strings.Contains(s, "apply") {
		t.Errorf("the origins of a closed window stay:\n%s", s)
	}
	if s := part("fun activityResult(", "\n        }\n"); !strings.Contains(s, "clip.itemCount") {
		t.Errorf("the page gets no more than one file:\n%s", s)
	}
	if s := part("private inner class Bridge {", "\n    }\n"); !strings.Contains(s, "mainFrame = true, app = !untrusted)") {
		t.Errorf("without a message listener an untrusted page puts bodies aside:\n%s", s)
	}
	posted := part("private fun posted(", "\n    }\n")
	if strings.Contains(posted, "Schemes.") || !strings.Contains(posted, "bodies.put(") {
		t.Errorf("the bodies of a page leave its web view:\n%s", posted)
	}
	if !strings.Contains(posted, "calls.remove(p.name)?.let") {
		t.Errorf("the interface of pages answers without a name:\n%s", posted)
	}
	if s := part("fun callAsync(", "\n    }\n"); !strings.Contains(s, "BigInteger(128, random)") || strings.Contains(s, ",$req)") {
		t.Errorf("a page can guess the name of a request:\n%s", s)
	}
}
