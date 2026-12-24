//go:build ios || android

package mygo

import (
	"github.com/Gaurav-Gosain/mygo/v2/internal/mobile"
	"github.com/Gaurav-Gosain/mygo/v2/internal/platform"
)

func newBackend() platform.Backend { return mobile.New() }

func systemFileManager() platform.FileManager { return nil }
