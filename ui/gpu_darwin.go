//go:build darwin

package ui

import (
	"errors"

	"github.com/Gaurav-Gosain/mygo/internal/gpu/metal"
	"github.com/Gaurav-Gosain/mygo/internal/platform"
)

// Native UI draws with Metal: what its first frame needs starts compiling
// with the program.
func init() { metal.Prewarm() }

func newGPURenderer(n platform.SurfaceNative) (gpuRenderer, error) {
	if n.Layer == 0 {
		return nil, errors.New("the surface has no layer")
	}
	return metal.New(n.Layer)
}
