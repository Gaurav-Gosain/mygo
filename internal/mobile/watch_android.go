//go:build android

package mobile

import (
	"github.com/Gaurav-Gosain/mygo/internal/inotify"
	"github.com/Gaurav-Gosain/mygo/internal/platform"
)

func (*Backend) NewFileWatch(notify func(platform.FileWatchNotice)) (platform.FileWatch, error) {
	return inotify.New(notify)
}
