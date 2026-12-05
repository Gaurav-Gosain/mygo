//go:build ios

package mobile

import (
	"github.com/Gaurav-Gosain/mygo/internal/kqueue"
	"github.com/Gaurav-Gosain/mygo/internal/platform"
)

func (*Backend) NewFileWatch(notify func(platform.FileWatchNotice)) (platform.FileWatch, error) {
	return kqueue.New(notify)
}
