package gpu

import (
	"cmp"
	"image"
	"math"
	"slices"

	"github.com/Gaurav-Gosain/mygo/v2/internal/raster"
	"github.com/Gaurav-Gosain/mygo/v2/internal/scene"
)

// clipMaskSlot is a retained clip mask. Masks outlive the frames that
// don't use them, up to idleMaskBytes of them, so a transform that comes
// and goes finds its masks again instead of rasterizing them.
type clipMaskSlot struct {
	shapes []scene.ClipShape
	stops  []scene.Stop
	area   image.Rectangle
	padded bool
	image  *scene.Image
	frame  uint64
	slot   int
}

// idleMaskBytes is how much memory the masks no clip of the frame uses
// keep, the least recently used dropped first.
const idleMaskBytes = 32 << 20

func scissorRect(sc Scissor) scene.Rect {
	return scene.Rect{X: float32(sc.Left), Y: float32(sc.Top), W: float32(sc.Right - sc.Left), H: float32(sc.Bottom - sc.Top)}
}

func (b *Builder) prepare(in *Instance, m scene.Affine, c *clip) bool {
	b.preparedMask = 0
	if c.scissor.Empty() || in.Rect[2] <= 0 || in.Rect[3] <= 0 {
		return false
	}
	if m.Set {
		if _, ok := m.Inverse(); !ok {
			return false
		}
	}
	in.Transform0, in.Transform1, in.Transform2 = [4]float32{1, 0, 0, 0}, [4]float32{0, 1, 0, 0}, [4]float32{}
	if m.Set {
		in.Transform0 = [4]float32{m.A, m.C, m.X, 1}
		in.Transform1 = [4]float32{m.B, m.D, m.Y, 0}
		in.Transform2 = [4]float32{m.G, m.H, 0, 0}
		if m.Behind {
			in.Transform2[2] = 1
		}
	}
	in.Clip, in.ClipRadii = rect(c.rect), c.radii
	if !c.masked {
		return true
	}
	if !c.masks {
		if rounded, ok := b.analyticClip(); ok {
			in.Clip, in.ClipRadii = rect(rounded.rect), rounded.radii
			return true
		}
	}
	shared, dx, dy, local := c.shape.Transform == m && m.Set, float32(0), float32(0), c.rect
	if tx, ty, moved := m.Translation(); !c.shape.Transform.Set && (!m.Set || moved) {
		dx, dy, shared = -tx, -ty, true
	} else if c.scaled.Set && c.scaled == m {
		shared, local = true, c.scaledRect
	}
	if c.shape.Radii == [4]float32{} && !c.shape.Masks() && shared && len(b.stack) > 1 {
		parent := &b.stack[len(b.stack)-2]
		if parent.masked {
			b.preparedMask = b.clipTexture(parent, b.clipShapes[:len(b.clipShapes)-1])
			if b.preparedMask == 0 {
				return false
			}
			in.Clip = rect(local)
			in.Clip[0], in.Clip[1] = in.Clip[0]+dx, in.Clip[1]+dy
			in.ClipRadii = parent.maskRect
			in.Transform1[3] = 2
			return true
		}
	}
	if c.masks && b.prepareLinearClip(in, m, c) {
		return true
	}
	b.preparedMask = b.clipTexture(c, b.clipShapes)
	if b.preparedMask == 0 {
		return false
	}
	in.Clip = c.maskRect
	in.ClipRadii = [4]float32{}
	in.Transform1[3] = 1
	return true
}

func (b *Builder) analyticClip() (clip, bool) {
	var rounded *clip
	var hard clip
	hasHard := false
	sc := b.stack[len(b.stack)-1].scissor
	area := scissorRect(sc)
	for i := range b.stack {
		c := &b.stack[i]
		if c.shape.Transform.Set {
			if clipOpaqueWithinTransformed(c, area) {
				continue
			}
			return clip{}, false
		}
		if continuous(c.radii) && !b.contClips {
			return clip{}, false
		}
		if c.radii == [4]float32{} && integerClip(c.rect) {
			continue
		}
		if clipOpaqueWithin(c, area) {
			continue
		}
		if c.radii != [4]float32{} {
			if rounded != nil {
				return clip{}, false
			}
			rounded = c
		} else if hasHard {
			var ok bool
			hard, ok = intersectAnalyticClip(hard, c.rect)
			if !ok {
				return clip{}, false
			}
		} else {
			hard, hasHard = *c, true
		}
	}
	if rounded == nil {
		if hasHard {
			return hard, true
		}
		return clip{rect: area}, true
	}
	if hasHard {
		return intersectAnalyticClip(*rounded, hard.rect)
	}
	return *rounded, true
}

func clipOpaqueWithinTransformed(c *clip, area scene.Rect) bool {
	if c.shape.Transform.Perspective() {
		return false
	}
	inv, ok := c.shape.Transform.Inverse()
	if !ok {
		return false
	}
	local := inv.Bounds(area)
	mx := (float32(math.Abs(float64(inv.A)))+float32(math.Abs(float64(inv.C))))*0.5 + 1
	my := (float32(math.Abs(float64(inv.B)))+float32(math.Abs(float64(inv.D))))*0.5 + 1
	local = scene.Rect{X: local.X - mx, Y: local.Y - my, W: local.W + 2*mx, H: local.H + 2*my}
	return clipOpaqueWithin(c, local)
}

func integerClip(r scene.Rect) bool {
	for _, v := range [4]float32{r.X, r.Y, r.X + r.W, r.Y + r.H} {
		if v != float32(math.Floor(float64(v))) {
			return false
		}
	}
	return true
}

// clipCornerBounds conservatively encloses each curve and its
// antialiasing: a continuous one (negative radius) reaches contExtent
// times its radius from its corner, where the shader stops evaluating it
// (contValue).
func clipCornerBounds(c *clip) [4]scene.Rect {
	r := c.rect
	var boxes [4]scene.Rect
	for i, radius := range c.radii {
		if radius == 0 {
			continue
		}
		reach := radius + 1
		if radius < 0 {
			reach = -radius*contExtent + 1
		}
		box := scene.Rect{X: r.X, Y: r.Y, W: reach, H: reach}
		if i == 1 || i == 2 {
			box.X = r.X + r.W - reach
		}
		if i == 2 || i == 3 {
			box.Y = r.Y + r.H - reach
		}
		boxes[i] = box
	}
	return boxes
}

// clipOpaqueWithin proves that a clip contributes coverage 1 to every
// integer pixel box in area; merely containing the pixel centers is unsafe.
func clipOpaqueWithin(c *clip, area scene.Rect) bool {
	r := c.rect
	if area.X < r.X || area.Y < r.Y || area.X+area.W > r.X+r.W || area.Y+area.H > r.Y+r.H {
		return false
	}
	for _, box := range clipCornerBounds(c) {
		if !box.Intersect(area).Empty() {
			return false
		}
	}
	return true
}

// intersectAnalyticClip trims away whole corners, as a fractional lyrics
// viewport trims its player card. Cutting a curve or multiplying partial
// coverages cannot be represented by a single rounded rectangle.
func intersectAnalyticClip(c clip, hard scene.Rect) (clip, bool) {
	r := c.rect.Intersect(hard)
	if r.W < 1 || r.H < 1 {
		return clip{}, false
	}
	before := [4]float32{c.rect.X, c.rect.Y, c.rect.X + c.rect.W, c.rect.Y + c.rect.H}
	after := [4]float32{r.X, r.Y, r.X + r.W, r.Y + r.H}
	edges := [4]float32{hard.X, hard.Y, hard.X + hard.W, hard.Y + hard.H}
	for i, edge := range edges {
		old := float64(before[i])
		if i < 2 {
			if edge <= before[i] && float64(edge) > math.Floor(old) || edge > before[i] && math.Floor(float64(edge)) < math.Ceil(old) {
				return clip{}, false
			}
		} else if edge >= before[i] && float64(edge) < math.Ceil(old) || edge < before[i] && math.Ceil(float64(edge)) > math.Floor(old) {
			return clip{}, false
		}
	}
	pixels := scene.Rect{X: float32(math.Floor(float64(r.X))), Y: float32(math.Floor(float64(r.Y)))}
	pixels.W, pixels.H = float32(math.Ceil(float64(r.X+r.W)))-pixels.X, float32(math.Ceil(float64(r.Y+r.H)))-pixels.Y
	for i, box := range clipCornerBounds(&c) {
		sides := [4][2]int{{0, 1}, {2, 1}, {2, 3}, {0, 3}}[i]
		if after[sides[0]] != before[sides[0]] || after[sides[1]] != before[sides[1]] {
			if !box.Intersect(pixels).Empty() {
				return clip{}, false
			}
			c.radii[i] = 0
		} else if box.W > r.W/2 || box.H > r.H/2 {
			// Moving a surviving curve across the new midpoint would change
			// which corner the shader evaluates there. A continuous curve
			// keeps its shape too, which depends on the sides and its
			// neighbors' radii only where they are shorter than
			// contExtent times the radii they join (the shader's
			// contCorner): a side the cut leaves is as long as before, with
			// the same neighbor, and one it shortens is still twice this
			// box long, its neighbor cut away beyond it.
			return clip{}, false
		}
	}
	c.rect = r
	return c, true
}

// isScissorClip reports whether sh is an axis-aligned integer rectangle clip
// with no rounding or masking, which the hardware scissor already implements
// exactly for every pixel inside the clip's scissor rectangle.
func isScissorClip(sh *scene.ClipShape) bool {
	return sh.Radii == [4]float32{} && !sh.Transform.Set && !sh.Masks() && integerClip(sh.Rect)
}

// shiftedShapes reports whether cur are cached, or cached moved by a whole
// number of frame pixels, (dx, dy): a mask of cached then holds cur's
// coverage, moved as much. Only shapes no transform maps and no gradient
// or image masks move so: a transformed shape's coverage, rasterized where
// it moved to, differs from its moved coverage in the last bits.
func shiftedShapes(cached, cur []scene.ClipShape) (dx, dy int, ok bool) {
	if len(cached) != len(cur) || len(cached) == 0 {
		return 0, 0, false
	}
	if slices.EqualFunc(cached, cur, func(a, b scene.ClipShape) bool { return a.Same(&b) }) {
		return 0, 0, true
	}
	fdx, fdy := cur[0].Rect.X-cached[0].Rect.X, cur[0].Rect.Y-cached[0].Rect.Y
	if float64(fdx) != math.Trunc(float64(fdx)) || float64(fdy) != math.Trunc(float64(fdy)) ||
		math.Abs(float64(fdx)) > 1<<20 || math.Abs(float64(fdy)) > 1<<20 {
		return 0, 0, false
	}
	for i := range cur {
		a, b := &cached[i], &cur[i]
		if a.Transform.Set || b.Transform.Set || a.Masks() || b.Masks() ||
			a.Radii != b.Radii || a.Continuous != b.Continuous ||
			b.Rect != (scene.Rect{X: a.Rect.X + fdx, Y: a.Rect.Y + fdy, W: a.Rect.W, H: a.Rect.H}) {
			return 0, 0, false
		}
	}
	return int(fdx), int(fdy), true
}

func nearFloat(a, b, eps float32) bool {
	return math.Abs(float64(a-b)) <= float64(eps)
}

func scaledMovedShapes(cached, cur []scene.ClipShape) (sx, sy, tx, ty float32, ok bool) {
	if len(cached) != len(cur) || len(cached) == 0 {
		return 0, 0, 0, 0, false
	}
	a0, b0 := &cached[0], &cur[0]
	if a0.Masks() || b0.Masks() || a0.Continuous != b0.Continuous || a0.Transform.Set != b0.Transform.Set {
		return 0, 0, 0, 0, false
	}
	if !a0.Transform.Set {
		if a0.Rect.W <= 0 || a0.Rect.H <= 0 || b0.Rect.W <= 0 || b0.Rect.H <= 0 {
			return 0, 0, 0, 0, false
		}
		sx = b0.Rect.W / a0.Rect.W
		sy = b0.Rect.H / a0.Rect.H
		tx = b0.Rect.X - sx*a0.Rect.X
		ty = b0.Rect.Y - sy*a0.Rect.Y
	} else {
		if a0.Transform.Perspective() || b0.Transform.Perspective() || a0.Rect != b0.Rect || a0.Radii != b0.Radii {
			return 0, 0, 0, 0, false
		}
		if math.Abs(float64(a0.Transform.A)) >= math.Abs(float64(a0.Transform.C)) {
			if a0.Transform.A == 0 {
				return 0, 0, 0, 0, false
			}
			sx = b0.Transform.A / a0.Transform.A
		} else {
			sx = b0.Transform.C / a0.Transform.C
		}
		if math.Abs(float64(a0.Transform.D)) >= math.Abs(float64(a0.Transform.B)) {
			if a0.Transform.D == 0 {
				return 0, 0, 0, 0, false
			}
			sy = b0.Transform.D / a0.Transform.D
		} else {
			sy = b0.Transform.B / a0.Transform.B
		}
		tx = b0.Transform.X - sx*a0.Transform.X
		ty = b0.Transform.Y - sy*a0.Transform.Y
	}
	if sx < 0.75 || sx > 1.25 || sy < 0.75 || sy > 1.25 {
		return 0, 0, 0, 0, false
	}
	const posEps = 1e-2
	const matEps = 1e-4
	for i := range cur {
		a, b := &cached[i], &cur[i]
		if a.Masks() || b.Masks() || a.Continuous != b.Continuous || a.Transform.Set != b.Transform.Set {
			return 0, 0, 0, 0, false
		}
		if !a.Transform.Set {
			if !nearFloat(b.Rect.X, sx*a.Rect.X+tx, posEps) ||
				!nearFloat(b.Rect.Y, sy*a.Rect.Y+ty, posEps) ||
				!nearFloat(b.Rect.W, sx*a.Rect.W, posEps) ||
				!nearFloat(b.Rect.H, sy*a.Rect.H, posEps) {
				return 0, 0, 0, 0, false
			}
			if a.Radii != [4]float32{} || b.Radii != [4]float32{} {
				if math.Abs(float64(sx-sy)) > 1e-3*max(float64(sx), float64(sy)) {
					return 0, 0, 0, 0, false
				}
				for k := range 4 {
					tol := posEps + 1e-3*float32(math.Abs(float64(b.Radii[k])))
					if !nearFloat(b.Radii[k], sx*a.Radii[k], tol) {
						return 0, 0, 0, 0, false
					}
				}
			}
		} else {
			if a.Transform.Perspective() || b.Transform.Perspective() || a.Rect != b.Rect || a.Radii != b.Radii {
				return 0, 0, 0, 0, false
			}
			if !nearFloat(b.Transform.A, sx*a.Transform.A, matEps) ||
				!nearFloat(b.Transform.B, sy*a.Transform.B, matEps) ||
				!nearFloat(b.Transform.C, sx*a.Transform.C, matEps) ||
				!nearFloat(b.Transform.D, sy*a.Transform.D, matEps) ||
				!nearFloat(b.Transform.X, sx*a.Transform.X+tx, posEps) ||
				!nearFloat(b.Transform.Y, sy*a.Transform.Y+ty, posEps) {
				return 0, 0, 0, 0, false
			}
		}
	}
	return sx, sy, tx, ty, true
}

func naturalMaskArea(shapes []scene.ClipShape, fallback image.Rectangle, frame Scissor, moving bool) (image.Rectangle, bool) {
	var b scene.Rect
	have := false
	hasMask := false
	for i := range shapes {
		sh := &shapes[i]
		if sh.Transform.Perspective() {
			return fallback, false
		}
		if sh.Masks() {
			hasMask = true
		}
		r := sh.Rect
		if sh.Transform.Set {
			r = sh.Transform.Bounds(r)
		}
		if !have {
			b, have = r, true
		} else {
			b = b.Intersect(r)
		}
	}
	if !have || b.Empty() {
		return fallback, false
	}
	pad := 0
	if moving && !hasMask && fallback.Dx() > 1 && fallback.Dy() > 1 {
		pad = 2
	}
	nat := image.Rect(
		int(math.Floor(float64(b.X)))-pad,
		int(math.Floor(float64(b.Y)))-pad,
		int(math.Ceil(float64(b.X+b.W)))+pad,
		int(math.Ceil(float64(b.Y+b.H)))+pad,
	)
	fw, fh := int(frame.Right-frame.Left), int(frame.Bottom-frame.Top)
	if nat.Dx() > 0 && nat.Dy() > 0 && nat.Dx() <= fw+2*pad && nat.Dy() <= fh+2*pad && fallback.In(nat) {
		return nat, pad > 0
	}
	return fallback, false
}

func (b *Builder) clipTexture(c *clip, shapes []scene.ClipShape) uintptr {
	if c.maskTexture != 0 {
		return c.maskTexture
	}
	area := image.Rect(int(c.scissor.Left), int(c.scissor.Top), int(c.scissor.Right), int(c.scissor.Bottom))
	eff := b.maskShapes[:0]
	for i := range shapes {
		if !isScissorClip(&shapes[i]) {
			eff = append(eff, shapes[i])
		}
	}
	b.maskShapes = eff
	if len(eff) == 0 {
		eff = shapes
	}

	found, reuse := -1, -1
	shift := image.Point{}
	for i := range b.maskSlots {
		m := &b.maskSlots[i]
		if dx, dy, ok := shiftedShapes(m.shapes, eff); ok {
			pt := image.Pt(dx, dy)
			if area.Sub(pt).In(m.area) {
				found, shift = i, pt
				break
			}
		}
		if reuse < 0 {
			if b.sharedMasks {
				if m.frame+1 < b.frame {
					reuse = i
				}
			} else if m.frame == b.frame-1 && m.slot == c.maskSlot {
				reuse = i
			}
		}
	}
	if found >= 0 {
		m := &b.maskSlots[found]
		m.frame, m.slot = b.frame, c.maskSlot
		c.maskRect = areaRect(m.area.Add(shift))
		c.maskTexture = b.imageTexture(m.image)
		return c.maskTexture
	}
	if b.moving {
		for i := range b.maskSlots {
			m := &b.maskSlots[i]
			sx, sy, tx, ty, ok := scaledMovedShapes(m.shapes, eff)
			if !ok {
				continue
			}
			rx := sx*float32(m.area.Min.X) + tx
			ry := sy*float32(m.area.Min.Y) + ty
			rw := sx * float32(m.area.Dx())
			rh := sy * float32(m.area.Dy())
			if !m.padded && (float32(area.Min.X) < rx || float32(area.Min.Y) < ry || float32(area.Max.X) > rx+rw || float32(area.Max.Y) > ry+rh) {
				continue
			}
			m.frame, m.slot = b.frame, c.maskSlot
			c.maskRect = [4]float32{rx, ry, rw, rh}
			c.maskTexture = b.imageTexture(m.image)
			return c.maskTexture
		}
	}
	found = reuse
	if found < 0 {
		found = len(b.maskSlots)
		b.maskSlots = append(b.maskSlots, clipMaskSlot{})
	}
	m := &b.maskSlots[found]
	target, padded := naturalMaskArea(eff, area, b.stack[0].scissor, b.moving)
	m.area = maskArea(target, m.image, b.stack[0].scissor)
	m.padded = padded && target.In(m.area)
	m.image = raster.ClipMask(m.image, eff, m.area)
	b.MasksBuilt++
	m.keep(eff)
	m.frame, m.slot = b.frame, c.maskSlot
	c.maskRect = areaRect(m.area)
	c.maskTexture = b.imageTexture(m.image)
	return c.maskTexture
}

// maskArea returns the frame pixels to rasterize a clip's mask into,
// for a clip whose scissor rectangle is area, given had, the mask the
// clip in its place had last frame. A new mask covers area. Otherwise
// the mask keeps had's size, placed where area fits in it, so that a
// clip that changes reuses its mask's memory and texture instead of
// allocating both again on every frame of its animation. A card growing
// out of a cover to fill the window allocated 190 MB in 40 frames
// (egoist/mygo-music#55). A side that outgrows it doubles, up to the
// frame's size, and a clip that shrinks to less than a quarter of it
// takes its own size, as one a pixel across does where had is wider: a
// gradient's strip (linearClipTexture) covers nothing past that pixel,
// and the shader samples the mask's whole width.
func maskArea(area image.Rectangle, had *scene.Image, frame Scissor) image.Rectangle {
	if had == nil || had.W <= 0 || had.H <= 0 {
		return area
	}
	w, h := area.Dx(), area.Dy()
	if 4*w*h < had.W*had.H || w == 1 && had.W > 1 || h == 1 && had.H > 1 {
		return area
	}
	grow := func(n, was, most int) int {
		if n <= was {
			return was
		}
		return max(n, min(2*was, most))
	}
	w, h = grow(w, had.W, int(frame.Right-frame.Left)), grow(h, had.H, int(frame.Bottom-frame.Top))
	// Within the frame where it fits, rather than rasterizing what is off
	// it.
	place := func(lo, hi, n int, end int32) int {
		return max(min(lo, int(end)-n), hi-n)
	}
	x, y := place(area.Min.X, area.Max.X, w, frame.Right), place(area.Min.Y, area.Max.Y, h, frame.Bottom)
	return image.Rect(x, y, x+w, y+h)
}

// areaRect returns area, a mask's frame pixels, as the shaders take it:
// its origin and size, which map frame pixels to the mask's texels.
func areaRect(area image.Rectangle) [4]float32 {
	return [4]float32{float32(area.Min.X), float32(area.Min.Y), float32(area.Dx()), float32(area.Dy())}
}

// keep keeps shapes as the mask's, with copies of their stops, which
// the scene's are not from frame to frame.
func (m *clipMaskSlot) keep(shapes []scene.ClipShape) {
	m.shapes = append(m.shapes[:0], shapes...)
	m.stops = m.stops[:0]
	for _, c := range shapes {
		m.stops = append(m.stops, c.Stops...)
	}
	at := 0
	for i := range m.shapes {
		if st := m.shapes[i].Stops; st != nil {
			m.shapes[i].Stops = m.stops[at : at+len(st) : at+len(st)]
			at += len(st)
		}
	}
}

// dropIdleMasks drops the least recently used masks this frame didn't use
// beyond idle bytes of them.
func (b *Builder) dropIdleMasks(idle int) {
	slices.SortFunc(b.maskSlots, func(x, y clipMaskSlot) int { return cmp.Compare(y.frame, x.frame) })
	for i := range b.maskSlots {
		m := &b.maskSlots[i]
		if m.frame == b.frame {
			continue
		}
		// The memory a mask keeps, which may be more than its pixels
		// take up: Resize reuses it for smaller ones.
		if idle -= cap(m.image.Pix); idle < 0 {
			clear(b.maskSlots[i:])
			b.maskSlots = b.maskSlots[:i]
			return
		}
	}
}
