//go:build !(linux && !android && (amd64 || arm64)) && !darwin && !(windows && (amd64 || arm64)) && !js

package video

import "github.com/Gaurav-Gosain/mygo/v2/internal/media"

func newEngine(source) (media.Engine, error) { return nil, ErrUnsupported }
