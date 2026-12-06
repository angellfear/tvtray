package ui

import (
	"image"
	"image/color"
	"strconv"
	"sync"
	"time"

	"gioui.org/app"
	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/text"
	"gioui.org/unit"
	"gioui.org/widget"

	"tvtray/internal/config"
	"tvtray/internal/platform"
)

// panelTV is one TV row snapshot for the panel.
type panelTV struct {
	MAC          string
	Name         string
	Model        string
	Online       bool
	VolumeMode   string
	Volume       int
	BacklightOn  bool
	Backlight    int
	BacklightMax int
}

func (u *UI) panelList() []panelTV {
	out := []panelTV{}
	for _, tv := range u.store.Get().TVs {
		if !tv.ShowInPanel {
			continue
		}
		out = append(out, panelTV{
			MAC: tv.MAC, Name: tv.Name, Model: tv.Model,
			Online:       u.ctrl.Online(tv.MAC),
			VolumeMode:   tv.VolumeMode,
			Volume:       tv.Volume,
			BacklightOn:  tv.Backlight.Enabled,
			Backlight:    tv.Backlight.Current,
			BacklightMax: tv.Backlight.Max,
		})
	}
	return out
}

// panelRow keeps one TV's live widgets while the panel window is open.
// All gesture-bearing widgets are created once: gio routes input by widget
// identity, a widget rebuilt each frame never receives its events.
type panelRow struct {
	mac       string
	rowBox    boxPainter
	power     *button
	muteCl    widget.Clickable // bare speaker glyph (web .ico.btn: no chrome)
	remote    *button
	setupLink *accentLink
	vol       *slider
	bl        *slider

	// mu guards the fields below: the sends finish on their own goroutines.
	mu       sync.Mutex
	volSeq   uint64 // counts UPnP drags; a volume read landing after a newer one is stale
	volCache int    // UPnP: the volume last read from the TV or dragged (web volCache)
	volHeld  bool   // keys: the dragged value shows until its send is over
	volDrag  int
	blPhase  int // backlight drag: blNone, blDebouncing, then blRunning until the macro is over
	blDrag   int
}

// volCache values: like the web panel, an UPnP TV's volume is "…" until it
// has answered and "?" when it can't be read.
const (
	volUnknown    = -1
	volUnreadable = -2
)

// Backlight drag phases of panelRow.blPhase.
const (
	blNone = iota
	blDebouncing
	blRunning
)

// panelState is the per-popup live widget state.
type panelState struct {
	rows             map[string]*panelRow
	gear             *button
	openSettingsLink *accentLink
	// placed: the window has been fitted and anchored (drawPanel does it in
	// the first frame; the ViewEvent is the fallback). win is its native
	// handle as far as it is known.
	w      *app.Window
	placed bool
	win    earlyWindow
	askedH int // the window height asked for without a handle, in pixels

	// mu guards what the tray clicks (other goroutines) share with the
	// window's own: the handle, the content size of the last frame, where
	// the panel opens, and whether it is open.
	mu               sync.Mutex
	hwnd             uintptr
	size             image.Point
	anchorX, anchorY int
	hidden           bool      // closed by hide, until show
	hiddenAt         time.Time // when it hid itself; zero after a click closed it
	focused          bool      // it has the focus (Windows may show it without)
}

func (s *panelState) row(t panelTV) *panelRow {
	r := s.rows[t.MAC]
	if r == nil {
		r = &panelRow{mac: t.MAC, volCache: volUnknown}
		// The web buttons: button.icon with the 16px power svg inside 4px
		// padding and a 1px border, and the text button "Пульт".
		r.power = newIconButton("", nil)
		r.power.cssBox = true
		r.remote = newButton("", nil)
		r.remote.cssBox = true
		r.setupLink = newAccentLink("", nil)
		r.vol = newSlider(0, 100, float64(max(0, t.Volume)), nil)
		r.bl = newSlider(0, float64(max(1, t.BacklightMax)), float64(max(0, t.BacklightMax/2)), nil)
		s.rows[t.MAC] = r
	}
	return r
}

// panel.html metrics, in dp: #list, .tv, .ctl and button.icon of style.css.
const (
	listPad   = 8  // #list padding, and the gap between the cards
	tvPadX    = 12 // .tv padding
	tvPadY    = 10
	ctlHeight = 30 // .ctl line
	ctlIconW  = 22 // .ctl icon column
	ctlValW   = 34 // .ctl value column
	ctlGap    = 8  // .ctl column gap
	headerGap = 8  // header gap and the margin under the header
	footerGap = 6  // footer margin-top
	barPadX   = 12 // .bar padding
	barPadB   = 8
)

// dimAlpha is the opacity of an offline TV's controls (panel.html:
// .tv.offline .ctl { opacity: .4 }). A translucent color keeps its
// proportion: the native range's track is already see-through.
const dimAlpha = 102

// dimmed is c at 40 % over the card the control sits on.
func dimmed(c color.NRGBA) color.NRGBA {
	return over(c, dimAlpha, currentPal.surface)
}

// iconCell is the web .ctl 22px icon column: a bare 15px centered glyph,
// no button chrome (both the speaker and the sun look the same).
func iconCell(draw func(gtx layout.Context, size int, col color.NRGBA), offline bool) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		cell := gtx.Dp(unit.Dp(ctlIconW))
		g := gtx.Dp(unit.Dp(15))
		col := currentPal.text
		if offline {
			col = dimmed(col)
		}
		off := op.Offset(image.Point{X: (cell - g) / 2, Y: (cell - g) / 2}).Push(gtx.Ops)
		draw(gtx, g, col)
		off.Pop()
		return layout.Dimensions{Size: image.Point{X: cell, Y: cell}}
	}
}

// muteCell is the clickable speaker (web .ico.btn): bare glyph, cursor only.
// An offline TV's controls take no input.
func (r *panelRow) muteCell(u *UI, mac string, offline bool) layout.Widget {
	speaker := iconCell(drawSpeaker, offline)
	if offline {
		return speaker
	}
	return func(gtx layout.Context) layout.Dimensions {
		if r.muteCl.Clicked(gtx) {
			go u.quiet(func() error { return u.ctrl.Key(mac, "KEY_MUTE") })
		}
		return r.muteCl.Layout(gtx, speaker)
	}
}

// valCell is the web .ctl 34px value column: muted, right-aligned.
func (r *panelRow) valCell(txt string, offline bool) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min.X = gtx.Dp(unit.Dp(ctlValW))
		gtx.Constraints.Max.X = gtx.Dp(unit.Dp(ctlValW))
		return mutedLabel(txt).with(func(l *label) {
			l.maxLines = 1
			l.align = text.End
			if offline {
				l.col = dimmed(l.col)
			}
		}).lineBox(gtx)
	}
}

// panelTitle is the panel window's title: with gio's window class name it
// is how the first frame finds the window before its ViewEvent.
const panelTitle = "TvTray"

// anchorGap is the space between the panel's bottom edge and the cursor
// position it opened at (the tray icon just clicked).
const anchorGap = 8

// hideMemory is how long a panel that hid itself counts as just closed:
// a click on the tray icon takes the focus from an open panel before it
// reaches the icon, so the panel hides itself first and the click must not
// open it again at once.
const hideMemory = 400 * time.Millisecond

// popPanel is the click on the tray icon: the panel opens above the cursor
// (the cursor position at call time is where the icon was just clicked), and
// a click on an open one closes it. As in the web version, the window is
// made once and then shown and hidden, whole: opening it again is at once.
// (A window made anew for every click got the taskbar to show a button for
// it, and was long to come up in front.) Where Windows hides it there is
// nothing to hide it by: on other systems every click makes a new window.
func (u *UI) popPanel() {
	u.mu.Lock()
	st, gone := u.panel, u.panelGone
	u.mu.Unlock()
	switch {
	case st == nil && time.Since(gone) < hideMemory:
		// Where the panel is closed rather than hidden (any OS but Windows)
		// the window is gone by now: it lost the focus to this very click on
		// the tray icon, and must not open again at once.
		return
	case st != nil:
		u.togglePanel(st)
		return
	}

	anchorX, anchorY := platform.CursorPos()
	tvs := u.panelList()

	state := &panelState{rows: map[string]*panelRow{},
		gear:             newPanelIconButton(u.OpenSettings),
		openSettingsLink: newAccentLink("", u.OpenSettings),
		anchorX:          anchorX, anchorY: anchorY}
	w := new(app.Window)
	state.w = w
	u.registerPanel(w, state)
	w.Option(app.Title(panelTitle), app.Decorated(false),
		app.Size(unit.Dp(panelWidth), unit.Dp(panelHeight(tvs))))
	u.fetchVolumes(state, tvs)

	u.runWindow(w, nil, func(hwnd uintptr) {
		state.win.viewEvent(hwnd, state.fit)
		state.mu.Lock()
		state.hwnd = hwnd
		state.mu.Unlock()
		platform.RaiseHWND(hwnd)
	}, state.config, func(gtx layout.Context) (int, int) {
		u.drawPanel(gtx, state, w)
		return 0, 0
	})
}

// togglePanel is the tray click while the panel exists: an open panel
// closes, a closed one opens above the cursor. One that hid itself just now
// stays closed: this very click is what took the focus from it.
func (u *UI) togglePanel(s *panelState) {
	s.mu.Lock()
	hwnd, open := s.hwnd, !s.hidden
	justHid := time.Since(s.hiddenAt) < hideMemory
	s.mu.Unlock()
	switch {
	case hwnd == 0 && platform.HasWindowPlacement():
		// still being made: it shows itself
	case open:
		s.hide(false)
	case !justHid:
		u.fetchVolumes(s, u.panelList())
		s.show()
	}
}

// fetchVolumes asks the online UPnP TVs for their real volume, as the web
// panel did on every opening: the line shows the stored value until the TV
// answers.
func (u *UI) fetchVolumes(state *panelState, tvs []panelTV) {
	for _, t := range tvs {
		if t.Online && t.VolumeMode == config.VolumeUPnP {
			mac, row := t.MAC, state.row(t)
			go func() {
				v, err := u.ctrl.Volume(mac)
				if err != nil {
					v = volUnreadable
				}
				row.mu.Lock()
				row.volCache = v
				row.mu.Unlock()
				u.invalidateAll()
			}()
		}
	}
}

// show opens a closed panel above the cursor: it is put in place before it
// can be seen, with the size its content had in the last frame, and brought
// to the front. Windows may refuse the front; above the other windows, it is
// seen all the same.
func (s *panelState) show() {
	s.mu.Lock()
	s.anchorX, s.anchorY = platform.CursorPos()
	s.hidden, s.focused = false, false
	hwnd, wd, h := s.hwnd, s.size.X, s.size.Y
	s.mu.Unlock()
	pos := aboveCursor(s.anchorX, s.anchorY)
	s.w.Run(func() {
		sizeAndPlace(hwnd, wd, h, pos)
		platform.ShowPopupHWND(hwnd)
	})
}

// hide closes the panel. self says it did so itself — it lost the focus, or
// Escape was pressed —, which is remembered for a moment (see togglePanel).
func (s *panelState) hide(self bool) {
	s.mu.Lock()
	s.hidden, s.focused = true, false // the focus it loses by hiding is no reason to hide again
	s.hiddenAt = time.Time{}
	if self {
		s.hiddenAt = time.Now()
	}
	hwnd := s.hwnd
	s.mu.Unlock()
	if !platform.HasWindowPlacement() {
		// No handle to hide it by, and gio cannot show a hidden window
		// again either: the panel is closed, and the next click makes a
		// new one.
		closeWindow(s.w)
		return
	}
	if hwnd == 0 {
		return
	}
	s.w.Run(func() { platform.HideHWND(hwnd) })
}

// config is the web panel's HideOnFocusLost: the panel closes when it loses
// a focus it had — a click elsewhere, or a window of the app's opened. One
// that was shown without getting the focus (the front was refused) stays
// until the tray icon is clicked again.
func (s *panelState) config(e app.ConfigEvent) {
	s.mu.Lock()
	if e.Config.Focused {
		s.focused = true
		s.mu.Unlock()
		return
	}
	had := s.focused
	s.focused = false
	s.mu.Unlock()
	if had {
		s.hide(true)
	}
}

// drawPanel renders the whole panel window, kept exactly as tall as its
// content and hanging anchorGap above the cursor.
func (u *UI) drawPanel(gtx layout.Context, state *panelState, w *app.Window) {
	for {
		ev, ok := gtx.Event(key.Filter{Name: key.NameEscape})
		if !ok {
			break
		}
		if ke, ok := ev.(key.Event); ok && ke.State == key.Press {
			state.hide(true) // the web panel's HideOnEscape
		}
	}
	tvs := u.panelList()
	u.drawPanelList(gtx, state, tvs)
	state.fitWindow(gtx, tvs, w)
}

// fitWindow gives the panel window the pixel height of its content and
// anchors it. gio draws a window's first frames while it is still being set
// up and not shown, and delivers its ViewEvent only afterwards: the first
// frame is the moment to fit and place it, while it can't be seen. Waiting
// for the ViewEvent (or resizing through w.Option, which shows the window)
// let it appear first wherever Windows had created it, then jump.
func (s *panelState) fitWindow(gtx layout.Context, tvs []panelTV, w *app.Window) {
	wd, h := gtx.Metric.Dp(unit.Dp(panelWidth)), panelHeightPx(tvs, gtx.Metric)
	s.mu.Lock()
	s.size = image.Point{X: wd, Y: h}
	s.mu.Unlock()
	if s.placed && h == gtx.Constraints.Max.Y {
		return // as tall as its content
	}
	if s.win.hwnd == 0 && !platform.HasWindowPlacement() {
		// No handle to place it by on this OS: ask for the height alone,
		// once per height — a window manager may refuse it.
		if h != s.askedH {
			s.askedH = h
			w.Option(app.Size(unit.Dp(panelWidth), gtx.Metric.PxToDp(h)))
		}
		return
	}
	s.win.run(w, s.fit)
}

// fit gives the panel window the client size of its content and hangs it
// above the cursor position it was opened at. Runs on the window's own
// thread: Win32 calls send messages to it.
func (s *panelState) fit(hwnd uintptr) {
	if !s.placed {
		// a tray popup from before it is first seen: no taskbar button, and
		// above the other windows
		platform.HWNDSetPopup(hwnd)
	}
	sizeAndPlace(hwnd, s.size.X, s.size.Y, aboveCursor(s.anchorX, s.anchorY))
	s.placed = true
}

// aboveCursor is where a panel of this size goes: hanging anchorGap above
// the cursor position it was opened at, kept on the screen.
func aboveCursor(anchorX, anchorY int) func(_ uintptr, wd, h int) (x, y int) {
	return func(_ uintptr, wd, h int) (x, y int) {
		sw, _ := platform.ScreenSize()
		return min(max(0, anchorX-wd/2), sw-wd), max(0, anchorY-h-anchorGap)
	}
}

// drawPanelList draws the panel for the given TVs (the list is passed in so
// a render test can show one without a controller behind it), following
// panel.html: the body's 1px border, #list (8px padding, 8px between the
// cards) and the bottom bar.
func (u *UI) drawPanelList(gtx layout.Context, state *panelState, list []panelTV) {
	fill(gtx, currentPal.bg)
	size := gtx.Constraints.Min
	// the body border is 1 device pixel, as the browser snapped it
	layout.UniformInset(hair(gtx)).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.UniformInset(unit.Dp(listPad)).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					if len(list) == 0 {
						return u.panelEmpty(state)(gtx)
					}
					ws := make([]layout.FlexChild, 0, 2*len(list))
					for i, t := range list {
						if i > 0 {
							ws = append(ws, gapV(listPad))
						}
						ws = append(ws, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return u.panelTVCard(gtx, t, state.row(t))
						}))
					}
					return layout.Flex{Axis: layout.Vertical}.Layout(gtx, ws...)
				})
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.panelBar(gtx, state)
			}),
		)
	})
	frame(gtx, size, currentPal.border)
}

// panelEmpty is a panel without TVs: the web's .empty, 16px of padding and
// two centered lines (the body's 14px text, then the link on its own line).
// No card of its own: the text sits straight on the panel's background.
func (u *UI) panelEmpty(state *panelState) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		state.openSettingsLink.text = tr("panel.openSettings")
		state.openSettingsLink.size = 14
		return layout.UniformInset(unit.Dp(16)).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Vertical, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(makeLabel(tr("panel.empty")).with(func(l *label) { l.col = currentPal.muted }).lineBox),
				layout.Rigid(state.openSettingsLink.layout),
			)
		})
	}
}

// panelBar is the bottom bar: .bar { justify-content: space-between;
// align-items: center; padding: 0 12px 8px } with "TvTray" and the gear.
func (u *UI) panelBar(gtx layout.Context, state *panelState) layout.Dimensions {
	state.gear.icon = func(gtx layout.Context, size int, col color.NRGBA) layout.Dimensions {
		drawGear(gtx, size, col)
		return layout.Dimensions{Size: image.Point{X: size, Y: size}}
	}
	return layout.Inset{Left: unit.Dp(barPadX), Right: unit.Dp(barPadX), Bottom: unit.Dp(barPadB)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(mutedLabel("TvTray").lineBox),
			layout.Flexed(1, flexSpacerH),
			layout.Rigid(state.gear.layout),
		)
	})
}

// tvCard draws a .tv card: 1px border, 8px radius, 10px 12px padding. The
// box is painted from the previous frame's size (boxPainter).
func tvCard(gtx layout.Context, b *boxPainter, w layout.Widget) layout.Dimensions {
	b.paint(gtx, b.w, b.h, 8, currentPal.surface, currentPal.border)
	// the 1px border is one device pixel, as the browser snapped it
	dims := layout.UniformInset(hair(gtx)).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Top: unit.Dp(tvPadY), Bottom: unit.Dp(tvPadY), Left: unit.Dp(tvPadX), Right: unit.Dp(tvPadX)}.Layout(gtx, w)
	})
	b.update(dims.Size)
	return dims
}

// panelWidth is the panel window's width in dp.
const panelWidth = 340

// panelHeight is the height in dp popPanel opens the window with, before
// the window's scale is known: the content's height at scale 1, as the
// web's ResizePanel measured the page. fitPanelWindow then fits it to the
// pixel.
func panelHeight(tvs []panelTV) float64 {
	return max(60, float64(panelHeightPx(tvs, unit.Metric{}))) // never below the web's 60px floor
}

// panelHeightPx is the panel's exact height in pixels at the scale of m:
// the body border, #list with its padding and the 8px gaps between the
// cards, then the bar — with every dp and line box rounded the way the
// widgets round it.
func panelHeightPx(tvs []panelTV, m unit.Metric) int {
	dp := func(v float64) int { return m.Dp(unit.Dp(v)) }
	line := cssLinePx(m, 14) // the content line of the panel's buttons
	// A 12px line: its text is as tall as line-height 1.4 rounds up to.
	small := max(dp(16.8), cssLinePx(m, 12))
	// header is the power button (button.icon: a 16px glyph on the line,
	// 4px padding); footer is the text button "Пульт" (6px padding). Each
	// is taller than the text beside it.
	header := max(dp(16), line) + dp(8) + 2
	footer := line + dp(12) + 2
	card := func(backlight bool) int {
		h := 2 + 2*dp(tvPadY) + header + dp(headerGap) + dp(footerGap) + footer
		if backlight {
			return h + 2*dp(ctlHeight)
		}
		return h + dp(ctlHeight) + small // the 12px hint line
	}
	h := 2 + 2*dp(listPad)
	if len(tvs) == 0 {
		h += 2*dp(16) + dp(19.6) + line // .empty: padding, the text and the link
	}
	for i, tv := range tvs {
		if i > 0 {
			h += dp(listPad)
		}
		h += card(tv.BacklightOn)
	}
	return h + max(dp(15), line) + dp(8) + 2 + dp(barPadB) // the gear button, .bar padding
}

// ctlRow is the web .ctl: a 30px line of three centered cells — the 22px
// icon column, the slider and the 34px value — 8px apart.
func ctlRow(ico, input, val layout.Widget) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min.Y = gtx.Dp(unit.Dp(ctlHeight))
		gtx.Constraints.Max.Y = gtx.Constraints.Min.Y
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(ico),
			gapH(ctlGap),
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				// The native range has a 2px margin of its own, and its
				// width:100% ignores it: the track starts 2px into the
				// column and ends 2px past it.
				off := op.Offset(image.Point{X: gtx.Dp(unit.Dp(2))}).Push(gtx.Ops)
				d := input(gtx)
				off.Pop()
				return d
			}),
			gapH(ctlGap),
			layout.Rigid(val),
		)
	}
}

// newPanelIconButton makes a style.css button.icon: at least 32px wide and
// as tall as a text line with its padding and border (a lone 16px glyph
// would make it 24px).
func newPanelIconButton(onTap func()) *button {
	b := newIconButton("", onTap)
	b.cssBox = true
	// the web's ⚙ is a 14px text glyph, a little narrower than 16px
	b.iconDp = 15
	return b
}

// panelTVCard draws one .tv card: header (dot, name, power), volume,
// backlight, footer (status, remote).
func (u *UI) panelTVCard(gtx layout.Context, t panelTV, row *panelRow) layout.Dimensions {
	pal := currentPal
	name := t.Name
	if name == "" {
		name = t.Model
	}

	row.power.onTap = func() {
		row.power.disabled = true
		u.invalidateAll()
		go func() {
			u.quiet(func() error { return u.ctrl.TogglePower(t.MAC) })
			time.Sleep(300 * time.Millisecond)
			row.power.disabled = false
			u.invalidateAll()
		}()
	}
	row.power.icon = func(gtx layout.Context, size int, col color.NRGBA) layout.Dimensions {
		drawPower(gtx, size, col)
		return layout.Dimensions{Size: image.Point{X: size, Y: size}}
	}
	// The web's .tv.offline .ctl: an offline TV's volume and backlight
	// lines are dimmed and take no input (power and remote stay live).
	offline := !t.Online
	upnp := t.VolumeMode != config.VolumeKeys

	// What the volume line shows. UPnP keeps its own memory of the value
	// (web volCache: read from the TV, or dragged), since the controller
	// doesn't store what an UPnP set sent; keys mode shows the dragged
	// value until its send is over, then the stored one.
	row.mu.Lock()
	cache, held, volDrag := row.volCache, row.volHeld, row.volDrag
	row.mu.Unlock()
	known := t.Volume
	if upnp {
		known = cache
	} else if held {
		known = volDrag
	}
	displayVol := max(0, known)
	if upnp && cache < 0 {
		displayVol = max(0, t.Volume) // the thumb waits where the TV last was
	}
	volLabel := volText(known, t.VolumeMode)
	row.vol.disabled = offline
	row.vol.under = currentPal.surface
	row.vol.onChange = func(v float64) {
		if upnp {
			row.mu.Lock()
			row.volSeq++
			seq := row.volSeq
			row.volCache = int(v)
			row.mu.Unlock()
			u.sendVolumeUpnp(t.MAC, int(v), func() { u.volumeSettled(row, t.MAC, seq) })
		} else {
			row.mu.Lock()
			row.volHeld, row.volDrag = true, int(v)
			row.mu.Unlock()
			u.sendVolumeKeys(t.MAC, int(v), func() {
				row.mu.Lock()
				row.volHeld = false
				row.mu.Unlock()
				u.invalidateAll()
			})
		}
	}
	row.vol.setSliderValue(float64(displayVol))

	var blLabel string
	if t.BacklightOn {
		displayBl, label := u.backlightShown(row, t)
		blLabel = label
		row.bl.max = float64(max(1, t.BacklightMax))
		row.bl.disabled = offline
		row.bl.under = currentPal.surface
		row.bl.setSliderValue(float64(displayBl))
		row.bl.onChange = func(v float64) {
			row.mu.Lock()
			row.blDrag, row.blPhase = int(v), blDebouncing
			row.mu.Unlock()
			u.sendBacklight(t.MAC, int(v), func() {
				row.mu.Lock()
				row.blPhase = blRunning
				row.mu.Unlock()
				u.invalidateAll()
			})
		}
	}

	return tvCard(gtx, &row.rowBox, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			// header: dot + name + power icon
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions { return dot(gtx, t.Online) }),
					gapH(headerGap),
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						return bold(name).with(func(l *label) { l.maxLines = 1 }).lineBox(gtx)
					}),
					layout.Rigid(row.power.layout),
				)
			}),
			gapV(headerGap),
			// volume line: mute icon | slider | value
			layout.Rigid(ctlRow(row.muteCell(u, t.MAC, offline), row.vol.layout, row.valCell(volLabel, offline))),
			// backlight line or setup hint
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if !t.BacklightOn {
					return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
						layout.Rigid(mutedLabel(tr("panel.backlightSetup")).lineBox),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							row.setupLink.text = tr("panel.setup")
							return row.setupLink.layout(gtx)
						}),
					)
				}
				return ctlRow(iconCell(drawSun, offline), row.bl.layout, row.valCell(blLabel, offline))(gtx)
			}),
			gapV(footerGap),
			// footer: status + remote button
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				status := tr("state.off")
				if t.Online {
					status = tr("state.on")
				}
				return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						l := smallLabel(status)
						l.col = pal.muted
						return l.lineBox(gtx)
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						row.remote.Set(tr("panel.remote"))
						row.remote.onTap = func() { u.popRemote(t.MAC) }
						return row.remote.layout(gtx)
					}),
				)
			}),
		)
	})
}

// sendVolumeUpnp rate-limits UPnP volume sets to one per 150 ms per TV,
// like the web panel's throttle: the first value of a burst goes at once,
// the latest one when the interval ends. done runs after a set was sent.
func (u *UI) sendVolumeUpnp(mac string, v int, done func()) {
	volSendMu.Lock()
	if t, ok := volSendTimer[mac]; ok {
		t.Stop()
	}
	// volumeSent takes this lock too, so it runs after Unlock: called
	// inline here it took the lock a second time and froze the panel
	// window for good on the first slider touch.
	if next := volSendLast[mac].Add(150 * time.Millisecond); next.After(time.Now()) {
		volSendTimer[mac] = time.AfterFunc(time.Until(next), func() { u.volumeSent(mac, v, done) })
		volSendMu.Unlock()
		return
	}
	volSendMu.Unlock()
	u.volumeSent(mac, v, done)
}

func (u *UI) volumeSent(mac string, v int, done func()) {
	volSendMu.Lock()
	volSendLast[mac] = time.Now()
	delete(volSendTimer, mac)
	volSendMu.Unlock()
	go func() {
		u.quiet(func() error { return u.ctrl.SetVolume(mac, v) })
		if done != nil {
			done()
		}
	}()
}

// volumeSettled runs once a UPnP set is over. Unless a newer drag has taken
// over, the line then shows what the TV really has — the web panel re-reads
// the volume at its next render — or "?" if the TV doesn't answer.
func (u *UI) volumeSettled(row *panelRow, mac string, seq uint64) {
	v, err := u.ctrl.Volume(mac)
	if err != nil {
		v = volUnreadable
	}
	row.mu.Lock()
	if row.volSeq == seq {
		row.volCache = v
	}
	row.mu.Unlock()
	u.invalidateAll()
}

// sendVolumeKeys debounces keys-mode volume to the final value; done runs
// once that send is over.
func (u *UI) sendVolumeKeys(mac string, v int, done func()) {
	volSendMu.Lock()
	if t, ok := volSendKeysTimer[mac]; ok {
		t.Stop()
	}
	volSendKeysTimer[mac] = time.AfterFunc(300*time.Millisecond, func() {
		volSendMu.Lock()
		delete(volSendKeysTimer, mac)
		volSendMu.Unlock()
		go func() {
			u.quiet(func() error { return u.ctrl.SetVolume(mac, v) })
			if done != nil {
				done()
			}
		}()
	})
	volSendMu.Unlock()
}

// sendBacklight debounces backlight slider drags; queued runs once the
// macro has been handed to the controller.
func (u *UI) sendBacklight(mac string, v int, queued func()) {
	blSendMu.Lock()
	if t, ok := blSendTimer[mac]; ok {
		t.Stop()
	}
	blSendTimer[mac] = time.AfterFunc(300*time.Millisecond, func() {
		blSendMu.Lock()
		delete(blSendTimer, mac)
		blSendMu.Unlock()
		u.quiet(func() error { return u.ctrl.SetBacklight(mac, v, false) })
		if queued != nil {
			queued()
		}
	})
	blSendMu.Unlock()
}

// backlightShown is what the backlight line shows: from the first change
// until the macro is over it is the dragged value, then whatever the TV
// has (web: the range input keeps the dragged value until its next render).
func (u *UI) backlightShown(row *panelRow, t panelTV) (int, string) {
	row.mu.Lock()
	phase, drag := row.blPhase, row.blDrag
	if phase == blRunning && !u.ctrl.BacklightRunning(t.MAC) {
		row.blPhase = blNone
		phase = blNone
	}
	row.mu.Unlock()
	if phase != blNone {
		return drag, strconv.Itoa(drag)
	}
	if t.Backlight < 0 {
		return t.BacklightMax / 2, "?"
	}
	return t.Backlight, strconv.Itoa(t.Backlight)
}

var (
	volSendMu        sync.Mutex
	volSendLast      = map[string]time.Time{}
	volSendTimer     = map[string]*time.Timer{}
	volSendKeysTimer = map[string]*time.Timer{}
	blSendMu         sync.Mutex
	blSendTimer      = map[string]*time.Timer{}
)

// volText is the volume line's value: a number when known, "…" until an
// UPnP TV has answered, "?" when it can't be read (web panel).
func volText(v int, mode string) string {
	if v >= 0 {
		return strconv.Itoa(v)
	}
	if mode == config.VolumeKeys || v == volUnreadable {
		return "?"
	}
	return "…"
}
