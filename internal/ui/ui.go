package ui

import (
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"time"

	"fyne.io/systray"
	"gioui.org/app"
	"gioui.org/io/system"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"io/fs"
	"log/slog"
	"tvtray/internal/config"
	"tvtray/internal/controller"
	"tvtray/internal/crash"
	"tvtray/internal/icon"
	"tvtray/internal/platform"
)

// UI ties the windows and the tray to the controller and the store.
type UI struct {
	store     *config.Store
	ctrl      *controller.Controller
	log       *slog.Logger
	presetFS  fs.FS
	presetDir string
	version   string

	mu         sync.Mutex
	panelW     *app.Window // the panel window (nil until the first click on the tray icon)
	panel      *panelState // its state, as long as it lives
	panelGone  time.Time   // when the panel window last closed itself (see popPanel)
	setW       *app.Window
	setHWND    uintptr // settings window native handle (popover anchoring)
	remotes    map[string]*app.Window
	remoteOpen map[string]bool // a remote was asked for and not closed since
}

// New builds the app: tray, menu and window management. Call Run.
func New(store *config.Store, ctrl *controller.Controller, log *slog.Logger,
	presetFS fs.FS, presetDir, version string) *UI {
	loadPalette()
	exitLog = log
	loadFonts()
	textMaterial = newMaterialTheme()
	u := &UI{
		store: store, ctrl: ctrl, log: log,
		presetFS:  presetFS,
		presetDir: presetDir,
		version:   version,
		remotes:   map[string]*app.Window{}, remoteOpen: map[string]bool{},
	}
	invalidateHook = u.invalidateAll
	return u
}

// Run enters the event loop; it returns when the process is done.
func (u *UI) Run() {
	go u.runTray()
	// Dev aid: dump all goroutine stacks 8s in, to a side file.
	if os.Getenv("TVTRAY_DEBUG_FRAMES") != "" {
		go func() {
			time.Sleep(8 * time.Second)
			buf := make([]byte, 2<<20)
			n := runtime.Stack(buf, true)
			os.WriteFile(os.TempDir()+"/tvtray-stacks.txt", buf[:n], 0o644)
		}()
	}
	// Dev aid: a TvTray.stacks file next to the exe writes every goroutine's
	// stack to TvTray.stacks.txt beside it every two seconds — the state of a
	// hung copy, e.g. one whose tray icon stopped taking clicks.
	if path := filepath.Join(config.ExeDir(), "TvTray.stacks"); fileExists(path) {
		go u.dumpStacks(path + ".txt")
	}
	// Dev aid: TVTRAY_DEBUG_SHOW=panel|remote|settings opens that window
	// at start so the UI can be screenshotted without tray clicks.
	if what := os.Getenv("TVTRAY_DEBUG_SHOW"); what != "" {
		go func() {
			time.Sleep(time.Second)
			switch what {
			case "panel":
				u.popPanel()
			case "settings":
				u.popSettings()
			case "remote":
				if tvs := u.store.Get().TVs; len(tvs) > 0 {
					u.popRemote(tvs[0].MAC)
				}
			}
		}()
	}
	app.Main() // blocks forever on Windows; windows run in goroutines
}

func fileExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

func (u *UI) dumpStacks(path string) {
	defer crash.Guard(u.log, "stacks")
	for {
		time.Sleep(2 * time.Second)
		buf := make([]byte, 4<<20)
		n := runtime.Stack(buf, true)
		os.WriteFile(path, buf[:n], 0o644)
	}
}

// Quit stops the app.
func (u *UI) Quit() { systray.Quit() }

// OpenSettings shows the settings window; safe from any goroutine.
func (u *UI) OpenSettings() { go u.popSettings() }

// ---- tray --------------------------------------------------------------------

func (u *UI) runTray() {
	defer crash.Guard(u.log, "tray")
	// The tray window is made and pumped by this goroutine, and a message
	// loop only sees the queue of the thread it runs on. Go may move a
	// goroutine to another thread after a blocking call — GetMessage blocks
	// all the time — unless it is locked: unlocked, the loop ended up on a
	// thread with no windows, waiting on an empty queue, and the icon took
	// no clicks at all. (systray locks the main goroutine for the same
	// reason; this loop is not run on it.)
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	systray.Run(u.onTrayReady, func() { exitProcess() })
}

func (u *UI) onTrayReady() {
	// Windows LoadImage only reads .ico containers (fyne systray writes the
	// bytes to a temp file and loads it), so pass ICO, not raw PNG; the
	// other systems' trays take a PNG.
	if runtime.GOOS == "windows" {
		systray.SetIcon(icon.ICO(32))
	} else {
		systray.SetIcon(icon.PNG(32, true))
	}
	systray.SetTitle("TvTray")
	systray.SetTooltip("TvTray")
	systray.SetOnTapped(func() { go u.popPanel() })
	u.rebuildTrayMenu()
}

// rebuildTrayMenu rebuilds the tray menu in the current language.
func (u *UI) rebuildTrayMenu() {
	systray.ResetMenu()
	wire := func(item *systray.MenuItem, fn func()) {
		go func() {
			defer crash.Guard(u.log, "tray menu")
			for range item.ClickedCh {
				fn()
			}
		}()
	}
	wire(systray.AddMenuItem(tr("menu.settings"), ""), u.OpenSettings)
	wire(systray.AddMenuItem(tr("menu.refresh"), ""), u.ctrl.Refresh)
	systray.AddSeparator()
	wire(systray.AddMenuItem(tr("menu.quit"), ""), u.Quit)
}

// ---- state & language fanout ---------------------------------------------------

// StateChanged is called (from any goroutine) when TV state or config
// changes: open windows re-render on their next frame.
func (u *UI) StateChanged() {
	u.invalidateAll()
}

// LanguageChanged switches the UI language live: tray menu rebuild and
// window re-render (immediate-mode frames read the fresh dictionary).
func (u *UI) LanguageChanged(lang string) {
	i18nSet(lang)
	u.rebuildTrayMenu()
	u.invalidateAll()
}

func (u *UI) invalidateAll() {
	u.mu.Lock()
	defer u.mu.Unlock()
	if u.panelW != nil {
		u.panelW.Invalidate()
	}
	if u.setW != nil {
		u.setW.Invalidate()
	}
	for _, w := range u.remotes {
		w.Invalidate()
	}
}

// ---- window registry ------------------------------------------------------------

func (u *UI) registerPanel(w *app.Window, state *panelState) {
	u.mu.Lock()
	u.panelW, u.panel = w, state
	u.mu.Unlock()
}

func (u *UI) registerSettings(w *app.Window) {
	u.mu.Lock()
	u.setW = w
	u.mu.Unlock()
}

func (u *UI) registerRemote(mac string, w *app.Window) {
	u.mu.Lock()
	u.remotes[mac] = w
	u.mu.Unlock()
}

func (u *UI) unregisterWindow(w *app.Window) {
	u.mu.Lock()
	defer u.mu.Unlock()
	if u.panelW == w {
		if u.panel != nil {
			// A panel that closed itself must not be reopened by the very
			// click that took its focus (see popPanel).
			u.panel.mu.Lock()
			u.panelGone = u.panel.hiddenAt
			u.panel.mu.Unlock()
		}
		u.panelW, u.panel = nil, nil
	}
	if u.setW == w {
		u.setW = nil
	}
	for m, rw := range u.remotes {
		if rw == w {
			delete(u.remotes, m)
			// A remote opened for the TV in the meantime stays "open".
			u.remoteOpen[m] = false
		}
	}
}

// ---- window loop helper ---------------------------------------------------------

// centerHWND centers the window on the primary screen work area and raises
// it. Must run on the window pump thread (via onHWND / w.Run), because
// SetWindowPos sends synchronous messages to the window.
func centerHWND(hwnd uintptr) {
	_, _, ow, oh := platform.HWNDRect(hwnd)
	if ow <= 0 || oh <= 0 {
		return
	}
	sw, _ := platform.ScreenSize()
	wh := platform.ScreenWorkHeight()
	x := max(0, (sw-ow)/2)
	y := max(0, (wh-oh)/2)
	platform.PlaceHWND(hwnd, x, y)
	platform.RaiseHWND(hwnd)
}

// runWindow drives one gio window: re-renders on events, exits on destroy.
// onHWND runs once with the native handle (Windows only); onConfig, when
// set, sees the window's config changes (focus in particular); draw renders
// each frame and may return a preferred client size to keep the window
// fitted (0,0 = no fitting).
func (u *UI) runWindow(w *app.Window, opts []app.Option, onHWND func(uintptr), onConfig func(app.ConfigEvent),
	draw func(gtx layout.Context) (w, h int)) {
	w.Option(opts...)
	var hwnd uintptr
	var fittedW, fittedH int
	ops := new(op.Ops)
	useTheme(ops)
	defer dropTheme(ops)
	for {
		e := w.Event()
		switch e := e.(type) {
		case app.DestroyEvent:
			if e.Err != nil {
				u.log.Error("window closed after an error", "err", e.Err)
			}
			u.unregisterWindow(w)
			return
		case app.ViewEvent:
			if h, ok := winHWND(e); ok && hwnd == 0 {
				hwnd = h
				if onHWND != nil {
					// Run on the window (pump) thread: Win32 calls such as
					// SetWindowPos send messages synchronously to the window
					// and deadlock when made from this goroutine.
					w.Run(func() { onHWND(hwnd) })
				}
			}
		case app.ConfigEvent:
			if onConfig != nil {
				onConfig(e)
			}
		case app.FrameEvent:
			// A panic in a draw or a widget callback must not kill the whole
			// process: log the stack and keep the window loop alive (the next
			// frame starts from clean ops).
			func() {
				defer crash.Guard(u.log, "window frame")
				if os.Getenv("TVTRAY_DEBUG_FRAMES") != "" {
					u.log.Info("frame begin", "size", e.Size)
				}
				ops.Reset()
				gtx := app.NewContext(ops, e)
				nw, nh := draw(gtx)
				if os.Getenv("TVTRAY_DEBUG_FRAMES") != "" {
					u.log.Info("frame drawn")
				}
				e.Frame(ops)
				if os.Getenv("TVTRAY_DEBUG_FRAMES") != "" {
					u.log.Info("frame end")
				}
				if nw > 0 && nh > 0 && (nw != fittedW || nh != fittedH) {
					fittedW, fittedH = nw, nh
					w.Option(app.Size(unit.Dp(float32(nw)), unit.Dp(float32(nh))))
				}
			}()
		}
	}
}

// closeWindow asks a window to close from any goroutine.
func closeWindow(w *app.Window) {
	if w != nil {
		w.Perform(system.ActionClose)
	}
}

// quiet runs fn and logs an error instead of blocking the UI.
func (u *UI) quiet(fn func() error) error {
	defer crash.Guard(u.log, "quiet")
	err := fn()
	if err != nil {
		u.log.Warn("tv command failed", "err", err)
	}
	return err
}
