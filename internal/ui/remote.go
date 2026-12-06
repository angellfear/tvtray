package ui

import (
	"image"
	"image/color"

	"gioui.org/app"
	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"tvtray/internal/platform"
)

// remoteKeyFilter is the window-wide catch-all filter; with no other filters
// registered it matches every key, named and runic, for the keymap below.
var remoteKeyFilter = key.Filter{}

// remState keeps the per-window widget state while a remote is open.
type remState struct {
	btns  map[string]*button
	power *button
	// size is the content size of the last frame plus the margin, in
	// pixels; fitted, the size the window was last given for it. A size the
	// user gives the window sticks until the content changes. win is the
	// window's handle as far as it is known.
	size, fitted image.Point
	win          earlyWindow
}

func (s *remState) btn(code, text string) *button {
	b := s.btns[code]
	if b == nil {
		b = &button{text: text}
		s.btns[code] = b
	}
	b.text = text
	return b
}

// popRemote is the panel's remote button: a closed remote opens at the
// right edge of the screen, an open one closes. The window is made in a
// goroutine of its own: the button is pressed from the panel's frame, which
// must go on — it used to wait for the remote to close, frozen, and then
// open it again.
func (u *UI) popRemote(mac string) {
	u.mu.Lock()
	open := !u.remoteOpen[mac]
	u.remoteOpen[mac] = open
	old := u.remotes[mac]
	u.mu.Unlock()
	if !open {
		closeWindow(old)
		return
	}
	go u.openRemote(mac)
}

// openRemote shows the remote for one TV and runs it until it closes.
func (u *UI) openRemote(mac string) {
	tv, ok := u.store.TV(mac)
	if !ok {
		return
	}
	u.mu.Lock()
	old := u.remotes[mac]
	u.mu.Unlock()
	closeWindow(old)

	w := new(app.Window)
	u.registerRemote(mac, w)
	name := tv.Name
	if name == "" {
		name = tv.Model
	}
	title := tr("title.remote", name)
	w.Option(app.Title(title), app.Size(unit.Dp(212), unit.Dp(398)))

	st := &remState{
		btns: map[string]*button{},
		// .remote .power: button.icon with a 3px vertical padding
		power: &button{kind: btnDanger, icon: drawPowerIcon, cssBox: true, padV: 3},
	}
	st.power.onTap = func() { go u.quiet(func() error { return u.Power(mac) }) }

	u.runWindow(w, nil, func(h uintptr) {
		st.win.viewEvent(h, st.fit)
		platform.RaiseHWND(h)
	}, nil, func(gtx layout.Context) (int, int) {
		u.keyHandling(gtx, mac)
		wpx, hpx := u.drawRemote(gtx, mac, name, st)
		// Fit the window to the measured content (plus 8dp around), like the
		// web FitWindow.
		st.size = image.Point{X: wpx + gtx.Dp(unit.Dp(16)), Y: hpx + gtx.Dp(unit.Dp(16))}
		if st.size.X <= 100 || st.size.Y <= 100 || st.fitted == st.size {
			return 0, 0
		}
		if !platform.HasWindowPlacement() {
			// No handle to fit it by on this OS: ask the window manager.
			st.fitted = st.size
			return int(gtx.Metric.PxToDp(st.size.X)), int(gtx.Metric.PxToDp(st.size.Y))
		}
		// In the first frame the window is still hidden: it opens standing
		// at the screen's right edge, with its final size, never elsewhere.
		st.win.run(w, st.fit)
		return 0, 0
	})
}

// fit gives the remote window the client size of its content and stands it
// at the right edge of the screen, centered vertically. Runs on the window's
// own thread: Win32 calls send messages to it.
func (s *remState) fit(hwnd uintptr) {
	sizeAndPlace(hwnd, s.size.X, s.size.Y, screenRight)
	s.fitted = s.size
}

// keyHandling maps the remote keyboard shortcuts (the old keymap) to TV keys.
func (u *UI) keyHandling(gtx layout.Context, mac string) {
	for {
		ke, ok := gtx.Event(remoteKeyFilter)
		if !ok {
			return
		}
		if k, ok := ke.(key.Event); ok && k.State == key.Press {
			if code := remoteKey(k); code != "" {
				kk := code
				go u.quiet(func() error { return u.Key(mac, kk) })
			}
		}
	}
}

func remoteKey(ke key.Event) string {
	switch ke.Name {
	case key.NameUpArrow:
		return "KEY_UP"
	case key.NameDownArrow:
		return "KEY_DOWN"
	case key.NameLeftArrow:
		return "KEY_LEFT"
	case key.NameRightArrow:
		return "KEY_RIGHT"
	case key.NameEnter, key.NameReturn:
		return "KEY_ENTER"
	case key.NameDeleteBackward:
		return "KEY_RETURN"
	case key.NameEscape:
		return "KEY_EXIT"
	case key.NamePageUp:
		return "KEY_CHUP"
	case key.NamePageDown:
		return "KEY_CHDOWN"
	}
	// Plain character keys arrive as one-rune Names.
	if r := []rune(ke.Name); len(r) == 1 {
		switch r[0] {
		case '+', '=':
			return "KEY_VOLUP"
		case '-':
			return "KEY_VOLDOWN"
		case 'm':
			return "KEY_MUTE"
		case 'h':
			return "KEY_HOME"
		default:
			if r[0] >= '0' && r[0] <= '9' {
				return "KEY_" + string(r)
			}
		}
	}
	return ""
}

// drawRemote renders the whole remote: top row, key grids, dpad, rockers —
// exactly like remote.html. Returns the content size in px.
func (u *UI) drawRemote(gtx layout.Context, mac, name string, st *remState) (int, int) {
	fill(gtx, currentPal.bg)
	send := func(code string) func() {
		return func() { go u.quiet(func() error { return u.Key(mac, code) }) }
	}
	online := u.ctrl.Online(mac)

	var dims layout.Dimensions
	layout.Inset{Top: unit.Dp(8), Bottom: unit.Dp(8), Left: unit.Dp(8), Right: unit.Dp(8)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		// Fixed content width like the web .remote (196px): the rows of
		// Flexed(1) buttons otherwise track the window width, and fitting
		// the window to such content shrinks it every frame forever.
		w := gtx.Dp(unit.Dp(196))
		gtx.Constraints.Min.X = w
		gtx.Constraints.Max.X = w
		// A flex hands its children no more room than it has itself: left
		// open, the content is as tall as it is, and the window is sized
		// after it — never taller, with a strip left under the last row.
		gtx.Constraints.Min.Y = 0
		gtx.Constraints.Max.Y = 1e6
		dims = layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			// top: dot + name + power
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions { return dot(gtx, online) }),
					gapH(8), // .row gap
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						l := bold(name)
						l.size = 12
						l.maxLines = 1
						return l.layout(gtx)
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return layout.Inset{Left: unit.Dp(4)}.Layout(gtx, st.power.layout)
					}),
				)
			}),
			gapV(6),
			// g4: Source Home Menu Info
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return gridRow(gtx, [][2]string{
					{"KEY_SOURCE", "Source"}, {"KEY_HOME", "Home"}, {"KEY_MENU", "Menu"}, {"KEY_INFO", "Info"},
				}, st, send)
			}),
			gapV(6),
			// dpad
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return dpad(gtx, st, send)
			}),
			gapV(6),
			// g3: back Tools Exit
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return gridRow(gtx, [][2]string{
					{"KEY_RETURN", tr("key.back")}, {"KEY_TOOLS", "Tools"}, {"KEY_EXIT", "Exit"},
				}, st, send)
			}),
			gapV(6),
			// rockers
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return rocker(gtx, st, send,
					"KEY_VOLDOWN", "－", "KEY_VOLUP", "＋", "Vol",
					"KEY_CHDOWN", "▼", "KEY_CHUP", "▲", "Ch")
			}),
			gapV(6),
			// g4 media, two rows
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return gridRow(gtx, [][2]string{
					{"KEY_MUTE", "Mute"}, {"KEY_REWIND", "◀◀"}, {"KEY_PLAY", "▶"}, {"KEY_PAUSE", "⏸"},
				}, st, send)
			}),
			gapV(4),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return gridRow(gtx, [][2]string{
					{"KEY_STOP", "⏹"}, {"KEY_FF", "▶▶"}, {"KEY_PRECH", "Pre-Ch"}, {"KEY_GUIDE", "Guide"},
				}, st, send)
			}),
			gapV(6),
			// g4 numbers, three rows
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return gridRow(gtx, [][2]string{
					{"KEY_1", "1"}, {"KEY_2", "2"}, {"KEY_3", "3"}, {"KEY_4", "4"},
				}, st, send)
			}),
			gapV(4),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return gridRow(gtx, [][2]string{
					{"KEY_5", "5"}, {"KEY_6", "6"}, {"KEY_7", "7"}, {"KEY_8", "8"},
				}, st, send)
			}),
			gapV(4),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return gridRow(gtx, [][2]string{
					{"KEY_9", "9"}, {"KEY_0", "0"}, {"KEY_HDMI", "HDMI"}, {"KEY_CH_LIST", "List"},
				}, st, send)
			}),
		)
		return dims
	})
	return dims.Size.X, dims.Size.Y
}

// gridRow lays out equal-width compact buttons for key/text pairs.
func gridRow(gtx layout.Context, pairs [][2]string, st *remState, send func(string) func()) layout.Dimensions {
	children := make([]layout.FlexChild, 0, len(pairs)*2-1)
	for i, p := range pairs {
		code, text := p[0], p[1]
		b := st.key(code, text)
		b.onTap = send(code)
		children = append(children, layout.Flexed(1, b.layout))
		if i < len(pairs)-1 {
			children = append(children, gapH(4))
		}
	}
	return layout.Flex{}.Layout(gtx, children...)
}

// dpad draws the 3×3 arrow pad with the round OK key (44×34 cells).
func dpad(gtx layout.Context, st *remState, send func(string) func()) layout.Dimensions {
	cell := func(code, text string, round bool, fs int) *button {
		b := st.btn(code, text)
		b.onTap = send(code)
		b.compact = false
		b.round = round
		b.fsize = fs
		b.fixedW, b.fixedH = 44, 34
		return b
	}
	blank := gapCell(44, 34)
	return layout.Flex{Axis: layout.Vertical, Alignment: layout.Middle}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{}.Layout(gtx,
				layout.Rigid(blank),
				gapH(4),
				layout.Rigid(cell("KEY_UP", "▲", false, 14).layout),
				gapH(4),
				layout.Rigid(blank),
			)
		}),
		gapV(4),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{}.Layout(gtx,
				layout.Rigid(cell("KEY_LEFT", "◀", false, 14).layout),
				gapH(4),
				layout.Rigid(cell("KEY_ENTER", "OK", true, 12).layout),
				gapH(4),
				layout.Rigid(cell("KEY_RIGHT", "▶", false, 14).layout),
			)
		}),
		gapV(4),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{}.Layout(gtx,
				layout.Rigid(blank),
				gapH(4),
				layout.Rigid(cell("KEY_DOWN", "▼", false, 14).layout),
				gapH(4),
				layout.Rigid(blank),
			)
		}),
	)
}

// gapCell is a fixed-size invisible spacer.
func gapCell(w, h int) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		return layout.Dimensions{Size: image.Point{X: gtx.Dp(unit.Dp(w)), Y: gtx.Dp(unit.Dp(h))}}
	}
}

// key is a remote key: the web .remote button — 11px text on the 1.4 line,
// 4px/2px padding, 5px radius.
func (s *remState) key(code, text string) *button {
	b := s.btn(code, text)
	b.compact = true
	b.cssBox = true
	return b
}

// rocker draws [－ Vol ＋] [▼ Ch ▲] like the web .rocker: two equal halves,
// each a grid of 1fr auto 1fr with 4px gaps — the label takes its own width
// and the two keys split the rest equally.
func rocker(gtx layout.Context, st *remState, send func(string) func(),
	down, downTxt, up, upTxt, lbl, down2, down2Txt, up2, up2Txt, lbl2 string) layout.Dimensions {

	half := func(code1, txt1, code2, txt2, label string) layout.FlexChild {
		b1, b2 := st.key(code1, txt1), st.key(code2, txt2)
		b1.onTap, b2.onTap = send(code1), send(code2)
		return layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			// The label's own width, measured only (a laid-out label paints).
			l := mutedLabel(label)
			l.size = 10
			mgtx := gtx
			mgtx.Constraints.Min = image.Point{}
			m := op.Record(mgtx.Ops)
			lw := l.layout(mgtx).Size.X
			m.Stop()
			gap := gtx.Dp(unit.Dp(4))
			w1 := max(0, (gtx.Constraints.Max.X-2*gap-lw)/2)
			w2 := max(0, gtx.Constraints.Max.X-2*gap-lw-w1)
			exact := func(b *button, wd int) layout.Widget {
				return func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints.Min.X = wd
					gtx.Constraints.Max.X = wd
					return b.layout(gtx)
				}
			}
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(exact(b1, w1)),
				gapH(4),
				layout.Rigid(l.layout),
				gapH(4),
				layout.Rigid(exact(b2, w2)),
			)
		})
	}
	return layout.Flex{}.Layout(gtx,
		half(down, downTxt, up, upTxt, lbl),
		gapH(4),
		half(down2, down2Txt, up2, up2Txt, lbl2),
	)
}

// drawPowerIcon adapts drawPower for the icon-button interface.
func drawPowerIcon(gtx layout.Context, size int, col color.NRGBA) layout.Dimensions {
	drawPower(gtx, size, col)
	return layout.Dimensions{Size: image.Point{X: size, Y: size}}
}
