# TvTray

Иконка в трее Windows и Linux для телевизоров Samsung (Tizen), подключённых к ПК как монитор.

**Языки:** русский, English, Deutsch.

<p>
  <img src="docs/screenshots/panel.png" alt="Панель в трее" width="300">
  <img src="docs/screenshots/remote.png" alt="Пульт" width="190">
</p>

- **Питание вместе с ПК.** ТВ выключается, когда Windows гасит дисплей или уходит в сон, и включается через Wake-on-LAN, когда дисплей просыпается.
- **Панель по левому клику.** Для каждого ТВ: питание, громкость (UPnP — точное значение, или кнопками пульта), подсветка и кнопка полного пульта.
- **Подсветка.** У Samsung нет API для подсветки, поэтому TvTray проходит меню кнопками пульта. Последовательность для своей модели берётся из [пресетов](presets/) или набирается на мини-пульте в настройках; клавиши можно тащить мышью и задавать им свою паузу.
- **Яркость по расписанию.** Точки «время → уровень»: днём ярче, ночью темнее. Если ТВ был выключен в момент переключения, уровень применится при его включении.
- **Автоскан сети.** Находит все Samsung Tizen ТВ в локальной сети; можно управлять несколькими.
- **Один exe.** При первом запуске предлагает установиться в `Program Files\TvTray` (или работать без установки). Настройки хранятся в `TvTray.ini` рядом с exe.

## Установка

Скачайте `TvTray.exe` из [последнего релиза](https://github.com/angellfear/tvtray/releases/latest) и запустите. Установщик предложит язык, папку (по умолчанию `Program Files\TvTray`) и автозапуск.

<img src="docs/screenshots/installer.png" alt="Установщик" width="480">

### Linux

Скачайте `tvtray-linux-amd64.tar.gz`, распакуйте и запустите `./tvtray` — установщик положит программу в `~/.local/share/tvtray` (без root) и добавит её в меню приложений.

- Нужны X11 и EGL (OpenGL ES) — на любом десктопе уже есть; на Wayland программа работает через XWayland. На минималистичных системах: `sudo apt install libx11-6 libx11-xcb1 libxcursor1 libxfixes3 libxkbcommon0 libxkbcommon-x11-0 libegl1 libgles2` (Debian 12+/Ubuntu 22.04+).
- Иконка в трее работает через StatusNotifierItem: KDE, XFCE, Cinnamon — сразу; GNOME — с расширением [AppIndicator](https://extensions.gnome.org/extension/615/appindicator-support/).
- Гашение дисплея определяется так: GNOME — точно (Mutter), X11 — по DPMS (нужен `xset`, пакет `x11-xserver-utils`), иначе — по включению хранителя экрана (KDE и др.). Сон — через logind.

## Настройки

Автоскан сети, флажки «вместе с ПК» и «в панели» для каждого ТВ, режим громкости, макрос подсветки с пресетами и мини-пультом для записи кнопок.

<img src="docs/screenshots/settings-backlight.png" alt="Настройки подсветки" width="560">

<details>
<summary>English / Deutsch</summary>

<img src="docs/screenshots/settings-en.png" alt="Settings (English)" width="560">
<img src="docs/screenshots/installer-de.png" alt="Installer (Deutsch)" width="480">
</details>

## Требования к ТВ

- Samsung на Tizen (2016+), в той же сети, что и ПК.
- Для включения по сети: «Общие → Сеть → Экспертные настройки → Включение с мобильного» = вкл. Лучше закрепить за ТВ IP в роутере.

Проверено на UE49KU6470 (2016) по Wi-Fi.

## Сборка

На Windows нужен только Go 1.26+ — интерфейс на Gio, чистый Go без CGO, без WebView и без системных рантаймов. На Linux код Gio для X11 и EGL написан на C, поэтому для сборки нужны компилятор C, pkg-config и заголовки X11/EGL: `sudo apt install gcc pkg-config libx11-dev libx11-xcb-dev libxcb1-dev libxkbcommon-dev libxkbcommon-x11-dev libxcursor-dev libxfixes-dev libegl1-mesa-dev`.

```powershell
.\build.ps1 -Version 1.2.3   # Windows: build\TvTray.exe (один файл, ничего ставить не нужно)
```

```sh
sh build.sh 1.2.3            # Linux: build/tvtray (X11 + EGL, нужен компилятор C)
```

Диагностика из консоли: `go run . --scan`. Отладка рядом с установленной копией: `TVTRAY_INSTANCE=dev` (отдельный экземпляр).

**Релиз:** `git tag v1.2.3 && git push origin v1.2.3` — GitHub Actions соберёт Windows- и Linux-версии и опубликует релиз (или Actions → Release → Run workflow).

Код на Gio (нативный рендер без WebView, без CGO на Windows); всё ОС-зависимое — в `internal/platform`.

## Пресеты

См. [presets/README.md](presets/README.md). Новые модели приветствуются через pull request.
