package ui

import (
	"os"
	"regexp"
	"strings"

	"gioui.org/app"
	"gioui.org/io/system"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"tvtray/internal/config"
	"tvtray/internal/i18n"
	"tvtray/internal/install"
	"tvtray/internal/platform"
)

// installerState is the live state of the first-run installer window.
//
// Every gesture-bearing widget is a field created once, before the event
// loop: gio routes pointer input to the widget identity (tag) that registered
// the area, so a widget built inside draw() gets a new tag each frame and
// never receives its events.
type installerState struct {
	w *app.Window

	dir       *entry
	lang      *selectBox
	autostart *checkbox
	browseB   *button
	portableB *button
	cancelB   *button
	installB  *button

	autostartOn bool
	errText     string
	busy        bool
	placed      bool
	// wantClose is handled after the frame is submitted: closing from the
	// draw path would block the pump in the middle of a frame.
	wantClose bool
}

var tvtrayDirSuffix = regexp.MustCompile(`(?i)[\\/]tvtray$`)

// RunInstaller shows the first-run installer window (no ini next to the exe).
func RunInstaller() {
	loadPalette()
	loadFonts()
	textMaterial = newMaterialTheme()
	if sys := platform.SystemLanguage(); sys != "" {
		i18n.Set(sys)
	}

	st := &installerState{}
	st.dir = newEntry("", 0)
	st.dir.SetText(platform.DefaultInstallDir())
	st.lang = newSelect(nil, langName(i18n.Get()), nil)
	st.lang.SetOptions(langTitles(), langName(i18n.Get()))
	st.lang.openFn = st.cycleLang
	st.autostart = newCheckbox(&st.autostartOn, tr("inst.autostart"), nil)
	st.autostartOn = true
	st.browseB = newButton(tr("inst.browse"), st.runBrowse)
	st.portableB = newButton(tr("inst.portable"), st.runPortable)
	st.cancelB = newButton(tr("inst.cancel"), func() { st.wantClose = true })
	st.installB = newPrimaryButton(tr("inst.install"), st.runInstall)

	st.w = new(app.Window)
	st.w.Option(app.Title(tr("inst.title")), app.Size(unit.Dp(480), unit.Dp(360)))

	var hwnd uintptr
	var ops op.Ops
	for {
		e := st.w.Event()
		switch e := e.(type) {
		case app.DestroyEvent:
			return
		case app.ViewEvent:
			if h, ok := winHWND(e); ok && hwnd == 0 {
				hwnd = h
				// Centering uses Win32 calls that send synchronous messages
				// to the window, so it must run on the pump thread.
				st.w.Run(func() {
					if !st.placed {
						st.placed = true
						centerHWND(h)
					}
				})
			}
		case app.FrameEvent:
			ops.Reset()
			gtx := app.NewContext(&ops, e)
			st.draw(gtx)
			e.Frame(&ops)
			if st.wantClose {
				st.wantClose = false
				st.w.Perform(system.ActionClose)
			}
		}
	}
}

// cycleLang switches system → ru → en → de → system on click: the installer
// has no popup host, so the select cycles like a native <select>.
func (st *installerState) cycleLang(s *selectBox) {
	codes := append([]string{""}, i18n.Languages...)
	cur := -1
	if got, ok := langTitle(s.selected); ok {
		for i, code := range codes {
			if code == got {
				cur = i
				break
			}
		}
	}
	next := codes[(cur+1)%len(codes)]
	if next != "" {
		i18n.Set(next)
	} else if sys := platform.SystemLanguage(); sys != "" {
		i18n.Set(sys)
	}
	s.selected = langName(i18n.Get())
	// The widgets laid out before this tap already drew with the old
	// dictionary: schedule a full re-render.
	st.w.Invalidate()
}

// draw renders the whole installer window (install.html: body padding
// 20px/24px, flex column, gap 14px, buttons pinned bottom right).
func (st *installerState) draw(gtx layout.Context) {
	fill(gtx, currentPal.bg)
	// Texts track the current language (widgets are persistent, so their
	// labels must be refreshed instead of recreated).
	st.browseB.Set(tr("inst.browse"))
	st.portableB.Set(tr("inst.portable"))
	st.cancelB.Set(tr("inst.cancel"))
	st.installB.Set(tr("inst.install"))
	st.autostart.text = tr("inst.autostart")
	st.browseB.disabled = st.busy
	st.portableB.disabled = st.busy
	st.cancelB.disabled = st.busy
	st.installB.disabled = st.busy

	gtx.Constraints.Min.Y = 0
	layout.Inset{Top: unit.Dp(20), Bottom: unit.Dp(20), Left: unit.Dp(24), Right: unit.Dp(24)}.Layout(gtx,
		func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				// head: heading + language select
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							gtx.Constraints.Min.X = 0
							lb := bold(tr("inst.heading"))
							lb.size = 18
							return lb.layout(gtx)
						}),
						layout.Flexed(1, flexSpacerH),
						layout.Rigid(st.lang.layout),
					)
				}),
				gapV(14),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					lb := makeLabel(tr("inst.text"))
					lb.col = currentPal.muted
					return lb.layout(gtx)
				}),
				gapV(14),
				// install path + browse
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
						layout.Flexed(1, st.dir.layout),
						gapH(8),
						layout.Rigid(st.browseB.layout),
					)
				}),
				gapV(14),
				layout.Rigid(st.autostart.layout),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if st.errText == "" {
						return layout.Dimensions{}
					}
					lb := makeLabel(st.errText)
					lb.col = currentPal.danger
					return lb.layout(gtx)
				}),
				layout.Flexed(1, flexSpacerV),
				// buttons: portable, cancel, install
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
						layout.Flexed(1, flexSpacerH),
						layout.Rigid(st.portableB.layout),
						gapH(8),
						layout.Rigid(st.cancelB.layout),
						gapH(8),
						layout.Rigid(st.installB.layout),
					)
				}),
			)
		})
}

// runBrowse opens the folder picker and puts the chosen path in the entry.
// The dialog runs its own modal loop, so it must not block the draw path.
func (st *installerState) runBrowse() {
	if st.busy {
		return
	}
	go func() {
		path, err := platform.BrowseFolder(tr("title.folder"), st.dir.Text())
		if err != nil || path == "" {
			return
		}
		st.dir.SetText(tvtrayDirSuffix.ReplaceAllString(path, "") + "\\TvTray")
		st.w.Invalidate()
	}()
}

// runInstall copies the app into dir, then starts the installed copy and closes.
func (st *installerState) runInstall() {
	if st.busy {
		return
	}
	dir := strings.TrimSpace(st.dir.Text())
	if dir == "" {
		st.errText = tr("err.noFolder")
		st.w.Invalidate()
		return
	}
	st.busy = true
	st.errText = ""
	autostart := st.autostartOn
	lang := currentLangCode(st.lang)
	go func() {
		if err := install.Run(dir, autostart, lang); err != nil {
			st.fail(err)
			return
		}
		if err := platform.StartDetached(install.Target(dir)); err != nil {
			st.fail(err)
			return
		}
		st.close()
	}()
}

// runPortable creates the ini next to the current exe and restarts in place.
func (st *installerState) runPortable() {
	if st.busy {
		return
	}
	st.busy = true
	st.errText = ""
	autostart := st.autostartOn
	lang := currentLangCode(st.lang)
	go func() {
		cfg, err := config.Load(config.PathIn(config.ExeDir()))
		if err != nil {
			st.fail(err)
			return
		}
		if err := cfg.Update(func(c *config.Config) { c.Autostart = autostart; c.Language = lang }); err != nil {
			st.fail(err)
			return
		}
		self, _ := os.Executable()
		if err := platform.StartDetached(self); err != nil {
			st.fail(err)
			return
		}
		st.close()
	}()
}

// fail shows an error and re-enables the buttons.
func (st *installerState) fail(err error) {
	st.errText = err.Error()
	st.busy = false
	st.w.Invalidate()
}

// close closes the window from any goroutine; RunInstaller returns when the
// DestroyEvent arrives.
func (st *installerState) close() {
	st.w.Perform(system.ActionClose)
}

// langTitles lists "Как в системе" + the language names, matching settings.
func langTitles() []string {
	titles := []string{tr("gen.system")}
	for _, code := range i18n.Languages {
		titles = append(titles, langName(code))
	}
	return titles
}

// langTitle maps a title back to a language code ("" = system default);
// ok=false when the title isn't a language entry.
func langTitle(title string) (string, bool) {
	if title == tr("gen.system") {
		return "", true
	}
	for _, code := range i18n.Languages {
		if langName(code) == title {
			return code, true
		}
	}
	return "", false
}

// currentLangCode maps the select title to a language code ("" = system).
func currentLangCode(sel *selectBox) string {
	if code, ok := langTitle(sel.selected); ok {
		return code
	}
	return i18n.Get()
}
