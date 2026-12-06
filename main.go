// TvTray: turns Samsung TVs off and on together with the PC display and
// controls volume/backlight from the system tray.
package main

import (
	"context"
	"embed"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"time"

	"tvtray/internal/config"
	"tvtray/internal/controller"
	"tvtray/internal/crash"
	"tvtray/internal/i18n"
	"tvtray/internal/install"
	"tvtray/internal/platform"
	"tvtray/internal/samsung"
	"tvtray/internal/singleinstance"
	"tvtray/internal/ui"
)

// Built-in presets; newer ones are downloaded next to the exe (presets\).
//
//go:embed presets/*.json
var builtinPresets embed.FS

// version is set at build time: -ldflags "-X main.version=1.2.3".
var version = "dev"

func main() {
	// Physical-pixel coordinates everywhere (gio renders in physical pixels;
	// without this the other threads get virtualized Win32 coordinates).
	platform.SetProcessDPIAware()
	if len(os.Args) > 1 {
		switch os.Args[1] {
		case install.ElevatedFlag:
			os.Exit(install.RunElevatedPart(os.Args[2:]))
		case "--scan": // diagnostics: go run . --scan
			for _, f := range samsung.Scan(context.Background()) {
				fmt.Printf("%-15s %s  %s  %s (%s)\n", f.IP, f.MAC, f.Model, f.Name, f.Net)
			}
			return
		}
	}
	if !config.Installed() {
		ui.RunInstaller()
		return
	}
	runApp()
}

// devInstance makes a copy with a TvTray.dev file next to it a dev instance,
// as TVTRAY_INSTANCE=dev does: a copy started from Explorer brings no
// environment of its own, and a dev copy must never take the autostart key.
func devInstance() {
	if os.Getenv("TVTRAY_INSTANCE") == "" {
		if _, err := os.Stat(filepath.Join(config.ExeDir(), "TvTray.dev")); err == nil {
			os.Setenv("TVTRAY_INSTANCE", "dev")
		}
	}
}

// runApp is the tray application: config, controller, single instance, UI.
func runApp() {
	logw := openLog()
	log := slog.New(slog.NewTextHandler(logw, &slog.HandlerOptions{Level: slog.LevelInfo}))
	defer crash.Fatal(log, "runApp")
	store, err := config.Load(config.PathIn(config.ExeDir()))
	if err != nil {
		log.Error("config", "err", err)
	}
	setLanguage(store.Get().Language)

	devInstance()
	// A second launch just asks the running copy to open the settings.
	var openSettings func()
	primary, stop := singleinstance.Acquire(instanceID(), func() {
		if openSettings != nil {
			go openSettings()
		}
	})
	if !primary {
		return
	}
	defer stop()

	ctrl := controller.New(store, log)
	app := ui.New(store, ctrl, log, builtinPresets, filepath.Join(config.ExeDir(), "presets"), version)
	openSettings = app.OpenSettings

	app.ApplyAutostart(store.Get().Autostart)
	ctrl.OnChange = app.StateChanged

	if len(store.Get().TVs) == 0 {
		go func() {
			time.Sleep(500 * time.Millisecond)
			go app.OpenSettings()
		}()
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go ctrl.Run(ctx)
	if err := platform.WatchPower(ctrl.HandlePower); err != nil {
		log.Error("power notifications unavailable", "err", err)
	}
	log.Info("started", "version", version, "ini", store.Path())
	app.Run()
}

// ---- shared helpers ---------------------------------------------------------

func openLog() io.Writer {
	path := filepath.Join(config.ExeDir(), "TvTray.log")
	if st, err := os.Stat(path); err == nil && st.Size() > 1<<20 {
		os.Rename(path, path+".old")
	}
	var w io.Writer = os.Stderr
	if f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644); err == nil {
		w = f
	}
	return w
}

// instanceID lets a dev copy run next to the installed one: TVTRAY_INSTANCE=dev.
func instanceID() string {
	if id := os.Getenv("TVTRAY_INSTANCE"); id != "" {
		return "tvtray.samsung.tray." + id
	}
	return "tvtray.samsung.tray"
}

// setLanguage applies the configured UI language ("" = system language).
func setLanguage(lang string) {
	if lang == "" {
		lang = platform.SystemLanguage()
	}
	i18n.Set(lang)
}
