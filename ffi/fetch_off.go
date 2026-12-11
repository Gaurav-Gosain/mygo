//go:build mygo_nodownload

package ffi

import "github.com/Gaurav-Gosain/mygo/v2/internal/nativelib"

var fetch func(f nativelib.File, path string) error
