package ui

import (
	"image"
	"image/color"
	"math"
	"sync"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/text"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"
)

// textMaterial is the theme of windows that have none of their own: the
// installer, which runs with no other window beside it, and the tests.
var textMaterial *material.Theme

// themes gives each window a theme of its own, found by the op.Ops it draws
// into. A theme's text shaper keeps its glyph cache in plain maps and is not
// safe for concurrent use, and every window is drawn in a goroutine of its
// own: with one theme for all, the panel and the settings shaping text at the
// same moment killed the process (a fatal "concurrent map read and map
// write" leaves no trace and cannot be caught).
var (
	themesMu sync.RWMutex
	themes   = map[*op.Ops]*material.Theme{}
)

// themeFor returns the theme of the window that is being drawn in this context.
func themeFor(gtx layout.Context) *material.Theme {
	themesMu.RLock()
	th := themes[gtx.Ops]
	themesMu.RUnlock()
	if th == nil {
		return textMaterial
	}
	return th
}

// useTheme gives the window drawing into ops a theme of its own.
func useTheme(ops *op.Ops) {
	th := newMaterialTheme()
	themesMu.Lock()
	themes[ops] = th
	themesMu.Unlock()
}

// dropTheme forgets a closed window's theme.
func dropTheme(ops *op.Ops) {
	themesMu.Lock()
	delete(themes, ops)
	themesMu.Unlock()
}

// invalidateHook re-renders all windows; ui.New sets it to UI.invalidateAll.
// Widgets use it when their painted size changed and the next frame must be
// produced without new input.
var invalidateHook func()

// boxPainter paints a rounded box behind its content. The content itself is
// drawn without any macro replay: gio v0.10 renders material text through
// GPU call ops, and replaying a macro that contains them corrupts the whole
// render (fill rectangles split and shift out of their parents). The box is
// therefore painted from the previous frame's size, corrected by one
// invalidate whenever the size changes.
type boxPainter struct{ w, h int }

func (p *boxPainter) paint(gtx layout.Context, w, h, r int, bg, border color.NRGBA) {
	if w <= 0 || h <= 0 {
		return
	}
	sz := image.Point{X: w, Y: h}
	fillRR(gtx, sz, r, bg)
	strokeRR(gtx, sz, r, border)
}

func (p *boxPainter) update(size image.Point) {
	if size != (image.Point{X: p.w, Y: p.h}) {
		p.w, p.h = size.X, size.Y
		if invalidateHook != nil {
			invalidateHook()
		}
	}
}

func newMaterialTheme() *material.Theme {
	th := material.NewTheme()
	if len(fontFaces) > 0 {
		th.Shaper = text.NewShaper(text.WithCollection(fontFaces))
	}
	th.Face = "Segoe UI"
	th.TextSize = unit.Sp(14)
	th.Palette.Fg = currentPal.text
	th.Palette.Bg = currentPal.bg
	th.Palette.ContrastBg = currentPal.accent
	th.Palette.ContrastFg = currentPal.accentText
	return th
}

// btnKind matches style.css button variants.
type btnKind int

const (
	btnNormal btnKind = iota
	btnPrimary
	btnDanger
	btnIcon
)

// button is a style.css-styled button (surface-2 bg, 1px border, 6px radius,
// brightness hover/active, .45 opacity when disabled).
type button struct {
	click    widget.Clickable
	text     string
	kind     btnKind
	disabled bool
	onTap    func()
	// icon, when set, is drawn instead of the text (icon buttons)
	icon func(gtx layout.Context, size int, col color.NRGBA) layout.Dimensions
	// compact is the remote's 11px button (4px/2px padding, 5px radius).
	compact bool
	// fsize overrides the label font size in sp (dpad arrows 14, OK 12).
	fsize int
	// round makes the OK key a circle.
	round bool
	// fixedW/fixedH force a dp size, e.g. the dpad cells.
	fixedW, fixedH float32
	// iconDp is the size of the drawn icon; 0 means 16.
	iconDp float32

	// cssBox sizes the button the way style.css does: the content line is
	// 1.4 × the font size (line-height: 1.4) and the 1px border takes room
	// outside the padding. Off by default: the other windows were laid out
	// around the tighter natural text height.
	cssBox bool
	// padV, when set, replaces the vertical padding (dp).
	padV int
	// fg overrides the foreground color (e.g. the danger power key).
	fg    color.NRGBA
	fgSet bool
}

func newButton(text string, onTap func()) *button { return &button{text: text, onTap: onTap} }

// labelSize resolves the effective font size for this button.
func (b *button) labelSize() int {
	switch {
	case b.fsize != 0:
		return b.fsize
	case b.compact:
		return 11
	}
	return 14
}

func newPrimaryButton(text string, onTap func()) *button {
	return &button{text: text, kind: btnPrimary, onTap: onTap}
}

func newDangerButton(text string, onTap func()) *button {
	return &button{text: text, kind: btnDanger, onTap: onTap}
}

func newIconButton(text string, onTap func()) *button {
	return &button{text: text, kind: btnIcon, onTap: onTap}
}

func (b *button) Set(text string) { b.text = text }

// cssLinePx is the height of a style.css text line at this scale:
// line-height 1.4 × the font size, rounded up (19.6px is 35 device pixels
// at 175 %). The zero Metric is 1:1, as unit.Metric itself treats it.
func cssLinePx(m unit.Metric, sizeSp int) int {
	s := m.PxPerSp
	if s == 0 {
		s = 1
	}
	return int(math.Ceil(float64(s) * 1.4 * float64(sizeSp)))
}

// cssLine is the height of a style.css text line: line-height 1.4 × the
// font size, rounded up (19.6px is 35 device pixels at 175 %).
func cssLine(gtx layout.Context, sizeSp int) int {
	return cssLinePx(gtx.Metric, sizeSp)
}

// shade is the style.css button feedback: hover brightens by 8 %, the
// pressed state darkens by 8 % (filter: brightness(1.08) / (0.92)). Mixing
// toward black by w multiplies by 1-w, so a negative w brightens.
func shade(bg color.NRGBA, hovered, pressed bool) color.NRGBA {
	switch {
	case pressed:
		return mix(bg, color.NRGBA{A: 0xff}, 0.08)
	case hovered:
		return mix(bg, color.NRGBA{A: 0xff}, -0.08)
	}
	return bg
}

// layout draws and processes the click.
func (b *button) layout(gtx layout.Context) layout.Dimensions {
	if b.click.Clicked(gtx) && !b.disabled && b.onTap != nil {
		b.onTap()
	}
	hovered, pressed := b.click.Hovered(), b.click.Pressed()
	pal := currentPal
	var bg, fg, border color.NRGBA
	switch b.kind {
	case btnPrimary:
		bg, fg, border = pal.accent, pal.accentText, pal.accent
		if pressed {
			bg = mix(bg, color.NRGBA{A: 0xff}, 0.15)
		} else if hovered {
			bg = mix(bg, color.NRGBA{A: 0xff}, 0.08)
		}
	default:
		bg, fg, border = pal.surface2, pal.text, pal.border
		if b.kind == btnDanger || b.fgSet {
			fg = pal.danger
		}
		bg = shade(bg, hovered, pressed)
	}
	if b.fgSet {
		fg = b.fg
	}
	if b.disabled {
		bg = nalpha(bg, 120)
		fg = nalpha(fg, 120)
		border = nalpha(border, 120)
	}

	padX, padY, rad := 12, 6, 6
	if b.compact {
		padX, padY, rad = 2, 4, 5
	} else if b.kind == btnIcon || b.icon != nil {
		padX, padY = 8, 4
	}
	if b.padV != 0 {
		padY = b.padV
	}
	if b.round {
		rad = 999
	}
	return b.click.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		// content is the button's content box, baseline the text's (from
		// its top). With cssBox the content sits on the style.css line:
		// line-height 1.4, with the text's natural box centered in it
		// (textY) and an icon on it like an inline glyph.
		line := 0
		if b.cssBox {
			line = cssLine(gtx, b.labelSize())
		}
		var content image.Point
		var baseline int
		textY := 0
		icon := gtx.Dp(unit.Dp(16))
		if b.iconDp > 0 {
			icon = gtx.Dp(unit.Dp(b.iconDp))
		}
		if b.icon != nil {
			content = image.Point{X: icon, Y: max(icon, line)}
		} else {
			lb := makeLabel(b.text)
			lb.col = fg
			lb.size = b.labelSize()
			// Measured only, never replayed: a laid-out label paints its
			// text, and at the local origin it stuck out of the round OK
			// key, where the fill didn't cover it. Measured unconstrained:
			// a label takes the least width it is given, and a key that
			// took its share of a row for its text grew by its padding and
			// pushed the end of the row off the window.
			mgtx := gtx
			mgtx.Constraints.Min = image.Point{}
			m := op.Record(mgtx.Ops)
			natural := lb.layout(mgtx)
			m.Stop()
			content, baseline = natural.Size, natural.Baseline
			if b.cssBox {
				// the text sits on the style.css line, exactly line-height
				// tall whatever the font's own line metrics
				textY = (line - content.Y) / 2
				content.Y = line
			}
		}
		// the cssBox border is one device pixel, whatever the scale
		bw := 0
		minW := 20
		if b.cssBox {
			bw = 1
			if b.kind == btnIcon {
				minW = 32 // button.icon { min-width: 32px }
			}
		}
		sz := image.Point{
			X: max(content.X+gtx.Dp(unit.Dp(padX*2))+2*bw, gtx.Dp(unit.Dp(minW))),
			Y: max(content.Y+gtx.Dp(unit.Dp(padY*2))+2*bw, gtx.Dp(unit.Dp(18))),
		}
		if b.fixedW > 0 {
			sz.X = gtx.Dp(unit.Dp(b.fixedW))
		}
		if b.fixedH > 0 {
			sz.Y = gtx.Dp(unit.Dp(b.fixedH))
		}
		if gtx.Constraints.Min.X > sz.X {
			sz.X = gtx.Constraints.Min.X
		}
		if gtx.Constraints.Min.Y > sz.Y {
			sz.Y = gtx.Constraints.Min.Y
		}
		if b.round {
			rad = sz.Y / 2
		}
		fillRR(gtx, sz, rad, bg)
		strokeRR(gtx, sz, rad, border)
		off := image.Point{(sz.X - content.X) / 2, (sz.Y-content.Y)/2 + textY}
		defer op.Offset(off).Push(gtx.Ops).Pop()
		if b.icon != nil {
			b.icon(gtx, icon, fg)
		} else {
			lb := makeLabel(b.text)
			lb.col = fg
			lb.size = b.labelSize()
			// no wider than its text: a narrower key shows the whole of it
			gtx.Constraints.Min.X = 0
			gtx.Constraints.Max.X = max(content.X, 1)
			lb.layout(gtx)
		}
		return layout.Dimensions{Size: sz, Baseline: baseline + off.Y}
	})
}

// checkbox renders label.check: a 16px box + text, the whole row clickable.
type checkbox struct {
	click   widget.Clickable
	value   *bool
	text    string
	changed func(bool)
}

func newCheckbox(v *bool, text string, changed func(bool)) *checkbox {
	return &checkbox{value: v, text: text, changed: changed}
}

func (c *checkbox) layout(gtx layout.Context) layout.Dimensions {
	if c.click.Clicked(gtx) {
		*c.value = !*c.value
		if c.changed != nil {
			c.changed(*c.value)
		}
	}
	return c.click.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		box := layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return drawCheckboxBox(gtx, *c.value)
		})
		gap := gapH(8)
		text := layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return makeLabel(c.text).layout(gtx)
		})
		dims := layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, box, gap, text)
		return dims
	})
}

// drawCheckboxBox paints the 16px square.
func drawCheckboxBox(gtx layout.Context, v bool) layout.Dimensions {
	size := gtx.Dp(unit.Dp(16))
	sz := image.Point{X: size, Y: size}
	if v {
		fillRR(gtx, sz, 3, currentPal.accent)
		drawCheck(gtx, size, currentPal.accentText)
	} else {
		fillRR(gtx, sz, 3, currentPal.surface)
		strokeRR(gtx, sz, 3, currentPal.border)
	}
	return layout.Dimensions{Size: sz}
}

// entry is a text/number input styled like style.css (surface, 1px border,
// 6px radius, 5px/8px padding).
type entry struct {
	Editor widget.Editor
	hint   string
	width  int // dp; 0 = grow to available width
	bg     boxPainter
}

func newEntry(hint string, width int) *entry {
	e := &entry{hint: hint, width: width}
	e.Editor.SingleLine = true
	return e
}

func (e *entry) Text() string { return e.Editor.Text() }

func (e *entry) SetText(t string) {
	e.Editor.SetText(t)
}

func (e *entry) layout(gtx layout.Context) layout.Dimensions {
	if e.width > 0 {
		gtx.Constraints.Max.X = gtx.Dp(unit.Dp(e.width))
		gtx.Constraints.Min.X = gtx.Dp(unit.Dp(e.width))
	}
	padX, padY := unit.Dp(8), unit.Dp(5)
	// background first, no record/replay (see boxPainter)
	w := 0
	if e.width > 0 {
		w = gtx.Dp(unit.Dp(e.width))
	} else if gtx.Constraints.Min.X > 0 {
		w = gtx.Constraints.Min.X
	}
	h := e.bg.h
	if h <= 0 {
		h = gtx.Dp(unit.Dp(30))
	}
	if w > 0 {
		e.bg.paint(gtx, w, h, 6, currentPal.surface, currentPal.border)
	}
	dims := layout.Inset{Top: padY, Bottom: padY, Left: padX, Right: padX}.
		Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			ed := material.Editor(themeFor(gtx), &e.Editor, e.hint)
			ed.Color = currentPal.text
			ed.HintColor = currentPal.muted
			ed.TextSize = unit.Sp(14)
			return ed.Layout(gtx)
		})
	sz := image.Point{
		X: max(dims.Size.X, w, gtx.Dp(unit.Dp(40))),
		Y: max(dims.Size.Y, gtx.Dp(unit.Dp(30))),
	}
	e.bg.update(sz)
	return layout.Dimensions{Size: sz, Baseline: dims.Baseline}
}

// selectBox is a styled dropdown; the options popup is drawn by the window
// overlay (see overlay.go). When openFn is set, the click is delegated to
// the host (a popover anchored at the cursor) instead of a local toggle.
type selectBox struct {
	click    widget.Clickable
	options  []string
	selected string
	changed  func(string)
	open     bool
	openFn   func(*selectBox)
}

func newSelect(options []string, selected string, changed func(string)) *selectBox {
	return &selectBox{options: options, selected: selected, changed: changed}
}

func (s *selectBox) SetOptions(options []string, selected string) {
	s.options, s.selected = options, selected
}

func (s *selectBox) layout(gtx layout.Context) layout.Dimensions {
	if s.click.Clicked(gtx) {
		if s.openFn != nil {
			s.openFn(s)
		} else {
			s.open = !s.open
		}
	}
	return s.click.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		lb := makeLabel(s.selected)
		dims := lb.layout(gtx)
		w := max(dims.Size.X, gtx.Dp(unit.Dp(150))) + gtx.Dp(unit.Dp(26))
		h := dims.Size.Y + gtx.Dp(unit.Dp(10))
		if gtx.Constraints.Min.X > w {
			w = gtx.Constraints.Min.X
		}
		// a Flexed/grow select must never spill past its column: shrink
		// (the label already truncated to Max) instead of overflowing
		if w > gtx.Constraints.Max.X {
			w = gtx.Constraints.Max.X
		}
		sz := image.Point{X: w, Y: h}
		bg := currentPal.surface
		if s.click.Hovered() {
			bg = mix(bg, currentPal.text, 0.05)
		}
		fillRR(gtx, sz, 6, bg)
		strokeRR(gtx, sz, 6, currentPal.border)
		arrowX := sz.X - gtx.Dp(unit.Dp(10))
		arrowY := sz.Y / 2
		drawTriangle(gtx, arrowX, arrowY, gtx.Dp(unit.Dp(5)), currentPal.muted, s.open)
		off := image.Point{gtx.Dp(unit.Dp(8)), (sz.Y - dims.Size.Y) / 2}
		defer opOffset(gtx, off)()
		lb.layout(gtx)
		return layout.Dimensions{Size: sz, Baseline: dims.Baseline + off.Y}
	})
}

// drawTriangle points down when closed (up=false) and up when open.
func drawTriangle(gtx layout.Context, cx, cy, half int, col color.NRGBA, up bool) {
	var p clip.Path
	p.Begin(gtx.Ops)
	if up {
		p.MoveTo(fpt(float32(cx-half), float32(cy+2)))
		p.LineTo(fpt(float32(cx+half), float32(cy+2)))
		p.LineTo(fpt(float32(cx), float32(cy-4)))
	} else {
		p.MoveTo(fpt(float32(cx-half), float32(cy-2)))
		p.LineTo(fpt(float32(cx+half), float32(cy-2)))
		p.LineTo(fpt(float32(cx), float32(cy+4)))
	}
	paint.FillShape(gtx.Ops, col, (clip.Outline{Path: p.End()}).Op())
}

// opOffset returns a function that pushes and later pops a pixel offset.
func opOffset(gtx layout.Context, pt image.Point) func() {
	st := op.Offset(pt).Push(gtx.Ops)
	return st.Pop
}

// slider draws input[type=range]: thin track, accent fill and thumb.
type slider struct {
	f        widget.Float
	min      float64
	max      float64
	onChange func(float64)

	// disabled is the web .ctl of an offline TV: inert, 40 % opacity.
	disabled bool

	// under is the color the slider is painted on (the card): the track's
	// translucent layers are mixed with it here, see over.
	under color.NRGBA
}

func newSlider(min, max float64, value float64, onChange func(float64)) *slider {
	s := &slider{min: min, max: max, onChange: onChange}
	s.setSliderValue(value)
	return s
}

func (s *slider) setSliderValue(v float64) {
	frac := 0.0
	if s.max > s.min {
		frac = (v - s.min) / (s.max - s.min)
	}
	s.f.Value = float32(frac)
}

// value is the current integer step, rounded like <input type=range>: the
// float32 fraction of 19/20 stores just under, and truncation reported 18.
func (s *slider) value() float64 {
	return math.Round(s.min + float64(s.f.Value)*(s.max-s.min))
}

// sliderLine is the panel .ctl line the slider fills, 30dp: the whole
// line is the drag area. A Float's drag area is its own box ± 8dp, and a
// Flexed child is handed zero height — without a minimum the slider only
// responded in a thin band around its middle.
const sliderLine = 30

// Native range metrics (docs/screenshots/panel.png): the track is an 8px
// pill with a 1px outline; the thumb is 15px round and travels inside the
// track.
const (
	trackH = 8
	thumbD = 15

	// The outline and the track behind the thumb are the base color (white
	// in the dark theme, black in the light one) at these alphas: over the
	// dark card they are the screenshot's 858585 and 3b3b3b.
	trackOutlineA = 0x6c
	trackRestA    = 0x13
)

func (s *slider) layout(gtx layout.Context) layout.Dimensions {
	line := gtx.Dp(unit.Dp(sliderLine))
	if gtx.Constraints.Min.Y < line {
		gtx.Constraints.Min.Y = line
	}
	if gtx.Constraints.Max.Y < line {
		gtx.Constraints.Max.Y = line
	}
	sz := gtx.Constraints.Min
	// Like a native range input, the thumb travels inside the track: the
	// Float's box is the track minus the thumb, shifted by its radius. On
	// the full track it hung half outside at 0 and 100, over the neighbors.
	r := gtx.Dp(unit.Dp(thumbD)) / 2
	travel := image.Point{X: max(1, sz.X-2*r), Y: sz.Y}
	if !s.disabled {
		gtx.Constraints.Min = travel
		gtx.Constraints.Max = travel
		// Float.Layout drains the drag events itself (it calls Update
		// inside), so a change is detected across Layout. A second Update
		// never sees an event: onChange stayed silent and the thumb snapped
		// back each frame.
		before := s.f.Value
		off := op.Offset(image.Point{X: r}).Push(gtx.Ops)
		s.f.Layout(gtx, layout.Horizontal, unit.Dp(8))
		off.Pop()
		if s.f.Value != before && s.onChange != nil {
			s.onChange(s.value())
		}
	}
	thumbX := r + int(math.Round(float64(travel.X)*float64(s.f.Value)))

	// a disabled slider registered no drag handler, so it takes no input;
	// its paint is dimmed like the rest of the offline line
	base := color.NRGBA{A: 0xff}
	if currentPal.dark {
		base = color.NRGBA{R: 0xff, G: 0xff, B: 0xff, A: 0xff}
	}
	under := s.under
	if under == (color.NRGBA{}) {
		under = currentPal.surface
	}
	rest, outline, fill := over(base, trackRestA, under), over(base, trackOutlineA, under), currentPal.accent
	if s.disabled {
		rest, outline, fill = over(rest, dimAlpha, under), over(outline, dimAlpha, under), over(fill, dimAlpha, under)
	}
	mid := sz.Y / 2
	// pill paints one run of the track, x0..x1: the fill inside a 1px
	// outline. The fill is the pill inset by the outline and the outline a
	// stroke half a pixel inside the pill's edge, so the two never overlap
	// (stacked translucent layers would come out too light). The caps that
	// meet under the thumb are covered by it.
	pill := func(x0, x1 int, inner color.NRGBA) {
		h := float32(gtx.Dp(unit.Dp(trackH)))
		rad := min(h/2, float32(x1-x0)/2)
		top, bot := float32(mid)-h/2, float32(mid)+h/2
		paint.FillShape(gtx.Ops, outline, (clip.Stroke{
			Path:  pillPath(gtx, float32(x0)+0.5, top+0.5, float32(x1)-0.5, bot-0.5, rad-0.5),
			Width: 1,
		}).Op())
		if x1-x0 < 2 {
			return
		}
		paint.FillShape(gtx.Ops, inner, clip.Outline{
			Path: pillPath(gtx, float32(x0)+1, top+1, float32(x1)-1, bot-1, rad-1),
		}.Op())
	}
	pill(thumbX, sz.X, rest)
	pill(0, thumbX, fill)
	paint.FillShape(gtx.Ops, fill, clip.Ellipse(image.Rectangle{
		Min: image.Point{X: thumbX - r, Y: mid - r},
		Max: image.Point{X: thumbX + r, Y: mid + r},
	}).Op(gtx.Ops))
	return layout.Dimensions{Size: sz}
}

// gapH returns a fixed-width horizontal spacer.
func gapH(dp int) layout.FlexChild {
	return layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min.X = gtx.Dp(unit.Dp(dp))
		gtx.Constraints.Max.X = gtx.Dp(unit.Dp(dp))
		return layout.Dimensions{Size: image.Point{X: gtx.Dp(unit.Dp(dp)), Y: 1}}
	})
}

// gapV returns a fixed-height vertical spacer.
func gapV(dp int) layout.FlexChild {
	return layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min.Y = gtx.Dp(unit.Dp(dp))
		gtx.Constraints.Max.Y = gtx.Dp(unit.Dp(dp))
		return layout.Dimensions{Size: image.Point{X: 1, Y: gtx.Dp(unit.Dp(dp))}}
	})
}

// accentLink is the <a> of the web UI: small accent-colored clickable text.
type accentLink struct {
	click widget.Clickable
	text  string
	onTap func()
	// size is the font size in sp; 0 means 12.
	size int
}

func newAccentLink(text string, onTap func()) *accentLink {
	return &accentLink{text: text, onTap: onTap}
}

func (l *accentLink) layout(gtx layout.Context) layout.Dimensions {
	if l.click.Clicked(gtx) && l.onTap != nil {
		l.onTap()
	}
	lb := accentText(l.text)
	lb.size = l.size
	if lb.size == 0 {
		lb.size = 12
	}
	// An inline <a> sits on a line box of the page's line-height like the
	// text around it, exactly that tall whatever the font's own metrics. A
	// gio label keeps to the top of a taller box, so the text is measured
	// first and drawn at the centering offset. Only the label is measured
	// twice: laid out twice, the click would fire twice.
	line := cssLine(gtx, lb.size)
	m := op.Record(gtx.Ops)
	d := lb.layout(gtx)
	m.Stop()                       // measured only, never replayed
	textY := (line - d.Size.Y) / 2 // the half-leading above the text
	return l.click.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		defer op.Offset(image.Point{Y: textY}).Push(gtx.Ops).Pop()
		d := lb.layout(gtx)
		return layout.Dimensions{
			Size:     image.Point{X: d.Size.X + gtx.Dp(unit.Dp(4)), Y: line},
			Baseline: d.Baseline + textY,
		}
	})
}

// formRow is one grid row of the 220px label column form.
func formRow(labelText string, labelBold bool, content layout.Widget) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min.X = gtx.Dp(unit.Dp(220))
				gtx.Constraints.Max.X = gtx.Dp(unit.Dp(220))
				var l label
				if labelBold {
					l = bold(labelText)
				} else {
					l = makeLabel(labelText)
				}
				l.maxLines = 2
				return l.layout(gtx)
			}),
			gapH(14),
			layout.Flexed(1, content),
		)
	}
}

// wrapRow is the web's "row" with flex-wrap: widgets flow left-to-right and
// continue on the next line when they don't fit. gio's Flex has no wrap and
// silently squeezes trailing widgets into stubs that spill past the card
// edge, so button groups use this instead. Widgets are measured unbounded
// first (the discarded ops also drain their Clicked state, so taps fire
// exactly once), then placed in wrapped rows.
func wrapRow(gapDp int, ws []layout.Widget) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		g := gtx.Dp(unit.Dp(gapDp))
		avail := gtx.Constraints.Max.X
		widths := make([]int, len(ws))
		for i, w := range ws {
			m := op.Record(gtx.Ops)
			mg := gtx
			mg.Constraints.Min = image.Point{}
			mg.Constraints.Max.X = 1e6
			widths[i] = w(mg).Size.X
			m.Stop()
		}
		type wr struct {
			items []int
			w     int
		}
		rows := []wr{{}}
		for i := range ws {
			need := widths[i]
			if len(rows[len(rows)-1].items) > 0 {
				need += g
			}
			last := &rows[len(rows)-1]
			if last.w+need > avail && len(last.items) > 0 {
				rows = append(rows, wr{items: []int{i}, w: widths[i]})
			} else {
				last.items = append(last.items, i)
				last.w += need
			}
		}
		var kids []layout.FlexChild
		for ri, r := range rows {
			if ri > 0 {
				kids = append(kids, gapV(6))
			}
			kids = append(kids, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				kk := []layout.FlexChild{}
				for n, idx := range r.items {
					if n > 0 {
						kk = append(kk, gapH(gapDp))
					}
					kk = append(kk, layout.Rigid(ws[idx]))
				}
				return layout.Flex{Alignment: layout.Middle}.Layout(gtx, kk...)
			}))
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, kids...)
	}
}

// card is the style.css .card: rounded surface with a 1px border, 14px/16px
// padding and a 12px bottom margin. The background is painted before the
// content (see boxPainter why replay is not an option); its size comes from
// the previous frame and self-corrects with one invalidate.
func card(gtx layout.Context, b *boxPainter, w layout.Widget) layout.Dimensions {
	return layout.Inset{Bottom: unit.Dp(12)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		b.paint(gtx, b.w, b.h, 8, currentPal.surface, currentPal.border)
		inner := layout.Inset{Top: unit.Dp(14), Bottom: unit.Dp(14), Left: unit.Dp(16), Right: unit.Dp(16)}.Layout(gtx, w)
		b.update(inner.Size)
		return layout.Dimensions{Size: inner.Size, Baseline: inner.Baseline}
	})
}

// dot paints the 9px online status circle.
func dot(gtx layout.Context, on bool) layout.Dimensions {
	d := gtx.Dp(unit.Dp(9))
	fillCircle(gtx, image.Point{X: d / 2, Y: d / 2}, d/2, boolColor(on))
	return layout.Dimensions{Size: image.Point{X: d, Y: d}}
}

func boolColor(on bool) color.NRGBA {
	if on {
		return currentPal.ok
	}
	return currentPal.off
}
