//go:build mygo_nodownload

package ffi

import "github.com/Gaurav-Gosain/mygo/internal/nativelib"

var fetch func(f nativelib.File, path string) error
