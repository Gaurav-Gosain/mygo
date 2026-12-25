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

func sampleMaskBilinear(img *scene.Image, maskRect [4]float32, px, py int) byte {
	u := (float64(px) + 0.5 - float64(maskRect[0])) / float64(maskRect[2])
	v := (float64(py) + 0.5 - float64(maskRect[1])) / float64(maskRect[3])
	if u < 0 {
		u = 0
	} else if u > 1 {
		u = 1
	}
	if v < 0 {
		v = 0
	} else if v > 1 {
		v = 1
	}
	tx := u*float64(img.W) - 0.5
	ty := v*float64(img.H) - 0.5
	x0 := int(math.Floor(tx))
	y0 := int(math.Floor(ty))
	fx := tx - float64(x0)
	fy := ty - float64(y0)
	at := func(x, y int) float64 {
		x = max(0, min(x, img.W-1))
		y = max(0, min(y, img.H-1))
		return float64(img.Pix[(y*img.W+x)*4+3])
	}
	c00 := at(x0, y0)
	c10 := at(x0+1, y0)
	c01 := at(x0, y0+1)
	c11 := at(x0+1, y0+1)
	top := c00*(1-fx) + c10*fx
	bot := c01*(1-fx) + c11*fx
	val := top*(1-fy) + bot*fy
	return byte(math.Round(val))
}

func TestScaledMaskMidMotionError(t *testing.T) {
	const W, H = 600, 600
	baseOps := func(k float32) []scene.Op {
		tx := 0.25 + (1-k)*300
		ty := 0.25 + (1-k)*300
		m := scene.Matrix(k, 0, 0, k, tx, ty)
		return []scene.Op{
			{Kind: scene.OpPushClip, Rect: scene.Rect{X: 150, Y: 150, W: 300, H: 300}, Radii: scene.Uniform(28), Transform: m},
			{Kind: scene.OpPushClip, Rect: scene.Rect{X: 150, Y: 160, W: 300, H: 280}, Transform: m},
			{Kind: scene.OpFill, Rect: scene.Rect{X: 150, Y: 160, W: 300, H: 280}, Color: scene.Color{R: 255, G: 255, B: 255, A: 255}, Transform: m},
			{Kind: scene.OpPopClip},
			{Kind: scene.OpPopClip},
		}
	}

	for _, k := range []float32{0.25, 0.9, 0.955, 1.0, 1.5} {
		var b Builder
		b.NoCull, b.NoFold = true, true
		var seedImg *scene.Image
		b.Build(&scene.Scene{Width: W, Height: H, Moving: true, Ops: baseOps(1.0)}, func(im *scene.Image) uintptr {
			seedImg = im
			return uintptr(im.ID())
		})
		if seedImg == nil {
			b.Release()
			t.Fatal("expected seed mask at scale 1.0")
		}
		ops := baseOps(k)
		var img *scene.Image
		b.Build(&scene.Scene{Width: W, Height: H, Moving: true, Ops: ops}, func(im *scene.Image) uintptr {
			img = im
			return uintptr(im.ID())
		})
		if img == nil {
			b.Release()
			t.Logf("scale=%.3f built=%d analytic(no mask) maxDiff=0/255", k, b.MasksBuilt)
			continue
		}
		in := b.Instances[0]
		mr := in.Clip
		if in.Transform1[3] == 2 {
			mr = in.ClipRadii
		}
		refShapes := []scene.ClipShape{scene.ClipShapeOf(&ops[0], nil)}
		ref := raster.ClipMask(nil, refShapes, image.Rect(0, 0, W, H))
		maxDiff := 0
		diffCount := 0
		for py := 0; py < H; py++ {
			for px := 0; px < W; px++ {
				got := sampleMaskBilinear(img, mr, px, py)
				want := ref.Pix[(py*W+px)*4+3]
				d := int(got) - int(want)
				if d < 0 {
					d = -d
				}
				if d > 0 {
					diffCount++
				}
				if d > maxDiff {
					maxDiff = d
				}
			}
		}
		t.Logf("scale=%.3f built=%d maxDiff=%d/255 (%.1f%%) diffPixels=%d maskW=%d maskH=%d",
			k, b.MasksBuilt, maxDiff, float64(maxDiff)*100/255, diffCount, img.W, img.H)
		if (k == 0.25 || k == 1.0 || k == 1.5) && maxDiff != 0 {
			b.Release()
			t.Fatalf("scale=%.3f maxDiff=%d, want 0", k, maxDiff)
		}
		b.Release()
	}
}
