package ui

import (
	"image"
	"image/color"
	"math"

	"gioui.org/f32"
	"gioui.org/font"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/text"
	"gioui.org/unit"
	"gioui.org/widget/material"

	"tvtray/internal/i18n"
)

// All drawing helpers use LOCAL pixel coordinates: gio applies the current
// transformation, so a rect from (0,0) lands wherever the parent layout
// placed this widget.

// ---- backgrounds -------------------------------------------------------------

// fill paints color over the entire clip area (the whole window when called
// before any layout insets).
func fill(gtx layout.Context, col color.NRGBA) {
	paint.Fill(gtx.Ops, col)
}

// fillRR paints a rounded rectangle of the given size at the local origin.
// Flex advances by the child's RETURNED size, so a spacer returning an empty
// Dimensions{} collapses to zero. These fill the main-axis allocation while
// staying minimal on the cross axis (a full-Max return would swallow all
// cross space and starve the flex siblings).
//
// flexSpacerH is a Flexed spacer inside a horizontal Flex.
func flexSpacerH(gtx layout.Context) layout.Dimensions {
	return layout.Dimensions{Size: image.Point{X: gtx.Constraints.Max.X, Y: gtx.Constraints.Min.Y}}
}

// flexSpacerV is a Flexed spacer inside a vertical Flex.
func flexSpacerV(gtx layout.Context) layout.Dimensions {
	return layout.Dimensions{Size: image.Point{X: gtx.Constraints.Min.X, Y: gtx.Constraints.Max.Y}}
}

func fillRR(gtx layout.Context, sz image.Point, radius int, col color.NRGBA) {
	if sz.X <= 0 || sz.Y <= 0 {
		return
	}
	paint.FillShape(gtx.Ops, col, clip.UniformRRect(imageRect(sz), radius).Op(gtx.Ops))
}

// pillPath is a rounded rectangle in float pixels, given by its left, top,
// right and bottom edges. The clip shapes take whole pixels only, and a
// crisp 1px line needs a path half a pixel inside the box edge.
func pillPath(gtx layout.Context, w, n, e, s, rad float32) clip.PathSpec {
	// https://pomax.github.io/bezierinfo/#circles_cubic
	const q = float32(4 * (math.Sqrt2 - 1) / 3)
	const iq = 1 - q
	var p clip.Path
	p.Begin(gtx.Ops)
	p.MoveTo(f32.Point{X: w + rad, Y: n})
	p.LineTo(f32.Point{X: e - rad, Y: n})                                                                 // N
	p.CubeTo(f32.Point{X: e - rad*iq, Y: n}, f32.Point{X: e, Y: n + rad*iq}, f32.Point{X: e, Y: n + rad}) // NE
	p.LineTo(f32.Point{X: e, Y: s - rad})                                                                 // E
	p.CubeTo(f32.Point{X: e, Y: s - rad*iq}, f32.Point{X: e - rad*iq, Y: s}, f32.Point{X: e - rad, Y: s}) // SE
	p.LineTo(f32.Point{X: w + rad, Y: s})                                                                 // S
	p.CubeTo(f32.Point{X: w + rad*iq, Y: s}, f32.Point{X: w, Y: s - rad*iq}, f32.Point{X: w, Y: s - rad}) // SW
	p.LineTo(f32.Point{X: w, Y: n + rad})                                                                 // W
	p.CubeTo(f32.Point{X: w, Y: n + rad*iq}, f32.Point{X: w + rad*iq, Y: n}, f32.Point{X: w + rad, Y: n}) // NW
	return p.End()
}

// strokeRR draws a rounded rectangle's 1px border at the local origin.
// Like a CSS border it lies entirely inside the box, on whole pixels: a
// stroke on the box edge itself lands half on each neighbouring pixel and
// comes out as a blurred two-pixel line.
func strokeRR(gtx layout.Context, sz image.Point, radius int, col color.NRGBA) {
	if sz.X <= 0 || sz.Y <= 0 {
		return
	}
	rad := min(float32(radius), float32(min(sz.X, sz.Y))/2-0.5)
	if rad < 0 {
		rad = 0
	}
	path := pillPath(gtx, 0.5, 0.5, float32(sz.X)-0.5, float32(sz.Y)-0.5, rad)
	paint.FillShape(gtx.Ops, col, (clip.Stroke{Path: path, Width: 1}).Op())
}

// hair is one device pixel as a dp value: a CSS 1px border stays one
// device pixel at any scale, as the browser snapped it.
func hair(gtx layout.Context) unit.Dp {
	if gtx.Metric.PxPerDp <= 0 {
		return unit.Dp(1)
	}
	return unit.Dp(1 / gtx.Metric.PxPerDp)
}

// frame draws a 1px border around a box of the given size, at the local
// origin, on its outermost pixels (panel.html: body { border: 1px }).
func frame(gtx layout.Context, sz image.Point, col color.NRGBA) {
	if sz.X < 2 || sz.Y < 2 {
		return
	}
	for _, r := range []image.Rectangle{
		{Max: image.Point{X: sz.X, Y: 1}},
		{Min: image.Point{Y: sz.Y - 1}, Max: image.Point{X: sz.X, Y: sz.Y}},
		{Max: image.Point{X: 1, Y: sz.Y}},
		{Min: image.Point{X: sz.X - 1}, Max: image.Point{X: sz.X, Y: sz.Y}},
	} {
		paint.FillShape(gtx.Ops, col, clip.Rect(r).Op())
	}
}

// fillCircle paints a circle centered at a local pixel point.
func fillCircle(gtx layout.Context, c image.Point, radius int, col color.NRGBA) {
	r := image.Rectangle{
		Min: image.Point{X: c.X - radius, Y: c.Y - radius},
		Max: image.Point{X: c.X + radius, Y: c.Y + radius},
	}
	paint.FillShape(gtx.Ops, col, clip.UniformRRect(r, radius).Op(gtx.Ops))
}

// strokeCircle outlines a circle.
func strokeCircle(gtx layout.Context, c image.Point, radius int, col color.NRGBA, width float32) {
	var p clip.Path
	p.Begin(gtx.Ops)
	p.MoveTo(fpt(float32(c.X+radius), float32(c.Y)))
	p.ArcTo(fpt(float32(c.X), float32(c.Y)), fpt(float32(c.X), float32(c.Y)), 2*math.Pi)
	paint.FillShape(gtx.Ops, col, (clip.Stroke{Path: p.End(), Width: width}).Op())
}

// ---- text --------------------------------------------------------------------

// label is one piece of styled text, matching style.css font conventions.
type label struct {
	text     string
	size     int // 14 normal, 12 small
	col      color.NRGBA
	weight   font.Weight
	mono     bool
	maxLines int
	align    text.Alignment
}

func makeLabel(t string) label  { return label{text: t, size: 14, col: currentPal.text} }
func mutedLabel(t string) label { return label{text: t, size: 12, col: currentPal.muted} }
func smallLabel(t string) label { return label{text: t, size: 12, col: currentPal.text} }
func dangerText(t string) label { return label{text: t, size: 12, col: currentPal.danger} }
func accentText(t string) label { return label{text: t, size: 12, col: currentPal.accent} }

func bold(t string) label {
	l := makeLabel(t)
	l.weight = font.SemiBold // style.css uses font-weight: 600
	return l
}

func (l label) with(f func(*label)) label {
	l2 := l
	f(&l2)
	return l2
}

// layout draws the label using the shared material theme.
func (l label) layout(gtx layout.Context) layout.Dimensions {
	ls := material.Label(themeFor(gtx), unit.Sp(float32(l.size)), l.text)
	ls.Color = l.col
	ls.Alignment = l.align
	ls.Font.Weight = l.weight
	if l.mono {
		ls.Font.Typeface = "Consolas"
	}
	ls.MaxLines = max(1, l.maxLines)
	ls.Truncator = "…"
	return ls.Layout(gtx)
}

// lineBox lays the label out on the web's line: style.css sets line-height
// 1.4, so a 12px text occupies 16.8px with the text centered in it. A gio
// label in a taller box keeps its text at the top, so when its natural
// height is shorter the text is measured first and drawn at the centering
// offset. The line is always exactly line-height tall, as in a browser,
// where the font's own line metrics don't change it.
func (l label) lineBox(gtx layout.Context) layout.Dimensions {
	line := gtx.Dp(unit.Dp(1.4 * float32(l.size)))
	gtx.Constraints.Min.Y = 0
	m := op.Record(gtx.Ops)
	d := l.layout(gtx)
	m.Stop() // measured only, never replayed
	// the half-leading above the text, negative when the glyphs outgrow the line
	off := (line - d.Size.Y) / 2
	st := op.Offset(image.Point{Y: off}).Push(gtx.Ops)
	d = l.layout(gtx)
	st.Pop()
	d.Baseline += off
	d.Size.Y = line
	return d
}

// ---- icons (drawn with paths, no assets) -------------------------------------

func fpt(x, y float32) f32.Point { return f32.Point{X: x, Y: y} }

// drawX paints a cross (two strokes) centered at cx,cy with half-span half.
// Used for the chip delete control: a drawn cross keeps a stable size and
// alignment unlike a "×" glyph, whose metrics vary by font.
func drawX(gtx layout.Context, cx, cy, half int, col color.NRGBA, width float32) {
	stroke := func(x1, y1, x2, y2 float32) {
		var p clip.Path
		p.Begin(gtx.Ops)
		p.MoveTo(fpt(x1, y1))
		p.LineTo(fpt(x2, y2))
		paint.FillShape(gtx.Ops, col, (clip.Stroke{Path: p.End(), Width: width}).Op())
	}
	stroke(float32(cx-half), float32(cy-half), float32(cx+half), float32(cy+half))
	stroke(float32(cx-half), float32(cy+half), float32(cx+half), float32(cy-half))
}

// drawPower paints the power symbol (vertical line + open circle) in a
// size×size box at the local origin.
func drawPower(gtx layout.Context, size int, col color.NRGBA) {
	cx, cy := float32(size)/2, float32(size)/2
	r := float32(size) * 0.36
	w := float32(size) * 0.10

	var p clip.Path
	p.Begin(gtx.Ops)
	p.MoveTo(fpt(cx, cy-r-float32(size)*0.10))
	p.LineTo(fpt(cx, cy-r*0.30))
	paint.FillShape(gtx.Ops, col, (clip.Stroke{Path: p.End(), Width: w}).Op())

	// ring with a gap at the top: from -115° clockwise to -65° (y-down coords)
	var c clip.Path
	c.Begin(gtx.Ops)
	a1 := -115 * math.Pi / 180
	c.MoveTo(fpt(cx+r*cosf(float32(a1)), cy+r*sinf(float32(a1))))
	c.ArcTo(fpt(cx, cy), fpt(cx, cy), -310*math.Pi/180)
	paint.FillShape(gtx.Ops, col, (clip.Stroke{Path: c.End(), Width: w}).Op())
}

// drawCheck paints a check mark inside a 16×16 box at the local origin.
func drawCheck(gtx layout.Context, size int, col color.NRGBA) {
	var p clip.Path
	p.Begin(gtx.Ops)
	p.MoveTo(fpt(float32(size)*18/100, float32(size)*52/100))
	p.LineTo(fpt(float32(size)*40/100, float32(size)*78/100))
	p.LineTo(fpt(float32(size)*82/100, float32(size)*22/100))
	paint.FillShape(gtx.Ops, col, (clip.Stroke{Path: p.End(), Width: 2}).Op())
}

// drawSpeaker paints the volume icon: a speaker with two sound waves, the
// web panel's 🔊 as one color. The glyph is 17dp wide for its 15dp of
// height, centered on the size×size box.
func drawSpeaker(gtx layout.Context, size int, col color.NRGBA) {
	h := float32(size)
	w := h * 17.0 / 15.0
	x0 := (h - w) / 2
	var p clip.Path
	p.Begin(gtx.Ops)
	p.MoveTo(fpt(x0, h*0.36))
	p.LineTo(fpt(x0+w*0.26, h*0.36))
	p.LineTo(fpt(x0+w*0.50, h*0.12))
	p.LineTo(fpt(x0+w*0.50, h*0.88))
	p.LineTo(fpt(x0+w*0.26, h*0.64))
	p.LineTo(fpt(x0, h*0.64))
	p.Close()
	paint.FillShape(gtx.Ops, col, (clip.Outline{Path: p.End()}).Op())

	cx, cy := x0+w*0.50, h/2
	lw := float32(max(1, gtx.Dp(unit.Dp(1.3))))
	for _, r := range []float32{w * 0.24, w * 0.45} {
		a1 := -50 * math.Pi / 180
		var a clip.Path
		a.Begin(gtx.Ops)
		a.MoveTo(fpt(cx+r*cosf(float32(a1)), cy+r*sinf(float32(a1))))
		a.ArcTo(fpt(cx, cy), fpt(cx, cy), 100*math.Pi/180)
		paint.FillShape(gtx.Ops, col, (clip.Stroke{Path: a.End(), Width: lw}).Op())
	}
}

// drawSun paints the backlight icon: a circle with eight rays, as large as
// the web panel's ☀ glyph (a 15px glyph draws smaller than its em box).
func drawSun(gtx layout.Context, size int, col color.NRGBA) {
	s := float32(size) * 0.78
	off := int((float32(size)-s)/2 + 0.5)
	st := op.Offset(image.Point{X: off, Y: off}).Push(gtx.Ops)
	defer st.Pop()
	cx, cy := s/2, s/2
	fillCircle(gtx, image.Point{X: int(cx + 0.5), Y: int(cy + 0.5)}, int(s*0.22), col)
	lw := float32(max(1, gtx.Dp(unit.Dp(1.3))))
	for i := 0; i < 8; i++ {
		a := float32(i) * math.Pi / 4
		r1, r2 := s*0.36, s*0.50
		var p clip.Path
		p.Begin(gtx.Ops)
		p.MoveTo(fpt(cx+cosf(a)*r1, cy+sinf(a)*r1))
		p.LineTo(fpt(cx+cosf(a)*r2, cy+sinf(a)*r2))
		paint.FillShape(gtx.Ops, col, (clip.Stroke{Path: p.End(), Width: lw}).Op())
	}
}

// drawGear paints a settings gear in a size×size box.
func drawGear(gtx layout.Context, size int, col color.NRGBA) {
	cx, cy := float32(size)/2, float32(size)/2
	r := float32(size) * 0.26
	var p clip.Path
	p.Begin(gtx.Ops)
	p.MoveTo(fpt(cx+r, cy))
	p.ArcTo(fpt(cx, cy), fpt(cx, cy), 2*math.Pi)
	paint.FillShape(gtx.Ops, col, (clip.Stroke{Path: p.End(), Width: float32(size) * 0.08}).Op())
	for i := 0; i < 8; i++ {
		a := float32(i) * math.Pi / 4
		var q clip.Path
		q.Begin(gtx.Ops)
		q.MoveTo(fpt(cx+cosf(a)*r*1.1, cy+sinf(a)*r*1.1))
		q.LineTo(fpt(cx+cosf(a)*r*1.55, cy+sinf(a)*r*1.55))
		paint.FillShape(gtx.Ops, col, (clip.Stroke{Path: q.End(), Width: float32(size) * 0.10}).Op())
	}
}

func cosf(a float32) float32 { return float32(math.Cos(float64(a))) }
func sinf(a float32) float32 { return float32(math.Sin(float64(a))) }

// tr is the i18n shortcut used by all render functions.
func tr(key string, args ...any) string { return i18n.T(key, args...) }

// imageRect returns a rect from (0,0) to p.
func imageRect(p image.Point) image.Rectangle {
	return image.Rectangle{Max: p}
}
