//go:build !(linux && !android && (amd64 || arm64 || loong64)) && !darwin && !(windows && (amd64 || arm64)) && !js

package video

import "github.com/Gaurav-Gosain/mygo/v2/ui"

func newEngine(source) (ui.VideoEngine, error) { return nil, ErrUnsupported }
