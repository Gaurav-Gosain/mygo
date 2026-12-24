//go:build js

package mygo

import (
	"github.com/Gaurav-Gosain/mygo/v2/internal/platform"
	"github.com/Gaurav-Gosain/mygo/v2/internal/web"
)

func newBackend() platform.Backend { return web.New() }

func systemFileManager() platform.FileManager { return nil }
