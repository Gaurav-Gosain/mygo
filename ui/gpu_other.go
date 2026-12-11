//go:build !windows && !darwin && !(linux && !android && (amd64 || arm64)) && !js && !android

package ui

import (
	"errors"

	"github.com/Gaurav-Gosain/mygo/internal/platform"
)

func newGPURenderer(platform.SurfaceNative) (gpuRenderer, error) {
	return nil, errors.New("no GPU renderer for this platform yet")
}
