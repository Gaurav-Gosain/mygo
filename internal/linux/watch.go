//go:build linux && !android && (amd64 || arm64 || loong64)

package linux

import (
	"github.com/Gaurav-Gosain/mygo/v2/internal/inotify"
	"github.com/Gaurav-Gosain/mygo/v2/internal/platform"
)

func (*Backend) NewFileWatch(notify func(platform.FileWatchNotice)) (platform.FileWatch, error) {
	return inotify.New(notify)
}
