//go:build ios || android

package mygo

import (
	"github.com/Gaurav-Gosain/mygo/internal/mobile"
	"github.com/Gaurav-Gosain/mygo/internal/platform"
)

func newBackend() platform.Backend { return mobile.New() }
