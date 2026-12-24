//go:build ios || android

package backgroundaudio

import (
	"github.com/Gaurav-Gosain/mygo/v2"
	"github.com/Gaurav-Gosain/mygo/v2/internal/mobile"
	"github.com/Gaurav-Gosain/mygo/v2/internal/platform"
)

func init() {
	var listening bool
	// Called on the main thread, each time the core sets what plays.
	mobile.MediaControls = func(h platform.AppHandler, host platform.PluginBackend) platform.NowPlaying {
		if !listening {
			listening = true
			mygo.Native("backgroundaudio").On("command", func(data []byte) { command(h, data) })
		}
		return controls{host}
	}
}
