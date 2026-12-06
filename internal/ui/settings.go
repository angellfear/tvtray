package ui

import (
	"image"
	"strconv"
	"strings"

	"gioui.org/app"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/unit"
	"gioui.org/widget"

	"tvtray/internal/config"
	"tvtray/internal/i18n"
	"tvtray/internal/platform"
)

// settingsState is the live widget state of the settings window.
type settingsState struct {
	u *UI

	// list keeps the scroll offset of the settings page; it must live as
	// long as the window: layout.List stores its position inside the struct,
	// so a fresh List every frame would reset the scroll each time.
	list layout.List
	sb   widget.Scrollbar

	// popovers share one host, like the single openPopover of the web UI
	host popupHost

	// placed: the window has been put in the middle of the screen; win is
	// its native handle as far as it is known.
	placed bool
	win    earlyWindow

	// scan
	scanBtn    *button
	scanning   bool
	scanItems  []ScanItem
	scanStatus string
	addBtns    map[string]*button

	tvs      map[string]*settingsTV
	tvsOrder []string

	// general
	offDelay  *entry
	wake      *entry
	langSel   *selectBox
	autostart bool
	saveGen   func()

	// dropdown popover state
	selOptions []string
	selValues  []string
	selTitles  []string
	selChanged func(string)
	selClks    []widget.Clickable

	// dialog state
	dialog string // "", "removeTV:<mac>", "uninstall", "sync:<mac>"
	dlgTV  string
	prompt *entry

	// card/popover background painters (boxPainter: painted before content)
	scanBox, genBox, dialogBox, selPopBox boxPainter
	// dialog + general buttons are persistent: gio routes input by widget
	// identity, a per-frame widget never receives its events
	dlgCancel    *button
	dlgOk        *button
	ghLink       *accentLink
	uninstallBtn *button
	quitBtn      *button
	cbAutostart  *checkbox
}

// settingsTV is one TV card's widget state.
type settingsTV struct {
	win *settingsState
	mac string
	tv  config.TV // working copy, pushed to the store by save()

	nameEd       *entry
	volSel       *selectBox
	linkPower    bool
	showInPanel  bool
	detailsOpen  bool
	detailsClick widget.Clickable

	// persistent buttons/checkboxes (created once in newSettingsTV): gio
	// routes input by widget identity, a per-frame widget never receives
	// its events; texts and callbacks are refreshed on every frame
	removeBtn                     *button
	cbLinkPower, cbShowInPanel    *checkbox
	cbBlEnabled, cbBlByTime       *checkbox
	applyBtn, updateBtn           *button
	testOpen, testLeft, testRight *button
	testClose, testSync           *button
	addTimeBtn                    *button
	delBtns                       []*button

	blEnabled, blByTime bool
	openKeys, closeKeys *keySeq
	blMax, navDelay     *entry
	stepDelay, blCur    *entry

	presets      []PresetInfo
	presetSel    *selectBox
	presetStatus string
	updating     bool
	// selLang is the UI language the select titles were rendered in; when it
	// changes the titles are re-derived (widgets are persistent, so their
	// texts must be refreshed instead of recreated).
	selLang string

	schedule []schedRow

	tvBox boxPainter
	save  func()
}

type schedRow struct {
	time  *entry
	value *entry
}

// popSettings shows the settings window (recreated per open like the web
// page that reloaded its state).
func (u *UI) popSettings() {
	u.mu.Lock()
	old := u.setW
	u.setW = nil
	u.mu.Unlock()
	closeWindow(old)

	w := new(app.Window)
	u.registerSettings(w)
	w.Option(app.Title(tr("set.title")),
		app.Size(unit.Dp(760), unit.Dp(700)),
		app.MinSize(unit.Dp(600), unit.Dp(400)))

	st := u.newSettingsState()

	u.runWindow(w, nil, func(h uintptr) {
		u.mu.Lock()
		u.setHWND = h
		u.mu.Unlock()
		st.win.viewEvent(h, st.place)
	}, nil, func(gtx layout.Context) (int, int) {
		u.drawSettings(gtx, st)
		st.host.overlay(gtx)
		// In the first frame the window is still hidden: it opens centered,
		// never where Windows had created it. (Size is the user's to change.)
		if !st.placed {
			st.win.run(w, st.place)
		}
		return 0, 0
	})
}

// place puts the settings window in the middle of the screen, at the size it
// has. Runs on the window's own thread: Win32 calls send messages to it.
func (st *settingsState) place(hwnd uintptr) {
	sizeAndPlace(hwnd, 0, 0, screenCenter)
	st.placed = true
}

// newSettingsState initializes the widget state from the store.
func (u *UI) newSettingsState() *settingsState {
	cfg := u.store.Get()
	st := &settingsState{
		u:        u,
		tvs:      map[string]*settingsTV{},
		offDelay: newEntry("", 90),
		wake:     newEntry("", 90),
		addBtns:  map[string]*button{},
	}
	st.dlgCancel = newButton("", func() { st.host.close() })
	st.dlgOk = newPrimaryButton("", nil)
	st.ghLink = newAccentLink("GitHub", u.OpenRepo)
	st.uninstallBtn = newDangerButton("", func() {
		st.dialog = "uninstall"
		st.openPopover(st.dialogPop)
	})
	st.quitBtn = newButton("", func() { u.Quit() })
	st.cbAutostart = newCheckbox(&st.autostart, "", func(bool) { st.saveGen() })
	st.offDelay.Editor.Filter = "0123456789"
	st.offDelay.SetText(strconv.Itoa(cfg.OffDelaySec))
	st.wake.Editor.Filter = "0123456789"
	st.wake.SetText(strconv.Itoa(cfg.WakeTimeoutSec))
	st.autostart = cfg.Autostart
	st.scanBtn = newPrimaryButton(tr("set.scan"), func() { u.runScan(st) })

	st.saveGen = debounceGo(u.log, 400, func() {
		u.SaveGeneral(parseNum(st.offDelay.Text()), parseNum(st.wake.Text()),
			st.autostart, selectedCode(st.langSel, st.selValues, st.selTitles))
	})

	for _, tv := range cfg.TVs {
		s := u.newSettingsTV(*tv)
		s.win = st
		st.tvs[tv.MAC] = s
		st.tvsOrder = append(st.tvsOrder, tv.MAC)
		for _, ks := range []*keySeq{s.openKeys, s.closeKeys} {
			ks.openPop = st.openPopover
			ks.closePop = func() { st.host.close() }
		}
	}
	return st
}

// selectedCode maps a select title back to its value.
func selectedCode(sel *selectBox, values, titles []string) string {
	for i, t := range titles {
		if sel.selected == t && i < len(values) {
			return values[i]
		}
	}
	return ""
}

// syncTVs adds card states for new TVs and drops removed ones (add via scan,
// preset apply, removal elsewhere).
func (st *settingsState) syncTVs() {
	cfg := st.u.store.Get()
	seen := map[string]bool{}
	for _, tv := range cfg.TVs {
		seen[tv.MAC] = true
		if _, ok := st.tvs[tv.MAC]; !ok {
			s := st.u.newSettingsTV(*tv)
			s.win = st
			st.tvs[tv.MAC] = s
			st.tvsOrder = append(st.tvsOrder, tv.MAC)
			for _, ks := range []*keySeq{s.openKeys, s.closeKeys} {
				ks.openPop = st.openPopover
				ks.closePop = func() { st.host.close() }
			}
		}
	}
	out := st.tvsOrder[:0]
	for _, mac := range st.tvsOrder {
		if seen[mac] {
			out = append(out, mac)
		} else {
			delete(st.tvs, mac)
		}
	}
	st.tvsOrder = out
}

// newSettingsTV creates the card state for one TV.
func (u *UI) newSettingsTV(t config.TV) *settingsTV {
	s := &settingsTV{mac: t.MAC, tv: cloneTV(&t)}
	s.nameEd = newEntry("", 0)
	s.nameEd.SetText(s.tv.Name)
	s.linkPower = s.tv.LinkPower
	s.showInPanel = s.tv.ShowInPanel
	s.blEnabled = s.tv.Backlight.Enabled
	s.blByTime = s.tv.Backlight.ByTime

	volTitle := tr("set.volUpnp")
	if s.tv.VolumeMode == config.VolumeKeys {
		volTitle = tr("set.volKeys")
	}
	s.volSel = newSelect(nil, volTitle, nil)

	s.openKeys = newKeySeq(t.MAC,
		func() []config.Step { return s.tv.Backlight.OpenKeys },
		func(steps []config.Step) { s.tv.Backlight.OpenKeys = steps; s.save() },
		nil)
	s.closeKeys = newKeySeq(t.MAC,
		func() []config.Step { return s.tv.Backlight.CloseKeys },
		func(steps []config.Step) { s.tv.Backlight.CloseKeys = steps; s.save() },
		nil)
	// live editing: picker taps send the key to the TV right away
	sendLive := func(key string) {
		go func() {
			if err := u.Key(t.MAC, key); err != nil {
				u.log.Warn("live key failed", "tv", t.Name, "key", key, "err", err)
			}
		}()
	}
	s.openKeys.send = sendLive
	s.closeKeys.send = sendLive

	s.blMax = numEntry(s.tv.Backlight.Max)
	s.navDelay = numEntry(s.tv.Backlight.NavDelayMs)
	s.stepDelay = numEntry(s.tv.Backlight.StepDelayMs)
	s.blCur = numEntry(s.tv.Backlight.Current)

	s.presets = u.Presets(t.MAC)
	s.presetSel = newSelect(nil, s.presetMatchTitle(), nil)
	s.selLang = i18n.Get()

	for _, it := range s.tv.Backlight.Schedule {
		r := schedRow{time: newEntry("", 70), value: numEntry(it.Value)}
		r.time.SetText(it.Time)
		s.schedule = append(s.schedule, r)
	}

	// persistent gesture widgets (texts/callbacks refresh each frame)
	s.removeBtn = newDangerButton("", func() {
		if s.win == nil {
			return
		}
		s.win.dialog = "removeTV"
		s.win.dlgTV = s.mac
		s.win.openPopover(s.win.dialogPop)
	})
	s.cbLinkPower = newCheckbox(&s.linkPower, "", func(bool) { s.save() })
	s.cbShowInPanel = newCheckbox(&s.showInPanel, "", func(bool) { s.save() })
	s.cbBlEnabled = newCheckbox(&s.blEnabled, "", func(bool) { s.save() })
	s.cbBlByTime = newCheckbox(&s.blByTime, "", func(bool) { s.save() })
	s.applyBtn = newButton("", func() {
		if id := s.presetID(); id != "" {
			if err := u.ApplyPreset(s.mac, id); err == nil {
				s.presetStatus = tr("bl.applied")
				u.reloadSettingsTV(s)
			}
		}
		u.invalidateAll()
	})
	s.updateBtn = newButton("", func() {
		s.updating = true
		u.invalidateAll()
		go func() {
			if n, err := u.UpdatePresets(); err == nil {
				s.presetStatus = i18n.T("bl.downloaded", n)
			}
			s.updating = false
			u.invalidateAll()
		}()
	})
	s.testOpen = newButton("", func() { go func() { _ = u.TestKeys(s.mac, testKeysText(s.tv.Backlight.OpenKeys)) }() })
	s.testLeft = newButton("", func() { go func() { _ = u.TestKeys(s.mac, "KEY_LEFT") }() })
	s.testRight = newButton("", func() { go func() { _ = u.TestKeys(s.mac, "KEY_RIGHT") }() })
	s.testClose = newButton("", func() { go func() { _ = u.TestKeys(s.mac, testKeysText(s.tv.Backlight.CloseKeys)) }() })
	s.testSync = newButton("", func() {
		if s.win != nil {
			s.win.openDialog(s.mac, "sync")
		}
	})
	s.addTimeBtn = newButton("", func() {
		r := schedRow{time: newEntry("", 70), value: numEntry(max(0, s.tv.Backlight.Max/3))}
		r.time.SetText("22:00")
		s.schedule = append(s.schedule, r)
		s.save()
		u.invalidateAll()
	})

	s.save = debounceGo(u.log, 300, func() { u.saveSettingsTV(s) })
	return s
}

// presetMatchTitle returns the preselected matching preset title.
func (s *settingsTV) presetMatchTitle() string {
	for _, p := range s.presets {
		if p.Match {
			return presetTitle(p, s.tv.Model)
		}
	}
	if len(s.presets) == 0 {
		return tr("bl.none")
	}
	return tr("bl.choose")
}

func numEntry(v int) *entry {
	e := newEntry("", 70)
	e.Editor.Filter = "-0123456789"
	e.SetText(strconv.Itoa(v))
	return e
}

// saveSettingsTV pushes the working copy to the store.
func (u *UI) saveSettingsTV(s *settingsTV) {
	s.tv.Name = s.nameEd.Text()
	s.tv.LinkPower = s.linkPower
	s.tv.ShowInPanel = s.showInPanel
	if s.volSel.selected == tr("set.volKeys") {
		s.tv.VolumeMode = config.VolumeKeys
	} else {
		s.tv.VolumeMode = config.VolumeUPnP
	}
	s.tv.Backlight.Enabled = s.blEnabled
	s.tv.Backlight.ByTime = s.blByTime
	s.tv.Backlight.Max = max(1, parseNum(s.blMax.Text()))
	s.tv.Backlight.NavDelayMs = parseNum(s.navDelay.Text())
	s.tv.Backlight.StepDelayMs = parseNum(s.stepDelay.Text())
	s.tv.Backlight.Schedule = nil
	for _, r := range s.schedule {
		if tt := r.time.Text(); len(tt) >= 4 {
			s.tv.Backlight.Schedule = append(s.tv.Backlight.Schedule,
				config.ScheduleItem{Time: tt, Value: max(0, parseNum(r.value.Text()))})
		}
	}
	if err := u.SaveTV(s.tv); err != nil {
		u.log.Warn("save tv", "err", err)
	}
}

// cursorWindowPos is the current cursor in settings-window coordinates
// (popovers anchor here; the pointer Press is grabbed by the clicked
// widget, so gio filters cannot see it).
func (st *settingsState) cursorWindowPos() image.Point {
	x, y := platform.CursorPos()
	st.u.mu.Lock()
	hwnd := st.u.setHWND
	st.u.mu.Unlock()
	if hwnd != 0 {
		// the gio frame spans the client area; the outer rect would add the
		// title bar and borders (~54px) and drop every popover too low
		if wx, wy := platform.HWNDClientOrigin(hwnd); wx != 0 || wy != 0 {
			return image.Point{X: x - wx, Y: y - wy}
		}
	}
	return image.Point{X: 8, Y: 8}
}

// openPopover anchors a popover near the last press position.
func (st *settingsState) openPopover(draw func(gtx layout.Context) layout.Dimensions) {
	c := st.cursorWindowPos()
	st.host.openAt(image.Point{X: max(8, c.X-8), Y: c.Y + 8}, draw)
}

// runScan runs the network scan asynchronously and stores the results.
func (u *UI) runScan(st *settingsState) {
	if st.scanning {
		return
	}
	st.scanning = true
	st.scanStatus = tr("set.scanning")
	st.scanItems = nil
	u.invalidateAll()
	go func() {
		items := u.Scan()
		st.scanning = false
		st.scanItems = items
		if len(items) == 0 {
			st.scanStatus = tr("set.notFound")
		} else {
			st.scanStatus = i18n.T("set.found", len(items))
		}
		u.invalidateAll()
	}()
}

// ---- draw ---------------------------------------------------------------------

func (u *UI) drawSettings(gtx layout.Context, st *settingsState) {
	fill(gtx, currentPal.bg)
	st.syncTVs()
	if st.langSel == nil {
		titles := []string{tr("gen.system")}
		values := []string{""}
		for _, code := range i18n.Languages {
			titles = append(titles, langName(code))
			values = append(values, code)
		}
		cur := u.store.Get().Language
		sel := tr("gen.system")
		for i, v := range values {
			if v != "" && v == cur {
				sel = titles[i]
			}
		}
		st.selTitles, st.selValues = titles, values
		st.langSel = newSelect(titles, sel, nil)
		st.langSel.openFn = func(sel *selectBox) {
			st.openSelect(sel, titles, func(title string) {
				sel.selected = title
				st.saveGen()
			})
		}
	}

	items := len(st.tvsOrder) + 4
	st.list.Axis = layout.Vertical
	dims := st.list.Layout(gtx, items, func(gtx layout.Context, i int) layout.Dimensions {
		switch {
		case i == 0:
			return sectionTitle(gtx, tr("set.tvs"))
		case i == 1:
			return st.scanCard(gtx)
		case i == items-2:
			return sectionTitle(gtx, tr("gen.title"))
		case i == items-1:
			return st.generalCard(gtx)
		default:
			s := st.tvs[st.tvsOrder[i-2]]
			if s == nil {
				return layout.Dimensions{}
			}
			return layout.Inset{Left: unit.Dp(20), Right: unit.Dp(20)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return u.tvCard(gtx, st, s)
			})
		}
	})
	st.scrollbar(gtx, dims, items)
}

// scrollbar paints a thin vertical scrollbar over the right edge of the list
// viewport and applies track clicks and thumb drags to the list.
func (st *settingsState) scrollbar(gtx layout.Context, dims layout.Dimensions, items int) {
	pos := st.list.Position
	if pos.Length <= 0 || float32(dims.Size.Y) >= float32(pos.Length) {
		return // everything visible — nothing to scroll
	}
	n := float32(max(1, items))
	// gio's Scrollbar normalizes track clicks itself; feed it the viewport
	// fraction (item-accurate approximation of the variable-height page).
	st.sb.Update(gtx, layout.Vertical, float32(pos.First)/n, float32(pos.First+1)/n)
	if d := st.sb.ScrollDistance(); d != 0 {
		st.list.ScrollBy(d * float32(n))
	}
	trackW := gtx.Dp(unit.Dp(8))
	r := image.Rectangle{
		Min: image.Point{X: gtx.Constraints.Max.X - trackW, Y: 0},
		Max: image.Point{X: gtx.Constraints.Max.X, Y: dims.Size.Y},
	}
	// thumb geometry from the pixel position (approximate but smooth)
	total := float32(pos.Length)
	avg := total / float32(max(1, items))
	scrolled := float32(pos.First)*avg + float32(pos.Offset)
	start := scrolled / total
	end := (scrolled + float32(dims.Size.Y)) / total
	thumbY0 := int(start * float32(dims.Size.Y))
	thumbY1 := int(end * float32(dims.Size.Y))
	if thumbY1-thumbY0 < trackW {
		thumbY1 = thumbY0 + trackW
	}
	// areas: track + thumb indicator + drag
	stk := clip.Rect(r).Push(gtx.Ops)
	st.sb.AddTrack(gtx.Ops)
	st.sb.AddDrag(gtx.Ops)
	stk.Pop()
	tstk := clip.Rect(image.Rectangle{Min: image.Point{X: r.Min.X, Y: thumbY0}, Max: image.Point{X: r.Max.X, Y: thumbY1}}).Push(gtx.Ops)
	st.sb.AddIndicator(gtx.Ops)
	tstk.Pop()
	col := currentPal.border
	if st.sb.Dragging() || st.sb.IndicatorHovered() || st.sb.TrackHovered() {
		col = currentPal.muted
	}
	tst := op.Offset(image.Point{X: r.Min.X, Y: thumbY0}).Push(gtx.Ops)
	fillRR(gtx, image.Point{X: trackW, Y: thumbY1 - thumbY0}, 4, col)
	tst.Pop()
}

func langName(code string) string {
	switch code {
	case "ru":
		return "Русский"
	case "en":
		return "English"
	case "de":
		return "Deutsch"
	}
	return code
}

// sectionTitle is the h2 of the web page.
func sectionTitle(gtx layout.Context, text string) layout.Dimensions {
	return layout.Inset{Top: unit.Dp(22), Bottom: unit.Dp(10), Left: unit.Dp(20), Right: unit.Dp(20)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		l := bold(text)
		l.size = 16
		return l.layout(gtx)
	})
}

// scanCard renders the scan button, hint and the results table.
func (st *settingsState) scanCard(gtx layout.Context) layout.Dimensions {
	return layout.Inset{Left: unit.Dp(20), Right: unit.Dp(20)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return card(gtx, &st.scanBox, func(gtx layout.Context) layout.Dimensions {
			st.scanBtn.disabled = st.scanning
			kids := []interface{}{}
			_ = kids
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
						layout.Rigid(st.scanBtn.layout),
						gapH(10),
						layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
							return mutedLabel(st.scanStatus).layout(gtx)
						}),
					)
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return st.scanTable(gtx)
				}),
			)
		})
	})
}

// scanTable renders the found TVs as rows with Add buttons.
func (st *settingsState) scanTable(gtx layout.Context) layout.Dimensions {
	if len(st.scanItems) == 0 {
		return layout.Dimensions{}
	}
	header := st.tableRow([]string{tr("set.col.name"), tr("set.col.model"), "IP", "MAC", tr("set.col.net"), ""}, nil)
	kids := []layout.FlexChild{
		layout.Rigid(header),
	}
	for i := range st.scanItems {
		i := i
		kids = append(kids, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return st.scanRow(gtx, i)
		}), gapV(4))
	}
	return layout.Inset{Top: unit.Dp(10)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, kids...)
	})
}

// tableRow draws one row of the scan table (six fixed columns); act is the
// trailing cell for the Add button / "added" label.
func (st *settingsState) tableRow(cells []string, act layout.Widget) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		widths := []int{150, 120, 100, 130, 60}
		col := currentPal.text
		if act == nil {
			col = currentPal.muted
		}
		kids := []layout.FlexChild{}
		for i, c := range cells {
			i, c := i, c
			kids = append(kids, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				w := 60
				if i < len(widths) {
					w = widths[i]
				}
				gtx.Constraints.Min.X = gtx.Dp(unit.Dp(w))
				gtx.Constraints.Max.X = gtx.Dp(unit.Dp(w))
				l := label{text: c, size: 12, col: col, maxLines: 1}
				if i == 3 {
					l.mono = true
				}
				return layout.Inset{Right: unit.Dp(8)}.Layout(gtx, l.layout)
			}))
		}
		if act != nil {
			kids = append(kids, layout.Rigid(act))
		}
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx, kids...)
	}
}

func (st *settingsState) scanRow(gtx layout.Context, i int) layout.Dimensions {
	f := st.scanItems[i]
	net := tr("set.cable")
	if f.Net == "wireless" {
		net = "Wi-Fi"
	}
	var act layout.Widget
	if f.Added {
		act = func(gtx layout.Context) layout.Dimensions {
			return mutedLabel(tr("set.added")).layout(gtx)
		}
	} else {
		b := st.addBtns[f.MAC]
		if b == nil {
			b = newButton(tr("set.add"), func() {
				item := f
				go func() {
					if err := st.u.AddTV(item); err == nil {
						for j := range st.scanItems {
							if st.scanItems[j].MAC == item.MAC {
								st.scanItems[j].Added = true
							}
						}
						st.u.invalidateAll()
					}
				}()
			})
			st.addBtns[f.MAC] = b
		}
		act = b.layout
	}
	row := st.tableRow([]string{f.Name, f.Model, f.IP, f.MAC, net}, act)
	return row(gtx)
}

// tvCard renders one TV card: header, meta, form and the backlight details.
func (u *UI) tvCard(gtx layout.Context, st *settingsState, s *settingsTV) layout.Dimensions {
	// re-derive localized select titles when the language changed
	if lang := i18n.Get(); s.selLang != lang {
		s.selLang = lang
		if s.tv.VolumeMode == config.VolumeKeys {
			s.volSel.selected = tr("set.volKeys")
		} else {
			s.volSel.selected = tr("set.volUpnp")
		}
		s.presetSel.selected = s.presetMatchTitle()
	}
	// tracked values refresh without disturbing edited inputs
	if t, ok := u.store.TV(s.mac); ok {
		if cur := t.Backlight.Current; cur != s.tv.Backlight.Current && !gtx.Focused(&s.blCur.Editor) {
			s.tv.Backlight.Current = cur
			s.blCur.SetText(strconv.Itoa(cur))
		}
	}
	online := u.ctrl.Online(s.mac)

	if s.volSel.openFn == nil {
		s.volSel.openFn = func(sel *selectBox) {
			st.openSelect(sel, []string{tr("set.volUpnp"), tr("set.volKeys")}, func(title string) {
				sel.selected = title
				s.save()
				u.invalidateAll()
			})
		}
	}
	if s.presetSel.openFn == nil {
		s.presetSel.openFn = func(sel *selectBox) {
			titles := []string{tr("bl.choose")}
			if len(s.presets) == 0 {
				titles = []string{tr("bl.none")}
			}
			for _, p := range s.presets {
				titles = append(titles, presetTitle(p, s.tv.Model))
			}
			st.openSelect(sel, titles, func(title string) { sel.selected = title })
		}
	}

	return card(gtx, &s.tvBox, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			// header: dot + name + remove
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				s.removeBtn.Set(tr("set.remove"))
				return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions { return dot(gtx, online) }),
					gapH(10),
					layout.Flexed(1, s.nameEd.layout),
					layout.Rigid(s.removeBtn.layout),
				)
			}),
			gapV(4),
			// meta line
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Left: unit.Dp(19), Bottom: unit.Dp(12)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return mutedLabel(s.tv.Model + " · IP " + s.tv.IP + " · MAC " + s.tv.MAC).layout(gtx)
				})
			}),
			// form
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(formRow(tr("set.power"), false, func(gtx layout.Context) layout.Dimensions {
						s.cbLinkPower.text = tr("set.linkPower")
						return s.cbLinkPower.layout(gtx)
					})),
					gapV(8),
					layout.Rigid(formRow(tr("set.panel"), false, func(gtx layout.Context) layout.Dimensions {
						s.cbShowInPanel.text = tr("set.showInPanel")
						return s.cbShowInPanel.layout(gtx)
					})),
					gapV(8),
					layout.Rigid(formRow(tr("set.volume"), false, s.volSel.layout)),
				)
			}),
			gapV(10),
			// details: backlight
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if s.detailsClick.Clicked(gtx) {
					s.detailsOpen = !s.detailsOpen
				}
				return s.detailsClick.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							drawTriangle(gtx, gtx.Dp(unit.Dp(6)), gtx.Dp(unit.Dp(8)), gtx.Dp(unit.Dp(5)), currentPal.text, s.detailsOpen)
							return layout.Dimensions{Size: image.Point{X: gtx.Dp(unit.Dp(14)), Y: gtx.Dp(unit.Dp(16))}}
						}),
						gapH(6),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return bold(tr("bl.title")).layout(gtx)
						}),
					)
				})
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if !s.detailsOpen {
					return layout.Dimensions{}
				}
				return u.backlightForm(gtx, s)
			}),
		)
	})
}

func presetTitle(p PresetInfo, model string) string {
	name := p.Name
	if p.Match {
		name += "  " + i18n.T("bl.forModel", model)
	}
	return name
}

// backlightForm is the details content: presets, macro editors, numbers,
// test buttons and the schedule editor.
func (u *UI) backlightForm(gtx layout.Context, s *settingsTV) layout.Dimensions {
	return layout.Inset{Top: unit.Dp(10), Left: unit.Dp(19)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return mutedLabel(i18n.T("bl.help")).layout(gtx)
			}),
			gapV(10),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(formRow(tr("bl.preset"), false, u.presetRow(s))),
					gapV(8),
					layout.Rigid(formRow(tr("bl.enable"), false, func(gtx layout.Context) layout.Dimensions {
						s.cbBlEnabled.text = tr("bl.showSlider")
						return s.cbBlEnabled.layout(gtx)
					})),
					gapV(8),
					layout.Rigid(formRow(tr("bl.byTime"), false, func(gtx layout.Context) layout.Dimensions {
						s.cbBlByTime.text = tr("bl.byTimeLabel")
						return s.cbBlByTime.layout(gtx)
					})),
					gapV(8),
					layout.Rigid(formRow(tr("bl.open"), false, s.openKeys.layout)),
					gapV(8),
					layout.Rigid(formRow(tr("bl.close"), false, s.closeKeys.layout)),
					gapV(8),
					layout.Rigid(formRow(tr("bl.max"), false, s.blMax.layout)),
					gapV(8),
					layout.Rigid(formRow(tr("bl.navDelay"), false, withHelp(s.navDelay.layout, tr("bl.pauseHelp")))),
					gapV(8),
					layout.Rigid(formRow(tr("bl.stepDelay"), false, s.stepDelay.layout)),
					gapV(8),
					layout.Rigid(formRow(tr("bl.current"), false, withHelp(s.blCur.layout, tr("bl.currentHelp")))),
					gapV(8),
					layout.Rigid(formRow(tr("bl.check"), false, u.testRow(s))),
					gapV(8),
					layout.Rigid(formRow(tr("bl.schedule"), false, s.scheduleEditor(u))),
					gapV(4),
					layout.Rigid(formRow("", false, mutedLabel(i18n.T("bl.scheduleHelp")).layout)),
				)
			}),
		)
	})
}

// presetRow is the preset select + apply + update buttons. The select grows
// (web: class "grow") and shrinks under narrow columns; the buttons always
// keep their full size. The status line sits under the row like the web's
// wrapping help span.
func (u *UI) presetRow(s *settingsTV) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		s.applyBtn.Set(tr("bl.apply"))
		s.applyBtn.disabled = s.updating
		s.updateBtn.Set(tr("bl.update"))
		s.updateBtn.disabled = s.updating
		kids := []layout.FlexChild{
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
					layout.Flexed(1, s.presetSel.layout),
					gapH(8),
					layout.Rigid(s.applyBtn.layout),
					gapH(8),
					layout.Rigid(s.updateBtn.layout),
				)
			}),
		}
		if s.presetStatus != "" {
			kids = append(kids, gapV(4), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return mutedLabel(s.presetStatus).with(func(l *label) { l.maxLines = 1 }).layout(gtx)
			}))
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, kids...)
	}
}

func (s *settingsTV) presetID() string {
	for _, p := range s.presets {
		if presetTitle(p, s.tv.Model) == s.presetSel.selected {
			return p.ID
		}
	}
	return ""
}

// reloadSettingsTV re-reads the working copy and presets after apply.
func (u *UI) reloadSettingsTV(s *settingsTV) {
	t, ok := u.store.TV(s.mac)
	if !ok {
		return
	}
	cur := s.tv.Backlight.Current
	s.tv = cloneTV(&t)
	s.tv.Backlight.Current = cur
	s.presets = u.Presets(s.mac)
	s.presetSel.selected = s.presetMatchTitle()
}

// testKeysText renders steps for TestKeys ("KEY,KEY:pause,..." like keyseq.js).
func testKeysText(steps []config.Step) string {
	out := ""
	for _, st2 := range steps {
		if out != "" {
			out += ","
		}
		if st2.Pause > 0 {
			out += st2.Key + ":" + strconv.Itoa(st2.Pause)
		} else {
			out += st2.Key
		}
	}
	return out
}

// testRow is the Проверить buttons: test open, ◀, ▶, test close, sync.
// Wrapped like the web's flex row: five buttons don't always fit one line.
func (u *UI) testRow(s *settingsTV) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		s.testOpen.Set(tr("bl.testOpen"))
		s.testLeft.Set("◀")
		s.testRight.Set("▶")
		s.testClose.Set(tr("bl.testClose"))
		s.testSync.Set(tr("bl.sync"))
		return wrapRow(8, []layout.Widget{
			s.testOpen.layout, s.testLeft.layout, s.testRight.layout,
			s.testClose.layout, s.testSync.layout,
		})(gtx)
	}
}

// delBtn returns the persistent × button for schedule row i, extending the
// slice as rows are added (buttons stay bound by position; the callback is
// refreshed each frame).
func (s *settingsTV) delBtn(i int) *button {
	for len(s.delBtns) <= i {
		s.delBtns = append(s.delBtns, newDangerButton("×", nil))
	}
	return s.delBtns[i]
}

// scheduleEditor is the "time → level" rows with add/remove.
func (s *settingsTV) scheduleEditor(u *UI) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		kids := []layout.FlexChild{}
		for i := range s.schedule {
			i := i
			kids = append(kids, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				del := s.delBtn(i)
				del.onTap = func() {
					s.schedule = append(s.schedule[:i], s.schedule[i+1:]...)
					s.save()
					u.invalidateAll()
				}
				return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(s.schedule[i].time.layout),
					gapH(8),
					layout.Rigid(s.schedule[i].value.layout),
					gapH(8),
					layout.Rigid(del.layout),
				)
			}), gapV(6))
		}
		kids = append(kids, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			s.addTimeBtn.Set(tr("bl.addTime"))
			return s.addTimeBtn.layout(gtx)
		}))
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, kids...)
	}
}

// withHelp lays out a widget with a muted help text after it.
func withHelp(w layout.Widget, help string) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(w),
			gapH(8),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return mutedLabel(help).layout(gtx)
			}),
		)
	}
}

// ---- general card --------------------------------------------------------------

func (st *settingsState) generalCard(gtx layout.Context) layout.Dimensions {
	u := st.u
	return layout.Inset{Left: unit.Dp(20), Right: unit.Dp(20), Bottom: unit.Dp(40)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return card(gtx, &st.genBox, func(gtx layout.Context) layout.Dimensions {
			versionRow := func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return smallLabel(u.version).layout(gtx)
					}),
					gapH(6),
					layout.Rigid(st.ghLink.layout),
				)
			}
			iniRow := func(gtx layout.Context) layout.Dimensions {
				l := smallLabel(u.store.Path())
				l.mono = true
				l.maxLines = 1
				return l.layout(gtx)
			}
			actionsRow := func(gtx layout.Context) layout.Dimensions {
				st.uninstallBtn.Set(tr("gen.uninstall"))
				st.quitBtn.Set(tr("gen.quit"))
				return layout.Flex{}.Layout(gtx,
					layout.Rigid(st.uninstallBtn.layout), gapH(8), layout.Rigid(st.quitBtn.layout))
			}
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(formRow(tr("gen.language"), false, st.langSel.layout)),
				gapV(8),
				layout.Rigid(formRow(tr("gen.offDelay"), false, withHelp(st.offDelay.layout, tr("gen.offDelayHelp")))),
				gapV(8),
				layout.Rigid(formRow(tr("gen.wake"), false, withHelp(st.wake.layout, tr("gen.wakeHelp")))),
				gapV(8),
				layout.Rigid(formRow(tr("gen.autostart"), false, func(gtx layout.Context) layout.Dimensions {
					st.cbAutostart.text = tr("gen.autostartLabel")
					return st.cbAutostart.layout(gtx)
				})),
				gapV(8),
				layout.Rigid(formRow(tr("gen.version"), false, versionRow)),
				gapV(8),
				layout.Rigid(formRow(tr("gen.ini"), false, iniRow)),
				gapV(8),
				layout.Rigid(formRow("", false, actionsRow)),
			)
		})
	})
}

// ---- popovers & dialogs ----------------------------------------------------------

// openSelect shows the dropdown options popover for a selectBox.
func (st *settingsState) openSelect(sel *selectBox, options []string, changed func(string)) {
	st.selOptions = options
	st.selChanged = changed
	if len(st.selClks) != len(options) {
		st.selClks = make([]widget.Clickable, len(options))
	}
	c := st.cursorWindowPos()
	st.host.openAt(image.Point{X: max(8, c.X-8), Y: c.Y + 8}, st.selectPop)
}

// selectPop draws the dropdown option list.
func (st *settingsState) selectPop(gtx layout.Context) layout.Dimensions {
	w := gtx.Dp(unit.Dp(240))
	var rows []layout.FlexChild
	for i, opt := range st.selOptions {
		i, opt := i, opt
		rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			c := &st.selClks[i]
			if c.Clicked(gtx) {
				st.selChanged(opt)
				st.host.close()
			}
			return c.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				l := makeLabel(opt)
				l.size = 13
				l.maxLines = 1
				gtx.Constraints.Max.X = w - gtx.Dp(unit.Dp(20))
				gtx.Constraints.Min.X = 0
				m := op.Record(gtx.Ops)
				dims := layout.Inset{Top: unit.Dp(6), Bottom: unit.Dp(6), Left: unit.Dp(10)}.Layout(gtx, l.layout)
				m.Stop()
				rowW := w
				rowH := max(dims.Size.Y, gtx.Dp(unit.Dp(28)))
				bg := currentPal.surface
				if c.Hovered() {
					bg = mix(bg, currentPal.text, 0.06)
				}
				fillRR(gtx, image.Point{X: rowW, Y: rowH}, 4, bg)
				layout.Inset{Top: unit.Dp(6), Bottom: unit.Dp(6), Left: unit.Dp(10)}.Layout(gtx, l.layout)
				return layout.Dimensions{Size: image.Point{X: rowW, Y: rowH}}
			})
		}))
	}
	// background first (options carry text: no macro replay, see boxPainter)
	h := st.selPopBox.h
	if h <= 0 {
		h = gtx.Dp(unit.Dp(140))
	}
	st.selPopBox.paint(gtx, w, h, 8, currentPal.surface, currentPal.border)
	inner := layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
	st.selPopBox.update(image.Point{X: w, Y: inner.Size.Y})
	return inner
}

// dialogPop renders the confirm/prompt dialog (anchored near the cursor).
// One persistent button pair is reconfigured per frame for every dialog kind.
func (st *settingsState) dialogPop(gtx layout.Context) layout.Dimensions {
	return popoverCard(gtx, &st.dialogBox, func(gtx layout.Context) layout.Dimensions {
		cancel := st.dlgCancel
		cancel.Set(tr("gen.cancel"))
		cancel.onTap = func() { st.host.close() }
		ok := st.dlgOk
		switch {
		case strings.HasPrefix(st.dialog, "removeTV"):
			name := ""
			if s := st.tvs[st.dlgTV]; s != nil {
				name = s.nameEd.Text()
			}
			msg := i18n.T("set.removeConfirm", name)
			ok.kind = btnDanger
			ok.Set(tr("set.remove"))
			ok.onTap = func() {
				st.host.close()
				u := st.u
				mac := st.dlgTV
				go func() {
					_ = u.RemoveTV(mac)
					u.invalidateAll()
				}()
			}
			return dialogBody(gtx, msg, cancel, ok)
		case st.dialog == "uninstall":
			ok.kind = btnDanger
			ok.Set(tr("gen.uninstall"))
			ok.onTap = func() {
				st.host.close()
				go func() { _ = st.u.Uninstall() }()
			}
			return dialogBody(gtx, tr("gen.uninstallConfirm"), cancel, ok)
		case st.dialog == "sync":
			s := st.tvs[st.dlgTV]
			maxV := 100
			if s != nil {
				maxV = max(1, s.tv.Backlight.Max)
			}
			ok.kind = btnPrimary
			ok.Set(tr("ks.done"))
			ok.onTap = func() {
				v := max(0, min(maxV, parseNum(st.prompt.Text())))
				st.host.close()
				mac := st.dlgTV
				go func() { _ = st.u.SyncBacklight(mac, v) }()
			}
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return mutedLabel(i18n.T("bl.syncPrompt", maxV)).layout(gtx)
				}),
				gapV(8),
				layout.Rigid(st.prompt.layout),
				gapV(8),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{}.Layout(gtx,
						layout.Flexed(1, cancel.layout), gapH(8), layout.Flexed(1, ok.layout))
				}),
			)
		}
		return layout.Dimensions{}
	})
}

// dialogBody is a message with two buttons.
func dialogBody(gtx layout.Context, msg string, cancel, ok *button) layout.Dimensions {
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			l := makeLabel(msg)
			l.maxLines = 4
			return l.layout(gtx)
		}),
		gapV(10),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{}.Layout(gtx,
				layout.Flexed(1, cancel.layout), gapH(8), layout.Flexed(1, ok.layout))
		}),
	)
}

// openDialog opens the confirm/prompt dialog for a TV.
func (st *settingsState) openDialog(mac, kind string) {
	st.dialog = kind
	st.dlgTV = mac
	if kind == "sync" {
		if s := st.tvs[mac]; s != nil {
			st.prompt = numEntry(max(0, s.tv.Backlight.Current))
		}
	}
	st.openPopover(st.dialogPop)
}
