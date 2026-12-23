package mobile

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"
)

const peersPage = `<!doctype html><body><iframe src="/child" name="parsed"></iframe><script>
const got = [];
const has = (name, w) => { try { if (w && w.RTCPeerConnection) { new w.RTCPeerConnection(); got.push(name); } } catch (e) {} };
const add = (at, attrs) => { const f = document.createElement('iframe'); Object.assign(f, attrs); at.append(f); return f; };
has('page', window);
has('parsed', self[0]);
let n = self.length;
has('blank', add(document.body, {}).contentWindow);
has('document', add(document.body, {}).contentDocument.defaultView);
n = self.length; add(document.body, {});
has('index', self[n]);
n = self.length; add(document.body, {src: '/child'});
has('index of a page', self[n]);
has('srcdoc', add(document.body, {srcdoc: '<p>x'}).contentWindow);
has('shadow', add(document.body.appendChild(document.createElement('div')).attachShadow({mode: 'closed'}), {}).contentWindow);
has('window', window.open('about:blank'));
addEventListener('message', (e) => { if (e.data) got.push(e.data); });
add(document.body, {srcdoc: '<script>if (window.RTCPeerConnection) parent.postMessage("inside", "*")</' + 'script>'});
setTimeout(() => {
  for (let i = 0; i < self.length; i++) has('later ' + i, self[i]);
  fetch('/done', {method: 'POST', body: got.join()});
}, 1500);
</script>`

// In a real browser, a page with noPeersScript finds no WebRTC in itself, its
// frames or its windows. It finds it in all of them without the script.
func TestAPageWithOnlyOriginsHasNoWebRTC(t *testing.T) {
	for _, tt := range []struct {
		name, script string
		check        func(got string) bool
	}{
		{"without the script", "", func(got string) bool {
			return strings.HasPrefix(got, "page,parsed,blank,document,index,index of a page,srcdoc,shadow,window,inside")
		}},
		{"with the script", noPeersScript, func(got string) bool { return got == "" }},
		{"with the script in pages only", "if (window === top || location.href !== 'about:blank') " + noPeersScript, func(got string) bool {
			t.Logf("a web view that runs no script in the first document of a frame leaves %q", got)
			return !strings.Contains(got, "blank") && !strings.Contains(got, "later")
		}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			done := make(chan string, 1)
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "text/html")
				switch r.URL.Path {
				case "/":
					_, _ = io.WriteString(w, peersPage)
				case "/done":
					b, _ := io.ReadAll(r.Body)
					done <- string(b)
				default:
					_, _ = io.WriteString(w, "<p>child")
				}
			}))
			defer srv.Close()
			browseWith(t, srv.URL, tt.script)
			select {
			case got := <-done:
				if !tt.check(got) {
					t.Errorf("the page found WebRTC in %q", got)
				}
			case <-time.After(time.Minute):
				t.Fatal("the page never finished")
			}
		})
	}
}

// browseWith opens address in Chromium, with script run at the start of every
// document, as addDocumentStartJavaScript does.
func browseWith(t *testing.T, address, script string) {
	t.Helper()
	bin, err := exec.LookPath("chromium")
	if err != nil {
		t.Skip("needs Chromium")
	}
	dir, err := os.MkdirTemp("", "nopeers")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) }) // Chromium's children may write yet
	cmd := exec.Command(bin, "--headless=new", "--disable-gpu", "--no-first-run", "--disable-popup-blocking", "--remote-debugging-pipe", "--user-data-dir="+dir)
	in, toBrowser, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	fromBrowser, out, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	cmd.ExtraFiles = []*os.File{in, out}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	_, _ = in.Close(), out.Close()
	t.Cleanup(func() {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		_, _ = toBrowser.Close(), fromBrowser.Close()
	})
	replies, n := bufio.NewReader(fromBrowser), 0
	call := func(session, method string, params map[string]any) (result struct{ TargetID, SessionID string }) {
		n++
		m := map[string]any{"id": n, "method": method, "params": params}
		if session != "" {
			m["sessionId"] = session
		}
		b, _ := json.Marshal(m)
		if _, err := toBrowser.Write(append(b, 0)); err != nil {
			t.Fatal(err)
		}
		for {
			b, err := replies.ReadBytes(0)
			if err != nil {
				t.Fatal(err)
			}
			var r struct {
				ID     int
				Error  json.RawMessage
				Result json.RawMessage
			}
			if json.Unmarshal(b[:len(b)-1], &r) != nil || r.ID != n {
				continue
			}
			if r.Error != nil {
				t.Fatal(fmt.Errorf("%s: %s", method, r.Error))
			}
			_ = json.Unmarshal(r.Result, &result)
			return result
		}
	}
	target := call("", "Target.createTarget", map[string]any{"url": "about:blank"}).TargetID
	session := call("", "Target.attachToTarget", map[string]any{"targetId": target, "flatten": true}).SessionID
	call(session, "Page.enable", nil)
	if script != "" {
		call(session, "Page.addScriptToEvaluateOnNewDocument", map[string]any{"source": script})
	}
	call(session, "Page.navigate", map[string]any{"url": address})
}
