package gpu

import (
	"bytes"
	"image"
	"math"
	"strings"
	"testing"

	"github.com/Gaurav-Gosain/mygo/v2/internal/raster"
	"github.com/Gaurav-Gosain/mygo/v2/internal/scene"
)

func TestScaledMovedRoundedClipUsesShader(t *testing.T) {
	for _, split := range []bool{false, true} {
		name := "gl"
		if split {
			name = "metal_vulkan"
		}
		t.Run(name, func(t *testing.T) {
			var b Builder
			b.NoCull, b.NoFold = true, true
			if split {
				b.SplitCorners()
			}
			defer b.Release()
			for i := range 10 {
				k := float32(1) - float32(i)*0.005
				tx := (1 - k) * 200
				ty := (1 - k) * 400
				m := scene.Matrix(k, 0, 0, k, tx, ty)
				ops := []scene.Op{
					{Kind: scene.OpPushClip, Rect: scene.Rect{W: 400, H: 800}, Radii: scene.Uniform(28), Transform: m},
					{Kind: scene.OpFill, Rect: scene.Rect{W: 400, H: 800}, Color: scene.Color{R: 30, G: 30, B: 30, A: 255}, Transform: m},
					{Kind: scene.OpPushClip, Rect: scene.Rect{X: 16, Y: 60, W: 368, H: 700}, Transform: m},
					{Kind: scene.OpFill, Rect: scene.Rect{X: 16, Y: 100, W: 368, H: 80}, Radii: scene.Uniform(12), Color: scene.Color{R: 80, G: 90, B: 100, A: 255}, Transform: m},
					{Kind: scene.OpPopClip},
					{Kind: scene.OpPopClip},
				}
				uploads := 0
				b.Build(&scene.Scene{Width: 400, Height: 800, Moving: true, Ops: ops}, func(img *scene.Image) uintptr {
					uploads++
					return uintptr(img.ID())
				})
				if uploads != 0 || b.MasksBuilt != 0 {
					t.Fatalf("step %d: built %d masks (uploads %d), want 0", i, b.MasksBuilt, uploads)
				}
				if len(b.Instances) < 2 {
					t.Fatalf("step %d: got %d instances, want >= 2", i, len(b.Instances))
				}
				for j, in := range b.Instances {
					if in.Transform1[3] != 0 {
						t.Fatalf("step %d inst %d: clip mode %v, want 0", i, j, in.Transform1[3])
					}
				}
			}
		})
	}
}

func TestRoundedClipInsideOpaqueTransformedAncestorUsesShader(t *testing.T) {
	var b Builder
	b.NoCull, b.NoFold = true, true
	defer b.Release()
	rot := scene.Translation(200, 200).Mul(scene.Rotation(5)).Mul(scene.Translation(-200, -200))
	scale := scene.Matrix(0.95, 0, 0, 0.95, 10, 10)
	ops := []scene.Op{
		{Kind: scene.OpPushClip, Rect: scene.Rect{X: -100, Y: -100, W: 600, H: 600}, Transform: rot},
		{Kind: scene.OpPushClip, Rect: scene.Rect{X: 80, Y: 80, W: 200, H: 160}, Radii: scene.Uniform(16), Transform: scale},
		{Kind: scene.OpFill, Rect: scene.Rect{X: 80, Y: 80, W: 200, H: 160}, Color: scene.Color{R: 255, A: 255}, Transform: scale},
		{Kind: scene.OpPopClip},
		{Kind: scene.OpPopClip},
	}
	b.Build(&scene.Scene{Width: 400, Height: 400, Ops: ops}, func(img *scene.Image) uintptr { return uintptr(img.ID()) })
	if b.MasksBuilt != 0 || len(b.Instances) != 1 || b.Instances[0].Transform1[3] != 0 {
		t.Fatalf("masks=%d instances=%d mode=%v, want 0 masks and mode 0", b.MasksBuilt, len(b.Instances), b.Instances[0].Transform1[3])
	}
}

func TestMaskedClipScalesOnGPUAndExactAtRest(t *testing.T) {
	var b Builder
	b.NoCull, b.NoFold = true, true
	defer b.Release()

	build := func(k, tx, ty float32, moving bool) (*scene.Image, [4]float32, int) {
		m := scene.Matrix(k, 0, 0, k, tx, ty)
		ops := []scene.Op{
			{Kind: scene.OpPushClip, Rect: scene.Rect{W: 400, H: 800}, Radii: scene.Uniform(28), Transform: m},
			{Kind: scene.OpPushClip, Rect: scene.Rect{X: 0, Y: 60, W: 400, H: 700}, Transform: m},
			{Kind: scene.OpFill, Rect: scene.Rect{X: 0, Y: 60, W: 400, H: 700}, Color: scene.Color{R: 50, A: 255}, Transform: m},
			{Kind: scene.OpPopClip},
			{Kind: scene.OpPopClip},
		}
		var img *scene.Image
		b.Build(&scene.Scene{Width: 400, Height: 800, Moving: moving, Ops: ops}, func(im *scene.Image) uintptr {
			img = im
			return uintptr(im.ID())
		})
		if len(b.Instances) != 1 {
			t.Fatalf("got %d instances, want 1", len(b.Instances))
		}
		var rect [4]float32
		if b.Instances[0].Transform1[3] == 2 {
			rect = b.Instances[0].ClipRadii
		} else {
			rect = b.Instances[0].Clip
		}
		return img, rect, b.MasksBuilt
	}

	img0, r0, built0 := build(0.995, 1.25, 2.25, true)
	if built0 != 1 || img0 == nil {
		t.Fatalf("first moving frame: built=%d img=%v, want 1 mask", built0, img0)
	}
	v0 := img0.Version()
	if !strings.Contains(b.Summary(), "1 clip masks") {
		t.Fatalf("summary missing clip mask count: %s", b.Summary())
	}

	for i := 1; i < 12; i++ {
		k := 0.995 - float32(i)*0.004
		tx := (1 - k) * 200
		ty := (1 - k) * 400
		img, r, built := build(k, tx, ty, true)
		if built != 0 {
			t.Fatalf("moving step %d rebuilt %d masks, want 0", i, built)
		}
		if img.Version() != v0 {
			t.Fatalf("moving step %d changed mask version %d -> %d", i, v0, img.Version())
		}
		wantW := r0[2] * (k / 0.995)
		if math.Abs(float64(r[2]-wantW)) > 0.1 {
			t.Fatalf("moving step %d mask width %v, want %v", i, r[2], wantW)
		}
	}

	restK, restTX, restTY := float32(0.955), float32(9.25), float32(18.25)
	imgRest, rRest, builtRest := build(restK, restTX, restTY, false)
	if builtRest != 1 {
		t.Fatalf("resting frame built %d masks, want 1 exact mask", builtRest)
	}
	area := image.Rect(int(rRest[0]), int(rRest[1]), int(rRest[0]+rRest[2]), int(rRest[1]+rRest[3]))
	m := scene.Matrix(restK, 0, 0, restK, restTX, restTY)
	op0 := scene.Op{Kind: scene.OpPushClip, Rect: scene.Rect{W: 400, H: 800}, Radii: scene.Uniform(28), Transform: m}
	want := raster.ClipMask(nil, []scene.ClipShape{scene.ClipShapeOf(&op0, nil)}, area)
	if !bytes.Equal(imgRest.Pix, want.Pix) {
		t.Fatalf("resting mask pixels differ from exact rasterization")
	}

	_, _, builtRest2 := build(restK, restTX, restTY, false)
	if builtRest2 != 0 {
		t.Fatalf("second resting frame rebuilt %d masks, want 0", builtRest2)
	}
}

func TestSubpixelMovingMaskedClipReusesMask(t *testing.T) {
	var b Builder
	b.NoCull, b.NoFold = true, true
	defer b.Release()

	var v0 uint64
	for i := range 10 {
		dx := float32(i) * 3.37
		ops := []scene.Op{
			{Kind: scene.OpPushClip, Rect: scene.Rect{X: 20 + dx, Y: 20, W: 200, H: 160}, Radii: scene.Uniform(24)},
			{Kind: scene.OpPushClip, Rect: scene.Rect{X: 30 + dx, Y: 30, W: 100, H: 100}, Radii: scene.Uniform(24)},
			{Kind: scene.OpFill, Rect: scene.Rect{X: 30 + dx, Y: 30, W: 100, H: 100}, Color: scene.Color{R: 255, A: 255}},
			{Kind: scene.OpPopClip},
			{Kind: scene.OpPopClip},
		}
		var img *scene.Image
		b.Build(&scene.Scene{Width: 400, Height: 400, Moving: true, Ops: ops}, func(im *scene.Image) uintptr {
			img = im
			return uintptr(im.ID())
		})
		if i == 0 {
			if b.MasksBuilt != 1 || img == nil {
				t.Fatalf("step 0: built=%d img=%v", b.MasksBuilt, img)
			}
			v0 = img.Version()
		} else if b.MasksBuilt != 0 || img.Version() != v0 {
			t.Fatalf("step %d: rebuilt mask (built=%d ver=%d want=%d)", i, b.MasksBuilt, img.Version(), v0)
		}
	}
}
