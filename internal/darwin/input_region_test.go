//go:build darwin && !ios

package darwin

import "github.com/Gaurav-Gosain/mygo/v2/internal/platform"

// The core reaches a window's input region through the interface alone.
var _ platform.InputRegionWindow = (*window)(nil)
