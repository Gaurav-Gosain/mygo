package mobile

import (
	"slices"
	"strings"
	"testing"

	androidHost "github.com/Gaurav-Gosain/mygo/internal/mobile/android"
	"github.com/Gaurav-Gosain/mygo/internal/mobile/wire"
	"github.com/Gaurav-Gosain/mygo/internal/platform"
	"github.com/Gaurav-Gosain/mygo/internal/wait"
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

// The host hears which pages are untrusted and the origins a page is held to,
// and takes WebRTC from every frame of such a page, also after the app gives
// it other scripts.
func TestTheHostHoldsAPageToItsOrigins(t *testing.T) {
	b, h := startBackend(t)
	only := []string{"http://a.preview.localhost:8080"}
	onMain(b, func() {
		w, err := b.NewWindow(&platform.WindowOptions{Untrusted: true, OnlyOrigins: only}, &winHandler{})
		if err != nil {
			t.Error(err)
			return
		}
		w.SetUserScripts([]platform.UserScript{{Source: "app()"}})
	})
	wait.Until(t, "the app's scripts", func() bool { return h.called(wire.CallSetUserScripts) })
	seen := 0
	h.mu.Lock()
	defer h.mu.Unlock()
	for _, m := range h.msgs {
		r := wire.Reader{Buf: m}
		var scripts, flags []string
		switch r.Uvarint() {
		case wire.CallCreateWindow:
			_, _, _, _, _, _ = r.Int(), r.Bool(), r.Bool(), r.Int(), r.Bool(), r.Strings()
			scripts, flags = r.Strings(), r.Strings()
			_, _, _, _, _, _, _ = r.String(), r.String(), r.Bool(), r.Bool(), r.Bool(), r.Bool(), r.Bool()
			_, _, _ = r.Int(), r.String(), r.String()
			if untrusted, origins := r.Bool(), r.Strings(); !untrusted || !slices.Equal(origins, only) {
				t.Errorf("the host is asked for a page with Untrusted %v and OnlyOrigins %q", untrusted, origins)
			}
		case wire.CallSetUserScripts:
			_ = r.Int()
			scripts, flags = r.Strings(), r.Strings()
		default:
			continue
		}
		seen++
		if len(scripts) == 0 || scripts[0] != noPeersScript || flags[0] != "a" {
			t.Errorf("the page's scripts are %q %q, without the one that takes WebRTC", scripts, flags)
		}
	}
	if seen != 2 {
		t.Errorf("%d calls gave the page scripts, want 2", seen)
	}
}

// Nothing runs the Android host's Kotlin here, so its source is read: an
// untrusted page's file input ends before the system's picker starts, and the
// interface a page can call takes a name of callAsync's in place of a
// request's number and holds the bodies of its own web view.
func TestTheAndroidHostGivesAPageNoWayOut(t *testing.T) {
	src, err := androidHost.Files.ReadFile("mygo/src/main/java/dev/mygo/WebWindow.kt")
	if err != nil {
		t.Fatal(err)
	}
	_, chooser, _ := strings.Cut(string(src), "override fun onShowFileChooser(")
	refuse, start := strings.Index(chooser, "if (untrusted) {\n                callback.onReceiveValue(null)\n                return true"), strings.Index(chooser, "startActivityForResult(")
	if refuse < 0 || refuse > start {
		t.Error("the file picker starts for an untrusted page")
	}
	_, bridge, _ := strings.Cut(string(src), "private class Bridge(")
	bridge, _, _ = strings.Cut(bridge, "\n    }\n")
	for _, bad := range []string{"req: Long", "Schemes."} {
		if strings.Contains(bridge, bad) {
			t.Errorf("the interface of pages has %q:\n%s", bad, bridge)
		}
	}
	if !strings.Contains(bridge, "w.calls.remove(name) ?: return") {
		t.Errorf("the interface of pages answers without a name:\n%s", bridge)
	}
}
