//go:build !js

package mygo

import "github.com/Gaurav-Gosain/mygo/v2/internal/updatehttp"

// Tests fetch updates as the builds with updates do (updater_start.go).
func init() { httpGet = updatehttp.Get }
