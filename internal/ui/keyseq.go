package ui

import (
	"image"
	"image/color"
	"strconv"
	"strings"

	"gioui.org/f32"
	"gioui.org/gesture"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/unit"
	"gioui.org/widget"

	"tvtray/internal/config"
)

// keyLabel is the chip text for a KEY_ code (keyseq.js LABELS).
func keyLabel(k string) string {
	if k == "KEY_RETURN" {
		return tr("key.back")
	}
	if l, ok := map[string]string{
		"KEY_MENU": "Menu", "KEY_HOME": "Home", "KEY_SOURCE": "Source",
		"KEY_TOOLS": "Tools", "KEY_INFO": "Info", "KEY_UP": "▲", "KEY_DOWN": "▼",
		"KEY_LEFT": "◀", "KEY_RIGHT": "▶", "KEY_ENTER": "OK", "KEY_EXIT": "Exit",
		"KEY_GUIDE": "Guide", "KEY_CH_LIST": "CH List",
	}[k]; ok {
		return l
	}
	return strings.TrimPrefix(k, "KEY_")
}

// miniRemoteLayout is the key picker grid of the add popover (keyseq.js).
var miniRemoteLayout = [5][3]string{
	{"KEY_MENU", "KEY_HOME", "KEY_SOURCE"},
	{"", "KEY_UP", ""},
	{"KEY_LEFT", "KEY_ENTER", "KEY_RIGHT"},
	{"", "KEY_DOWN", ""},
	{"KEY_RETURN", "KEY_EXIT", "KEY_INFO"},
}

const maxPauseMs = 120000

// ksChip is one macro step chip (click = pause popover, × = remove).
type ksChip struct {
	click widget.Clickable // pill body (pause popover)
	del   widget.Clickable // × sub-button
	rect  image.Rectangle  // field-local coordinates of the last frame
}

// keySeq is the keyseq.js field: wrapped chips, drag to reorder, click to
// edit the per-key pause, "+" opens the mini-remote picker popover. The
// popover itself is drawn by the owning window's popupHost.
type keySeq struct {
	mac      string
	get      func() []config.Step
	set      func([]config.Step)
	onChange func()
	// send delivers one key to the TV ("live" editing, keyseq.js press);
	// nil disables it.
	send func(key string)
	// openPop/closePop are provided by the window that hosts the popovers.
	openPop  func(draw func(gtx layout.Context) layout.Dimensions)
	closePop func()

	chips    []ksChip
	addCl    widget.Clickable
	pauseIdx int
	pauseEd  *entry

	// popover buttons are persistent (created once): gio routes input by
	// widget identity, a per-frame widget never receives its events
	pauseReset, pauseDone   *button
	pickerClear, pickerDone *button
	pickerLiveCb            *checkbox

	// one drag gesture for the whole field (like the web keyseq): press on
	// a chip, move to reorder, release. The per-chip clicks stay untouched
	// because the drag only grabs after the slop.
	drag      gesture.Drag
	dragIdx   int         // index of the dragged step, -1 when not dragging
	dragPos   image.Point // latest pointer position, field-local
	pressOff  image.Point // press offset within the dragged chip
	fieldSize image.Point // last laid-out field size

	pickerLive bool
	pickerBtns map[string]*button

	pauseBox, pickerBox boxPainter
}

func newKeySeq(mac string, get func() []config.Step, set func([]config.Step), onChange func()) *keySeq {
	k := &keySeq{mac: mac, get: get, set: set, onChange: onChange, pauseIdx: -1,
		dragIdx: -1, pickerBtns: map[string]*button{}}
	// like keyseq.js: the picker sends keys to the TV unless unticked
	k.pickerLive = true
	k.pauseReset = newButton("", nil)
	k.pauseDone = newPrimaryButton("", nil)
	k.pickerClear = newButton("", nil)
	k.pickerDone = newPrimaryButton("", nil)
	k.pickerLiveCb = newCheckbox(&k.pickerLive, "", nil)
	return k
}

func (k *keySeq) layout(gtx layout.Context) layout.Dimensions {
	steps := k.get()
	if len(k.chips) != len(steps) {
		k.chips = make([]ksChip, len(steps))
	}

	gapX := gtx.Dp(unit.Dp(6))
	gapY := gtx.Dp(unit.Dp(6))
	avail := gtx.Constraints.Max.X

	// process the field-level drag (keyseq.js): the ghost follows the
	// pointer while pressed, the chip lands on release — reordering once
	// against the current rects instead of per-crossing (per-crossing swaps
	// against stale rects oscillate and end up as a no-op).
	for {
		ev, ok := k.drag.Update(gtx.Metric, gtx.Source, gesture.Both)
		if !ok {
			break
		}
		switch ev.Kind {
		case pointer.Press:
			k.dragPos = roundPt(ev.Position)
			k.dragIdx = k.chipAt(k.dragPos)
			if k.dragIdx >= 0 {
				k.pressOff = image.Point{
					X: k.dragPos.X - k.chips[k.dragIdx].rect.Min.X,
					Y: k.dragPos.Y - k.chips[k.dragIdx].rect.Min.Y,
				}
				// presses in the × zone are removals, not drags
				if k.dragPos.X > k.chips[k.dragIdx].rect.Max.X-xZoneDp(gtx) {
					k.dragIdx = -1
				}
			}
		case pointer.Drag:
			k.dragPos = roundPt(ev.Position)
		case pointer.Release:
			if k.dragIdx >= 0 && k.dragIdx < len(steps) {
				if tgt := k.chipAt(k.dragPos); tgt >= 0 && tgt != k.dragIdx {
					next := append([]config.Step(nil), steps...)
					moved := next[k.dragIdx]
					next = append(next[:k.dragIdx], next[k.dragIdx+1:]...)
					next = append(next[:tgt], append([]config.Step{moved}, next[tgt:]...)...)
					k.set(next)
					steps = next
					k.pauseIdx = -1
					k.changed()
				}
			}
			k.dragIdx = -1
		case pointer.Cancel:
			k.dragIdx = -1
		}
	}

	// pass 1: measure chip widths
	widths := make([]int, len(steps))
	for i := range steps {
		var w int
		op.Record(gtx.Ops).Stop()
		g2 := gtx
		g2.Constraints = layout.Constraints{Max: image.Point{X: avail, Y: 1e6}}
		w = k.measureChip(g2, steps[i])
		widths[i] = w
	}
	addW := k.measureAdd(gtx)

	// pass 2: greedy wrap into rows
	type krow struct {
		items []int
		w     int
	}
	rows := []krow{{}}
	for i := range steps {
		need := widths[i]
		if len(rows[len(rows)-1].items) > 0 {
			need += gapX
		}
		last := &rows[len(rows)-1]
		if last.w+need > avail && len(last.items) > 0 {
			rows = append(rows, krow{items: []int{i}, w: widths[i]})
		} else {
			last.items = append(last.items, i)
			last.w += need
		}
	}

	chipH := gtx.Dp(unit.Dp(26))
	// rows of chips, then the "+" chip
	var children []layout.FlexChild
	y := 0
	for _, r := range rows {
		r := r
		kids := []layout.FlexChild{}
		x := 0
		for n, idx := range r.items {
			idx := idx
			if n > 0 {
				kids = append(kids, gapH(6))
				x += gapX
			}
			k.chips[idx].rect = image.Rectangle{
				Min: image.Point{X: x, Y: y},
				Max: image.Point{X: x + widths[idx], Y: y + chipH},
			}
			kids = append(kids, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return k.chip(gtx, idx, steps[idx])
			}))
			x += widths[idx]
		}
		y += chipH + gapY
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{}.Layout(gtx, kids...)
		}))
	}
	if len(rows) > 0 && len(rows[len(rows)-1].items) > 0 && rows[len(rows)-1].w+gapX+addW <= avail {
		// "+" fits on the last row
		last := &rows[len(rows)-1]
		children[len(children)-1] = layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			kids := []layout.FlexChild{}
			x := 0
			for n, idx := range last.items {
				idx := idx
				if n > 0 {
					kids = append(kids, gapH(6))
					x += gapX
				}
				kids = append(kids, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return k.chip(gtx, idx, steps[idx])
				}))
				x += widths[idx]
			}
			kids = append(kids, gapH(6))
			kids = append(kids, layout.Rigid(k.addChip))
			return layout.Flex{}.Layout(gtx, kids...)
		})
		y -= gapY
	} else {
		children = append(children, layout.Rigid(k.addChip))
	}

	dims := layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
	k.fieldSize = dims.Size

	// field-level drag area (pass-through, so chip clicks still work)
	pst := pointer.PassOp{}.Push(gtx.Ops)
	stack := clip.Rect{Max: dims.Size}.Push(gtx.Ops)
	k.drag.Add(gtx.Ops)
	stack.Pop()
	pst.Pop()

	// while dragging, draw the chip again under the pointer (on top)
	if k.dragIdx >= 0 && k.dragIdx < len(steps) {
		ghostAt := image.Point{X: k.dragPos.X - k.pressOff.X, Y: k.dragPos.Y - k.pressOff.Y}
		sz := k.chips[k.dragIdx].rect.Size()
		if sz.X <= 0 {
			sz = image.Point{X: gtx.Dp(unit.Dp(60)), Y: gtx.Dp(unit.Dp(26))}
		}
		rec := op.Record(gtx.Ops)
		op.Offset(ghostAt).Add(gtx.Ops)
		k.chipGhost(gtx, steps[k.dragIdx], sz)
		op.Defer(gtx.Ops, rec.Stop())
	}
	return dims
}

// xZoneDp is the width of the chip's × zone (also the drag-skip threshold).
func xZoneDp(gtx layout.Context) int { return gtx.Dp(unit.Dp(22)) }

// chip draws one pill: label + optional pause badge + a drawn ×.
//
// gio v0.10 note: Clickable.Layout drains (and discards) the click events,
// so each clickable is processed with Clicked() BEFORE its Layout here —
// the same pattern selectBox uses. pointer.PassOp keeps the drag gesture
// from shadowing the click area (the later handler would otherwise win).
func (k *keySeq) chip(gtx layout.Context, i int, s config.Step) layout.Dimensions {
	c := &k.chips[i]
	if c.click.Clicked(gtx) {
		k.openPause(i)
	}
	if c.del.Clicked(gtx) {
		next := append([]config.Step(nil), k.get()...)
		if i < len(next) {
			next = append(next[:i], next[i+1:]...)
			k.set(next)
			k.pauseIdx = -1
			k.changed()
		}
	}
	txt := keyLabel(s.Key)
	badge := ""
	if s.Pause > 0 {
		badge = " ⏱" + strconv.Itoa(s.Pause)
	}
	lb := smallLabel(txt + badge)
	lb.size = 12
	lb.col = currentPal.text
	gtx.Constraints.Min.X = 0

	m := op.Record(gtx.Ops)
	dims := lb.layout(gtx)
	m.Stop()
	// pill = 12dp text pad + text + 6dp gap + 22dp × zone: the text must
	// never reach into the × zone (the old +24dp pill let it overlap).
	xW := xZoneDp(gtx)
	sz := image.Point{
		X: dims.Size.X + gtx.Dp(unit.Dp(12+6)) + xW,
		Y: max(dims.Size.Y+gtx.Dp(unit.Dp(10)), gtx.Dp(unit.Dp(26))),
	}

	// the chip being dragged fades out (style.css .chip.dragging)
	dragging := k.dragIdx == i && k.drag.Dragging()
	fade := func(c color.NRGBA) color.NRGBA {
		if dragging {
			return nalpha(c, 110)
		}
		return c
	}
	lb.col = fade(currentPal.text)

	bg := fade(currentPal.surface2)
	if !dragging && c.click.Hovered() {
		bg = mix(bg, currentPal.text, 0.06)
	}
	fillRR(gtx, sz, sz.Y/2, bg)
	strokeRR(gtx, sz, sz.Y/2, fade(currentPal.border))

	// body area (left of the × zone) for the pause popover
	body := image.Point{X: sz.X - xW, Y: sz.Y}
	stack := clip.Rect{Max: body}.Push(gtx.Ops)
	c.click.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Dimensions{Size: body}
	})
	stack.Pop()

	// × zone. The offset is essential: the clickable area is registered in
	// the current coordinates, and clip rects intersect — without the shift
	// the area (0..w) would meet the zone (body.X..sz.X) in an empty region
	// and the × would never receive a click. The offset needs its own
	// TransformStack: clip.Stack.Pop restores the clip but NOT the offset,
	// and a leaked offset shifted every op after it (the "Menu"→"Me" bug).
	xzone := image.Rectangle{
		Min: image.Point{X: body.X, Y: 0},
		Max: sz,
	}
	xStack := clip.Rect(xzone).Push(gtx.Ops)
	xOff := op.Offset(image.Point{X: body.X, Y: 0}).Push(gtx.Ops)
	c.del.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Dimensions{Size: image.Point{X: xW, Y: sz.Y}}
	})
	xOff.Pop()
	xStack.Pop()

	// the cross is drawn (two strokes) instead of a "×" glyph: stable size
	// and alignment, red on hover like style.css .chip .x:hover
	xc := currentPal.muted
	if c.del.Hovered() {
		xc = currentPal.danger
	}
	drawX(gtx, body.X+xW/2, sz.Y/2-gtx.Dp(unit.Dp(2)), gtx.Dp(unit.Dp(4)), fade(xc), float32(gtx.Dp(unit.Dp(24)))/10.0)

	// text + badge
	tSt := op.Offset(image.Point{X: gtx.Dp(unit.Dp(12)), Y: (sz.Y - dims.Size.Y) / 2}).Push(gtx.Ops)
	lb.layout(gtx)
	tSt.Pop()

	return layout.Dimensions{Size: sz}
}

// chipGhost paints a semi-transparent copy of the chip while dragging.
func (k *keySeq) chipGhost(gtx layout.Context, s config.Step, sz image.Point) {
	txt := keyLabel(s.Key)
	if s.Pause > 0 {
		txt += " ⏱" + strconv.Itoa(s.Pause)
	}
	lb := smallLabel(txt)
	lb.size = 12
	fillRR(gtx, sz, sz.Y/2, nalpha(currentPal.accent, 110))
	m := op.Record(gtx.Ops)
	d := lb.layout(gtx)
	m.Stop()
	defer opOffset(gtx, image.Point{X: gtx.Dp(unit.Dp(12)), Y: (sz.Y - d.Size.Y) / 2})()
	lb.layout(gtx)
}

// measureChip returns the pill width for a step.
func (k *keySeq) measureChip(gtx layout.Context, s config.Step) int {
	txt := keyLabel(s.Key)
	if s.Pause > 0 {
		txt += " ⏱" + strconv.Itoa(s.Pause)
	}
	lb := smallLabel(txt)
	lb.size = 12
	m := op.Record(gtx.Ops)
	d := lb.layout(gtx)
	m.Stop()
	return d.Size.X + gtx.Dp(unit.Dp(12+6)) + xZoneDp(gtx)
}

// addChip is the trailing "+" chip that opens the key picker.
func (k *keySeq) addChip(gtx layout.Context) layout.Dimensions {
	if k.addCl.Clicked(gtx) {
		k.openPicker()
	}
	text := tr("ks.add")
	if len(k.get()) > 0 {
		text = "+"
	}
	lb := smallLabel(text)
	lb.size = 12
	lb.col = currentPal.accent
	gtx.Constraints.Min.X = 0
	m := op.Record(gtx.Ops)
	dims := lb.layout(gtx)
	m.Stop()
	sz := image.Point{X: dims.Size.X + gtx.Dp(unit.Dp(16)), Y: gtx.Dp(unit.Dp(26))}
	bg := currentPal.surface
	if k.addCl.Hovered() {
		bg = mix(bg, currentPal.text, 0.06)
	}
	fillRR(gtx, sz, sz.Y/2, bg)
	strokeRR(gtx, sz, sz.Y/2, currentPal.border)
	stack := clip.Rect{Max: sz}.Push(gtx.Ops)
	k.addCl.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Dimensions{Size: sz}
	})
	stack.Pop()
	defer opOffset(gtx, image.Point{X: gtx.Dp(unit.Dp(8)), Y: (sz.Y - dims.Size.Y) / 2})()
	lb.layout(gtx)
	return layout.Dimensions{Size: sz}
}

func (k *keySeq) measureAdd(gtx layout.Context) int {
	text := tr("ks.add")
	if len(k.get()) > 0 {
		text = "+"
	}
	lb := smallLabel(text)
	lb.size = 12
	lb.col = currentPal.accent
	m := op.Record(gtx.Ops)
	d := lb.layout(gtx)
	m.Stop()
	return d.Size.X + gtx.Dp(unit.Dp(16))
}

// chipAt finds the chip index whose rect contains a field-local point.
func (k *keySeq) chipAt(p image.Point) int {
	for i := range k.chips {
		if p.In(k.chips[i].rect) {
			return i
		}
	}
	return -1
}

// openPause shows the pause popover for one chip.
func (k *keySeq) openPause(i int) {
	k.pauseIdx = i
	k.pauseEd = newEntry(tr("ks.pauseHint"), 90)
	k.pauseEd.Editor.Filter = "0123456789"
	if s := k.get(); i < len(s) && s[i].Pause > 0 {
		k.pauseEd.SetText(strconv.Itoa(s[i].Pause))
	}
	if k.openPop != nil {
		k.openPop(k.pausePop)
	}
}

// openPicker shows the mini-remote key picker popover.
func (k *keySeq) openPicker() {
	if k.openPop != nil {
		k.openPop(k.pickerPop)
	}
}

// pausePop renders the pause editing popover.
func (k *keySeq) pausePop(gtx layout.Context) layout.Dimensions {
	if w := gtx.Dp(unit.Dp(320)); gtx.Constraints.Max.X > w {
		gtx.Constraints.Max.X = w
	}
	steps := k.get()
	i := k.pauseIdx
	if i < 0 || i >= len(steps) {
		return layout.Dimensions{}
	}
	return popoverCard(gtx, &k.pauseBox, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return bold(keyLabel(steps[i].Key)).layout(gtx)
			}),
			gapV(4),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return mutedLabel(tr("ks.pause") + " · " + tr("ks.pauseHint")).layout(gtx)
			}),
			gapV(4),
			layout.Rigid(k.pauseEd.layout),
			gapV(8),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				k.pauseReset.Set(tr("ks.reset"))
				k.pauseReset.onTap = func() {
					next := append([]config.Step(nil), steps...)
					next[i].Pause = 0
					k.set(next)
					k.changed()
					k.closePopSafe()
				}
				k.pauseDone.Set(tr("ks.done"))
				k.pauseDone.onTap = func() {
					v := 0
					if t := k.pauseEd.Text(); t != "" {
						v = max(0, min(maxPauseMs, parseNum(t)))
					}
					next := append([]config.Step(nil), steps...)
					next[i].Pause = v
					k.set(next)
					k.changed()
					k.closePopSafe()
				}
				return layout.Flex{}.Layout(gtx,
					layout.Flexed(1, k.pauseReset.layout), gapH(8), layout.Flexed(1, k.pauseDone.layout))
			}),
		)
	})
}

// pickerPop renders the mini-remote key picker popover.
func (k *keySeq) pickerPop(gtx layout.Context) layout.Dimensions {
	if w := gtx.Dp(unit.Dp(210)); gtx.Constraints.Max.X > w {
		gtx.Constraints.Max.X = w
	}
	press := func(key string) {
		k.set(append(k.get(), config.Step{Key: key}))
		k.changed()
		// live editing: deliver the key to the TV right away (keyseq.js)
		if k.pickerLive && k.send != nil {
			k.send(key)
		}
	}
	return popoverCard(gtx, &k.pickerBox, func(gtx layout.Context) layout.Dimensions {
		children := []layout.FlexChild{}
		for _, rowKeys := range miniRemoteLayout {
			rowKeys := rowKeys
			children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				kids := []layout.FlexChild{}
				for _, key := range rowKeys {
					key := key
					if key == "" {
						kids = append(kids, layout.Rigid(gapCell(44, 30)))
					} else {
						b := k.pickerBtns[key]
						if b == nil {
							b = newButton(keyLabel(key), func() { press(key) })
							b.fixedW, b.fixedH = 44, 30
							b.fsize = 12
							if key == "KEY_ENTER" {
								b.round = true
							}
							k.pickerBtns[key] = b
						}
						kids = append(kids, layout.Rigid(b.layout))
					}
				}
				return layout.Flex{Alignment: layout.Middle}.Layout(gtx, kids...)
			}))
			children = append(children, gapV(4))
		}
		children = children[:len(children)-1]
		children = append(children,
			gapV(8),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				k.pickerLiveCb.text = tr("ks.live")
				return k.pickerLiveCb.layout(gtx)
			}),
			gapV(8),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				k.pickerClear.Set(tr("ks.clear"))
				k.pickerClear.onTap = func() {
					k.set([]config.Step{})
					k.changed()
					k.closePopSafe()
				}
				k.pickerDone.Set(tr("ks.done"))
				k.pickerDone.onTap = k.closePopSafe
				return layout.Flex{}.Layout(gtx,
					layout.Flexed(1, k.pickerClear.layout), gapH(8), layout.Flexed(1, k.pickerDone.layout))
			}),
		)
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
	})
}

func (k *keySeq) closePopSafe() {
	if k.closePop != nil {
		k.closePop()
	}
}

// changed fires onChange when set (nil for read-only editors).
func (k *keySeq) changed() {
	if k.onChange != nil {
		k.onChange()
	}
}

// popoverCard draws the rounded .minirc surface around popover content.
// The background is painted before the content (no macro replay over text,
// see boxPainter); the size comes from the previous frame.
func popoverCard(gtx layout.Context, b *boxPainter, w layout.Widget) layout.Dimensions {
	b.paint(gtx, b.w, b.h, 8, currentPal.surface, currentPal.border)
	inner := layout.Inset{Left: unit.Dp(12), Right: unit.Dp(12), Top: unit.Dp(10), Bottom: unit.Dp(10)}.Layout(gtx, w)
	b.update(inner.Size)
	return inner
}

func roundPt(p f32.Point) image.Point {
	return image.Point{X: int(p.X + .5), Y: int(p.Y + .5)}
}

func parseNum(s string) int {
	v := 0
	for _, r := range s {
		if r < '0' || r > '9' {
			return v
		}
		v = v*10 + int(r-'0')
	}
	return v
}
