package ui

import (
	"context"
	"log/slog"
	"os"
	"strings"
	"sync"
	"time"

	"tvtray/internal/config"
	"tvtray/internal/crash"
	"tvtray/internal/i18n"
	"tvtray/internal/install"
	"tvtray/internal/platform"
	"tvtray/internal/presets"
	"tvtray/internal/samsung"
)

// ---- settings-domain actions (the old web service methods) -------------------
//
// These run in ad-hoc goroutines all over the UI, so every action logs a
// panic instead of silently killing the process.

func (u *UI) Power(mac string) error {
	defer crash.Guard(u.log, "Power")
	return u.ctrl.TogglePower(mac)
}

func (u *UI) Key(mac, key string) error {
	defer crash.Guard(u.log, "Key")
	return u.ctrl.Key(mac, key)
}

func (u *UI) Volume(mac string) (int, error) {
	defer crash.Guard(u.log, "Volume")
	return u.ctrl.Volume(mac)
}

func (u *UI) SetVolume(mac string, v int) error {
	defer crash.Guard(u.log, "SetVolume")
	return u.ctrl.SetVolume(mac, v)
}

func (u *UI) SetBacklight(mac string, v int) error {
	defer crash.Guard(u.log, "SetBacklight")
	return u.ctrl.SetBacklight(mac, v, false)
}

func (u *UI) SyncBacklight(mac string, v int) error {
	defer crash.Guard(u.log, "SyncBacklight")
	return u.ctrl.SetBacklight(mac, v, true)
}

type ScanItem struct {
	MAC    string `json:"mac"`
	IP     string `json:"ip"`
	Name   string `json:"name"`
	Model  string `json:"model"`
	Net    string `json:"net"`
	Added  bool   `json:"added"`
	Secure bool   `json:"secure"`
}

func (u *UI) Scan() []ScanItem {
	defer crash.Guard(u.log, "Scan")
	known := map[string]bool{}
	for _, tv := range u.store.Get().TVs {
		known[tv.MAC] = true
	}
	out := []ScanItem{}
	for _, f := range samsung.Scan(context.Background()) {
		if f.MAC == "" {
			continue
		}
		out = append(out, ScanItem{MAC: f.MAC, IP: f.IP, Name: cleanName(f.Name), Model: f.Model,
			Net: f.Net, Added: known[f.MAC], Secure: f.TokenAuth})
		if known[f.MAC] {
			ip := f.IP
			u.store.UpdateTV(f.MAC, func(t *config.TV) { t.IP = ip })
		}
	}
	return out
}

func cleanName(n string) string { return strings.TrimSpace(strings.TrimPrefix(n, "[TV]")) }

func (u *UI) AddTV(item ScanItem) error {
	defer crash.Guard(u.log, "AddTV")
	mac := samsung.NormalizeMAC(item.MAC)
	if mac == "" {
		return i18n.Errorf("err.badMAC")
	}
	err := u.store.Update(func(c *config.Config) {
		for _, tv := range c.TVs {
			if tv.MAC == mac {
				tv.IP = item.IP
				return
			}
		}
		tv := config.NewTV(mac, item.IP, item.Name, item.Model)
		tv.Secure = item.Secure
		if p := presets.Match(u.presetList(), item.Model); p != nil {
			applyPreset(tv, p)
			u.log.Info("preset applied", "tv", tv.Name, "preset", p.ID)
		}
		c.TVs = append(c.TVs, tv)
	})
	u.ctrl.Refresh()
	return err
}

// ---- presets ----------------------------------------------------------------

type PresetInfo struct {
	ID      string   `json:"id"`
	Name    string   `json:"name"`
	Models  []string `json:"models"`
	Pattern string   `json:"pattern"`
	Match   bool     `json:"match"`
}

func (u *UI) presetList() []presets.Preset { return presets.Load(u.presetFS, u.presetDir) }

func applyPreset(tv *config.TV, p *presets.Preset) {
	b := p.Backlight
	steps := func(plain, withPauses []string) []config.Step {
		if len(withPauses) > 0 {
			plain = withPauses
		}
		return config.ParseSteps(strings.Join(plain, ","))
	}
	tv.Backlight.Enabled = true
	tv.Backlight.OpenKeys = steps(b.OpenKeys, b.OpenSteps)
	tv.Backlight.CloseKeys = steps(b.CloseKeys, b.CloseSteps)
	tv.Backlight.Max = b.Max
	if b.NavDelayMs > 0 {
		tv.Backlight.NavDelayMs = b.NavDelayMs
	}
	if b.StepDelayMs > 0 {
		tv.Backlight.StepDelayMs = b.StepDelayMs
	}
	if tv.Backlight.Current > b.Max {
		tv.Backlight.Current = -1
	}
}

func (u *UI) Presets(mac string) []PresetInfo {
	list := u.presetList()
	var best *presets.Preset
	if tv, ok := u.store.TV(mac); ok {
		best = presets.Match(list, tv.Model)
	}
	out := []PresetInfo{}
	for _, p := range list {
		out = append(out, PresetInfo{ID: p.ID, Name: p.Name, Models: p.Models, Pattern: p.ModelPattern,
			Match: best != nil && best.ID == p.ID})
	}
	return out
}

func (u *UI) ApplyPreset(mac, id string) error {
	defer crash.Guard(u.log, "ApplyPreset")
	for _, p := range u.presetList() {
		if p.ID == id {
			return u.store.UpdateTV(mac, func(t *config.TV) { applyPreset(t, &p) })
		}
	}
	return i18n.Errorf("err.noPreset")
}

// UpdatePresets downloads the presets folder from GitHub.
func (u *UI) UpdatePresets() (int, error) {
	defer crash.Guard(u.log, "UpdatePresets")
	n, err := presets.Download(context.Background(), u.presetDir)
	if err != nil {
		return 0, i18n.Errorf("err.presetsGitHub", err)
	}
	return n, nil
}

func (u *UI) RemoveTV(mac string) error {
	defer crash.Guard(u.log, "RemoveTV")
	return u.store.Update(func(c *config.Config) {
		out := c.TVs[:0]
		for _, tv := range c.TVs {
			if tv.MAC != mac {
				out = append(out, tv)
			}
		}
		c.TVs = out
	})
}

func (u *UI) SaveTV(tv config.TV) error {
	defer crash.Guard(u.log, "SaveTV")
	if tv.VolumeMode != config.VolumeKeys {
		tv.VolumeMode = config.VolumeUPnP
	}
	tv.Backlight.Sanitize()
	return u.store.UpdateTV(tv.MAC, func(t *config.TV) {
		tv.IP, tv.Secure, tv.Token, tv.Volume = t.IP, t.Secure, t.Token, t.Volume
		tv.Backlight.Current = t.Backlight.Current
		*t = tv
	})
}

// SetBacklightCurrent records the value the TV shows now; nothing is sent.
func (u *UI) SetBacklightCurrent(mac string, v int) error {
	defer crash.Guard(u.log, "SetBacklightCurrent")
	return u.store.UpdateTV(mac, func(t *config.TV) {
		t.Backlight.Current = max(-1, min(v, t.Backlight.Max))
	})
}

func (u *UI) SaveGeneral(offDelaySec, wakeTimeoutSec int, autostart bool, lang string) error {
	defer crash.Guard(u.log, "SaveGeneral")
	prev := u.store.Get().Language
	err := u.store.Update(func(c *config.Config) {
		c.OffDelaySec = max(0, offDelaySec)
		c.WakeTimeoutSec = max(5, wakeTimeoutSec)
		c.Autostart = autostart
		c.Language = lang
	})
	u.ApplyAutostart(autostart)
	if lang != prev {
		u.LanguageChanged(lang)
	}
	return err
}

// TestKeys sends a comma-separated key list (backlight calibration).
func (u *UI) TestKeys(mac, keys string) error {
	defer crash.Guard(u.log, "TestKeys")
	return u.ctrl.TestKeys(mac, config.ParseSteps(keys))
}

func (u *UI) Uninstall() error {
	defer crash.Guard(u.log, "Uninstall")
	if err := platform.DisableAutostart(); err != nil {
		u.log.Warn("autostart disable", "err", err)
	}
	if err := install.Uninstall(); err != nil {
		return err
	}
	u.Quit()
	return nil
}

func (u *UI) OpenRepo() { platform.OpenURL("https://github.com/" + presets.Repo) }

// ApplyAutostart registers or removes the autostart entry.
func (u *UI) ApplyAutostart(on bool) {
	// A side-by-side copy (TVTRAY_INSTANCE, see main.instanceID) must not
	// touch the entry: there is a single one, and a dev start used to
	// repoint it at the dev exe until the installed copy ran next.
	if os.Getenv("TVTRAY_INSTANCE") != "" {
		return
	}
	var err error
	if on {
		err = platform.EnableAutostart()
	} else {
		err = platform.DisableAutostart()
	}
	if err != nil {
		u.log.Warn("autostart", "enable", on, "err", err)
	}
}

// cloneTV deep-copies the slices the settings card edits.
func cloneTV(t *config.TV) config.TV {
	c := *t
	c.Backlight.OpenKeys = append([]config.Step(nil), t.Backlight.OpenKeys...)
	c.Backlight.CloseKeys = append([]config.Step(nil), t.Backlight.CloseKeys...)
	c.Backlight.Schedule = append([]config.ScheduleItem(nil), t.Backlight.Schedule...)
	return c
}

// debounceGo is the trailing rate-limiter from the old web helpers. fn runs
// on a timer goroutine; a panic there is logged instead of killing the app.
func debounceGo(log *slog.Logger, ms time.Duration, fn func()) func() {
	var mu sync.Mutex
	var t *time.Timer
	return func() {
		mu.Lock()
		defer mu.Unlock()
		if t != nil {
			t.Stop()
		}
		t = time.AfterFunc(ms, func() {
			defer crash.Guard(log, "debounced save")
			fn()
		})
	}
}
