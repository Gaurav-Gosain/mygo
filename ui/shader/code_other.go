//go:build !darwin && !windows && !(linux && !android && (amd64 || arm64 || loong64))

package shader

import (
	"github.com/Gaurav-Gosain/mygo/v2/internal/scene"
	"github.com/Gaurav-Gosain/mygo/v2/internal/shaderir"
)

// code gives fx p's code for the OpenGL and WebGL 2 renderer (glslCode).
func code(p *shaderir.Program, fx *scene.Effect) ([]int, int) { return glslCode(p, fx) }
