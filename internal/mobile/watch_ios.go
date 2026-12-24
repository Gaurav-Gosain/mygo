//go:build ios

package mobile

import (
	"github.com/Gaurav-Gosain/mygo/v2/internal/kqueue"
	"github.com/Gaurav-Gosain/mygo/v2/internal/platform"
)

func (*Backend) NewFileWatch(notify func(platform.FileWatchNotice)) (platform.FileWatch, error) {
	return kqueue.New(notify)
}
