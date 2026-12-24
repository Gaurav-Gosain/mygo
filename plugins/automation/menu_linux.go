//go:build linux && !android && (amd64 || arm64 || loong64) && !mygo_noinspector && !android

package automation

import (
	"github.com/Gaurav-Gosain/mygo/v2"
	"github.com/Gaurav-Gosain/mygo/v2/internal/linux"
)

// chooseMenuItem chooses an item of the window's menu bar, which shows
// the application menu, by the labels along its path. Main thread only.
func chooseMenuItem(w *mygo.Window, path []string) error {
	return linux.TestActivateMenuItem(w.NativeHandle(), path...)
}
