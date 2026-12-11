//go:build linux && !android && (amd64 || arm64)

package linux

import (
	"github.com/Gaurav-Gosain/mygo/internal/inotify"
	"github.com/Gaurav-Gosain/mygo/internal/platform"
)

func (*Backend) NewFileWatch(notify func(platform.FileWatchNotice)) (platform.FileWatch, error) {
	return inotify.New(notify)
}
