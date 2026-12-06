// Package i18n holds every UI string (tray menu, windows, errors) in
// Russian, English and German.
package i18n

import (
	"fmt"
	"strings"
	"sync/atomic"
)

var Languages = []string{"ru", "en", "de"}

// Language is a selectable UI language for pickers.
type Language struct{ Code, Name string }

// LanguageList is the display order for language pickers.
var LanguageList = []Language{
	{"ru", "Русский"},
	{"en", "English"},
	{"de", "Deutsch"},
}

var current atomic.Value // string

func init() { current.Store("en") }

// Normalize maps "de-DE", "ru_RU.UTF-8" etc. to a supported code ("en" fallback).
func Normalize(lang string) string {
	l := strings.ToLower(lang)
	for _, s := range Languages {
		if strings.HasPrefix(l, s) {
			return s
		}
	}
	return "en"
}

func Set(lang string) { current.Store(Normalize(lang)) }
func Get() string     { return current.Load().(string) }

// T returns the translation of key in the current language, formatted with args.
func T(key string, args ...any) string {
	m := dict[key]
	s := m[Get()]
	if s == "" {
		s = m["en"]
	}
	if s == "" {
		s = key
	}
	if len(args) > 0 {
		return fmt.Sprintf(s, args...)
	}
	return s
}

// Errorf builds an error from a translated format (supports %w).
func Errorf(key string, args ...any) error {
	m := dict[key]
	s := m[Get()]
	if s == "" {
		s = m["en"]
	}
	return fmt.Errorf(s, args...)
}

type tr map[string]string

var dict = map[string]tr{
	// ---- menus and titles ----
	"menu.panel":     {"ru": "Панель", "en": "Panel", "de": "Panel"},
	"menu.settings":  {"ru": "Настройки…", "en": "Settings…", "de": "Einstellungen…"},
	"menu.refresh":   {"ru": "Обновить состояние", "en": "Refresh status", "de": "Status aktualisieren"},
	"menu.quit":      {"ru": "Выход", "en": "Quit", "de": "Beenden"},
	"menu.power":     {"ru": "Питание", "en": "Power", "de": "Strom"},
	"menu.volume":    {"ru": "Громкость", "en": "Volume", "de": "Lautstärke"},
	"menu.backlight": {"ru": "Подсветка", "en": "Backlight", "de": "Hintergrundbeleuchtung"},

	"title.installer": {"ru": "Установка TvTray", "en": "Install TvTray", "de": "TvTray installieren"},
	"title.settings":  {"ru": "TvTray — настройки", "en": "TvTray — settings", "de": "TvTray — Einstellungen"},
	"title.remote":    {"ru": "Пульт — %s", "en": "Remote — %s", "de": "Fernbedienung — %s"},
	"title.folder":    {"ru": "Папка установки", "en": "Install folder", "de": "Installationsordner"},

	// ---- status ----
	"status.on":      {"ru": "Включён", "en": "On", "de": "Eingeschaltet"},
	"status.off":     {"ru": "Выключен", "en": "Off", "de": "Ausgeschaltet"},
	"status.offline": {"ru": "Выключен / не в сети", "en": "Off / not on the network", "de": "Aus / nicht im Netzwerk"},
	"state.on":       {"ru": "включён", "en": "on", "de": "an"},
	"state.off":      {"ru": "выключен", "en": "off", "de": "aus"},

	// ---- panel ----
	"panel.turnOff":        {"ru": "Выключить", "en": "Turn off", "de": "Ausschalten"},
	"panel.turnOn":         {"ru": "Включить", "en": "Turn on", "de": "Einschalten"},
	"panel.mute":           {"ru": "Без звука", "en": "Mute", "de": "Stumm"},
	"panel.backlight":      {"ru": "Подсветка", "en": "Backlight", "de": "Hintergrundbeleuchtung"},
	"panel.backlightSetup": {"ru": "Подсветка: ", "en": "Backlight: ", "de": "Hintergrundbeleuchtung: "},
	"panel.setup":          {"ru": "настроить", "en": "set up", "de": "einrichten"},
	"panel.remote":         {"ru": "Пульт", "en": "Remote", "de": "Fernbedienung"},
	"panel.empty":          {"ru": "Нет телевизоров для панели.", "en": "No TVs to show.", "de": "Keine Fernseher zum Anzeigen."},
	"panel.openSettings":   {"ru": "Открыть настройки", "en": "Open settings", "de": "Einstellungen öffnen"},
	"panel.settings":       {"ru": "Настройки", "en": "Settings", "de": "Einstellungen"},

	// ---- remote ----
	"remote.title": {"ru": "Пульт", "en": "Remote", "de": "Fernbedienung"},
	"remote.power": {"ru": "Питание", "en": "Power", "de": "Ein/Aus"},
	"remote.hint": {
		"ru": "Клавиатура: стрелки, Enter = OK, Backspace = Назад, Esc = Exit, +/− громкость, M = mute, H = Home, цифры",
		"en": "Keyboard: arrows, Enter = OK, Backspace = Back, Esc = Exit, +/− volume, M = mute, H = Home, digits",
		"de": "Tastatur: Pfeile, Enter = OK, Rücktaste = Zurück, Esc = Exit, +/− Lautstärke, M = Stumm, H = Home, Ziffern",
	},
	"key.back": {"ru": "↩ Назад", "en": "↩ Back", "de": "↩ Zurück"},

	// ---- key sequence editor ----
	"ks.add":        {"ru": "+ добавить кнопки", "en": "+ add keys", "de": "+ Tasten hinzufügen"},
	"ks.remove":     {"ru": "Удалить клавишу", "en": "Remove key", "de": "Taste entfernen"},
	"ks.moveUp":     {"ru": "Сдвинуть выше", "en": "Move up", "de": "Nach oben"},
	"ks.moveDown":   {"ru": "Сдвинуть ниже", "en": "Move down", "de": "Nach unten"},
	"ks.pause":      {"ru": "Пауза, мс", "en": "Pause, ms", "de": "Pause, ms"},
	"ks.pauseHint":  {"ru": "0 = стандартная", "en": "0 = default", "de": "0 = Standard"},
	"ks.field":      {"ru": "Поле макроса", "en": "Macro field", "de": "Makro-Feld"},
	"ks.reset":      {"ru": "Сбросить", "en": "Reset", "de": "Zurücksetzen"},
	"ks.done":       {"ru": "Готово", "en": "Done", "de": "Fertig"},
	"ks.live":       {"ru": "показывать нажатия на ТВ", "en": "send presses to the TV live", "de": "Tasten live an den Fernseher senden"},
	"ks.clear":      {"ru": "Очистить", "en": "Clear", "de": "Leeren"},
	"set.col.name":  {"ru": "Имя", "en": "Name", "de": "Name"},
	"set.col.model": {"ru": "Модель", "en": "Model", "de": "Modell"},

	// ---- settings: TVs ----
	"set.title":         {"ru": "TvTray — настройки", "en": "TvTray — settings", "de": "TvTray — Einstellungen"},
	"set.tvs":           {"ru": "Телевизоры", "en": "TVs", "de": "Fernseher"},
	"set.scan":          {"ru": "Сканировать сеть", "en": "Scan network", "de": "Netzwerk durchsuchen"},
	"set.scanHint":      {"ru": "Найдёт все Samsung Tizen ТВ в локальной сети (они должны быть включены).", "en": "Finds all Samsung Tizen TVs on the local network (they must be on).", "de": "Findet alle Samsung-Tizen-Fernseher im lokalen Netzwerk (sie müssen eingeschaltet sein)."},
	"set.scanning":      {"ru": "Сканирую…", "en": "Scanning…", "de": "Suche läuft…"},
	"set.found":         {"ru": "Найдено: %d", "en": "Found: %d", "de": "Gefunden: %d"},
	"set.notFound":      {"ru": "Ничего не найдено. ТВ должен быть включён и в той же сети.", "en": "Nothing found. The TV must be on and on the same network.", "de": "Nichts gefunden. Der Fernseher muss eingeschaltet und im selben Netzwerk sein."},
	"set.col.net":       {"ru": "Сеть", "en": "Network", "de": "Netzwerk"},
	"set.cable":         {"ru": "кабель", "en": "cable", "de": "Kabel"},
	"set.added":         {"ru": "добавлен", "en": "added", "de": "hinzugefügt"},
	"set.add":           {"ru": "Добавить", "en": "Add", "de": "Hinzufügen"},
	"set.noTVs":         {"ru": "Телевизоры не добавлены. Нажмите «Сканировать сеть».", "en": "No TVs added yet. Click “Scan network”.", "de": "Noch keine Fernseher. Klicken Sie auf „Netzwerk durchsuchen“."},
	"set.remove":        {"ru": "Удалить", "en": "Remove", "de": "Entfernen"},
	"set.removeConfirm": {"ru": "Удалить «%s» из списка?", "en": "Remove “%s” from the list?", "de": "„%s“ aus der Liste entfernen?"},
	"set.power":         {"ru": "Питание", "en": "Power", "de": "Strom"},
	"set.linkPower":     {"ru": "Выключать и включать вместе с дисплеем ПК", "en": "Turn off and on together with the PC display", "de": "Zusammen mit dem PC-Bildschirm aus- und einschalten"},
	"set.panel":         {"ru": "Панель в трее", "en": "Tray panel", "de": "Tray-Panel"},
	"set.showInPanel":   {"ru": "Показывать по левому клику", "en": "Show on left click", "de": "Bei Linksklick anzeigen"},
	"set.volume":        {"ru": "Громкость", "en": "Volume", "de": "Lautstärke"},
	"set.volUpnp":       {"ru": "UPnP — точное значение (рекомендуется)", "en": "UPnP — exact value (recommended)", "de": "UPnP — exakter Wert (empfohlen)"},
	"set.volKeys":       {"ru": "Кнопки пульта VOL+/VOL−", "en": "Remote keys VOL+/VOL−", "de": "Fernbedienungstasten VOL+/VOL−"},

	// ---- settings: backlight ----
	"bl.title": {"ru": "Подсветка (макрос пульта)", "en": "Backlight (remote macro)", "de": "Hintergrundbeleuchtung (Tastenmakro)"},
	"bl.help": {
		"ru": "Приложение открывает меню ТВ кнопками «Открыть», затем жмёт ◀/▶ на разницу между текущим и нужным значением и закрывает меню. Перед макросом меню закрывается кнопками «Закрыть» — макрос всегда начинается с чистого состояния. Подберите «Открыть» так, чтобы после неё на экране был активен ползунок подсветки — проверьте кнопкой «Тест».",
		"en": "The app opens the TV menu with the “Open” keys, presses ◀/▶ by the difference between the current and the wanted value, then closes the menu. Before each run the menu is closed with the “Close” keys, so the macro always starts from a clean state. Pick “Open” keys that leave the backlight slider active on screen — check with “Test”.",
		"de": "Die App öffnet das TV-Menü mit den „Öffnen“-Tasten, drückt ◀/▶ um die Differenz zwischen aktuellem und gewünschtem Wert und schließt das Menü. Vor jedem Durchlauf wird das Menü mit den „Schließen“-Tasten geschlossen — das Makro startet immer im sauberen Zustand. Wählen Sie die „Öffnen“-Tasten so, dass danach der Regler der Hintergrundbeleuchtung aktiv ist — prüfen Sie es mit „Test“.",
	},
	"bl.preset":      {"ru": "Пресет", "en": "Preset", "de": "Preset"},
	"bl.choose":      {"ru": "— выберите пресет —", "en": "— choose a preset —", "de": "— Preset wählen —"},
	"bl.none":        {"ru": "— пресетов нет, обновите с GitHub —", "en": "— no presets, update from GitHub —", "de": "— keine Presets, von GitHub laden —"},
	"bl.forModel":    {"ru": "✓ для %s", "en": "✓ for %s", "de": "✓ für %s"},
	"bl.noMatch":     {"ru": "для %s пресета нет", "en": "no preset for %s", "de": "kein Preset für %s"},
	"bl.apply":       {"ru": "Применить", "en": "Apply", "de": "Anwenden"},
	"bl.applied":     {"ru": "Пресет применён", "en": "Preset applied", "de": "Preset angewendet"},
	"bl.update":      {"ru": "Обновить с GitHub", "en": "Update from GitHub", "de": "Von GitHub aktualisieren"},
	"bl.downloaded":  {"ru": "Загружено пресетов: %d", "en": "Presets downloaded: %d", "de": "Presets geladen: %d"},
	"bl.enable":      {"ru": "Включить", "en": "Enable", "de": "Aktivieren"},
	"bl.showSlider":  {"ru": "Показывать ползунок подсветки в панели", "en": "Show the backlight slider in the panel", "de": "Regler im Panel anzeigen"},
	"bl.byTime":      {"ru": "Расписание", "en": "Schedule", "de": "Zeitplan"},
	"bl.byTimeLabel": {"ru": "Менять яркость по времени суток (часы ПК)", "en": "Change the backlight by time of day (PC clock)", "de": "Helligkeit nach Tageszeit ändern (PC-Uhr)"},
	"bl.schedule":    {"ru": "Точки расписания", "en": "Schedule points", "de": "Zeitplan-Punkte"},
	"bl.addTime":     {"ru": "+ добавить", "en": "+ add", "de": "+ hinzufügen"},
	"bl.scheduleHelp": {
		"ru": "В момент точки (и при включении ТВ, если он пропустил переключение) подсветка выставляется на заданный уровень. Ручная регулировка действует до следующей точки.",
		"en": "At each point's time — and when the TV turns on after missing a switch — the backlight is set to the given level. A manual adjustment lasts until the next point.",
		"de": "Zum Zeitpunkt eines Punktes — und beim Einschalten des TVs nach einer verpassten Umstellung — wird die Hintergrundbeleuchtung auf den Wert gesetzt. Eine manuelle Einstellung gilt bis zum nächsten Punkt.",
	},
	"bl.open":      {"ru": "Кнопки «Открыть»", "en": "“Open” keys", "de": "„Öffnen“-Tasten"},
	"bl.close":     {"ru": "Кнопки «Закрыть»", "en": "“Close” keys", "de": "„Schließen“-Tasten"},
	"bl.max":       {"ru": "Максимум шкалы", "en": "Scale maximum", "de": "Skalenmaximum"},
	"bl.navDelay":  {"ru": "Пауза между нажатиями, мс", "en": "Pause between presses, ms", "de": "Pause zwischen Tasten, ms"},
	"bl.stepDelay": {"ru": "Пауза между ◀/▶, мс", "en": "Pause between ◀/▶, ms", "de": "Pause zwischen ◀/▶, ms"},
	"bl.pauseHelp": {
		"ru": "нажмите на клавишу в макросе, чтобы задать ей другую паузу",
		"en": "click a key in the macro to give it its own pause",
		"de": "klicken Sie im Makro auf eine Taste, um ihre eigene Pause einzustellen",
	},
	"bl.current":     {"ru": "Текущее значение на ТВ", "en": "Current value on the TV", "de": "Aktueller Wert am TV"},
	"bl.currentHelp": {"ru": "−1 = неизвестно (при следующей установке сначала уйдёт в 0)", "en": "−1 = unknown (the next change goes to 0 first)", "de": "−1 = unbekannt (die nächste Änderung geht zuerst auf 0)"},
	"bl.check":       {"ru": "Проверка", "en": "Check", "de": "Prüfen"},
	"bl.testOpen":    {"ru": "Тест: открыть", "en": "Test: open", "de": "Test: öffnen"},
	"bl.testClose":   {"ru": "Тест: закрыть", "en": "Test: close", "de": "Test: schließen"},
	"bl.sync":        {"ru": "Синхронизировать…", "en": "Sync…", "de": "Synchronisieren…"},
	"bl.syncPrompt":  {"ru": "Выставить подсветку (0–%d) с синхронизацией через ноль:", "en": "Set the backlight (0–%d), syncing via zero:", "de": "Hintergrundbeleuchtung setzen (0–%d), Synchronisierung über null:"},
	"bl.sent":        {"ru": "Макрос отправлен", "en": "Macro sent", "de": "Makro gesendet"},

	// ---- settings: general ----
	"gen.title":            {"ru": "Общие", "en": "General", "de": "Allgemein"},
	"gen.language":         {"ru": "Язык", "en": "Language", "de": "Sprache"},
	"gen.system":           {"ru": "Как в системе", "en": "System default", "de": "Systemsprache"},
	"gen.offDelay":         {"ru": "Задержка выключения ТВ, с", "en": "TV power-off delay, s", "de": "Ausschaltverzögerung, s"},
	"gen.offDelayHelp":     {"ru": "после того как система погасит дисплей", "en": "after the system turns the display off", "de": "nachdem das System den Bildschirm ausschaltet"},
	"gen.wake":             {"ru": "Ждать включения ТВ, с", "en": "Wait for the TV to wake, s", "de": "Auf Einschalten warten, s"},
	"gen.wakeHelp":         {"ru": "сколько слать Wake-on-LAN при пробуждении", "en": "how long to send Wake-on-LAN on wake-up", "de": "wie lange Wake-on-LAN beim Aufwachen gesendet wird"},
	"gen.autostart":        {"ru": "Автозапуск", "en": "Autostart", "de": "Autostart"},
	"gen.autostartLabel":   {"ru": "Запускать при входе в систему", "en": "Start at login", "de": "Bei der Anmeldung starten"},
	"gen.version":          {"ru": "Версия", "en": "Version", "de": "Version"},
	"gen.ini":              {"ru": "Файл настроек", "en": "Settings file", "de": "Einstellungsdatei"},
	"gen.uninstall":        {"ru": "Удалить TvTray…", "en": "Uninstall TvTray…", "de": "TvTray deinstallieren…"},
	"gen.uninstallConfirm": {"ru": "Удалить TvTray? Будут удалены автозапуск, ярлык и папка программы вместе с настройками.", "en": "Uninstall TvTray? Autostart, the shortcut and the program folder with its settings will be removed.", "de": "TvTray deinstallieren? Autostart, Verknüpfung und Programmordner samt Einstellungen werden entfernt."},
	"gen.quit":             {"ru": "Выйти из TvTray", "en": "Quit TvTray", "de": "TvTray beenden"},
	"gen.cancel":           {"ru": "Отмена", "en": "Cancel", "de": "Abbrechen"},

	// ---- installer ----
	"inst.title":   {"ru": "Установка TvTray", "en": "Install TvTray", "de": "TvTray installieren"},
	"inst.heading": {"ru": "Установить TvTray?", "en": "Install TvTray?", "de": "TvTray installieren?"},
	"inst.text": {
		"ru": "Программа будет скопирована в выбранную папку, настройки будут храниться там же в TvTray.ini. Для системной папки понадобятся права администратора (один раз).",
		"en": "The program will be copied to the chosen folder; settings are kept there in TvTray.ini. A system folder needs administrator rights (once).",
		"de": "Das Programm wird in den gewählten Ordner kopiert; die Einstellungen liegen dort in TvTray.ini. Für einen Systemordner sind einmalig Administratorrechte nötig.",
	},
	"inst.browse":        {"ru": "Обзор…", "en": "Browse…", "de": "Durchsuchen…"},
	"inst.autostart":     {"ru": "Запускать при входе в систему", "en": "Start at login", "de": "Bei der Anmeldung starten"},
	"inst.portable":      {"ru": "Без установки", "en": "Run without installing", "de": "Ohne Installation"},
	"inst.portableTitle": {"ru": "Создать TvTray.ini рядом с этим файлом и работать отсюда", "en": "Create TvTray.ini next to this file and run from here", "de": "TvTray.ini neben dieser Datei anlegen und von hier ausführen"},
	"inst.cancel":        {"ru": "Отмена", "en": "Cancel", "de": "Abbrechen"},
	"inst.install":       {"ru": "Установить", "en": "Install", "de": "Installieren"},

	// ---- errors ----
	"err.tvNotFound":    {"ru": "ТВ %s не найден в настройках", "en": "TV %s is not in the settings", "de": "TV %s ist nicht in den Einstellungen"},
	"err.noWake":        {"ru": "%s не ответил на Wake-on-LAN", "en": "%s did not respond to Wake-on-LAN", "de": "%s hat nicht auf Wake-on-LAN reagiert"},
	"err.badMAC":        {"ru": "неверный MAC-адрес", "en": "invalid MAC address", "de": "ungültige MAC-Adresse"},
	"err.noPreset":      {"ru": "пресет не найден", "en": "preset not found", "de": "Preset nicht gefunden"},
	"err.presetsGitHub": {"ru": "не удалось загрузить пресеты с GitHub: %w", "en": "could not download presets from GitHub: %w", "de": "Presets konnten nicht von GitHub geladen werden: %w"},
	"err.noFolder":      {"ru": "укажите папку", "en": "choose a folder", "de": "Ordner auswählen"},
	"err.uacDenied":     {"ru": "запрос прав администратора отклонён", "en": "administrator rights request was declined", "de": "Administratorrechte wurden verweigert"},
	"err.elevatedCode":  {"ru": "установка с правами администратора завершилась с кодом %d", "en": "elevated install exited with code %d", "de": "Installation mit Administratorrechten endete mit Code %d"},
	"err.unauthorized":  {"ru": "ТВ не разрешил подключение — нажмите «Разрешить» на экране ТВ и повторите", "en": "the TV did not allow the connection — choose “Allow” on the TV screen and try again", "de": "der Fernseher hat die Verbindung nicht erlaubt — „Zulassen“ am TV wählen und erneut versuchen"},
	"err.shortcut":      {"ru": "программа установлена, но ярлык в «Пуске» не создан: %w", "en": "installed, but the Start menu shortcut could not be created: %w", "de": "installiert, aber die Startmenü-Verknüpfung konnte nicht erstellt werden: %w"},
	"err.noElevation":   {"ru": "папка не доступна для записи, а повышение прав в этой системе не поддерживается — выберите другую папку", "en": "the folder is not writable and this system has no elevation — choose another folder", "de": "der Ordner ist nicht beschreibbar und Rechteerweiterung gibt es auf diesem System nicht — wählen Sie einen anderen Ordner"},
}
