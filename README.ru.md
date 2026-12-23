# SpotyGo

**[English](README.md)** · [Быстрый старт](#быстрый-старт-и-подключение) · [Сборка из исходников](#сборка-из-исходников) · [Архитектура](#архитектура)

Лёгкий, быстрый и строго **музыкальный** десктопный клиент Spotify на базе **Go**, **Wails v3**, **Nuxt 4 SPA** и **shadcn-vue**.

В SpotyGo нет подкастов, аудиокниг, промо-баннеров и визуального шума — только мгновенный запуск, низкое потребление памяти (~200–220 МБ против ~950 МБ у официального Spotify, то есть **в ~4.4 раза меньше RAM**) и строгий тёмный интерфейс в стиле Spotify Desktop.

![Platforms](https://img.shields.io/badge/platform-macOS%20%7C%20Windows%20%7C%20Linux-1db954)
![Go](https://img.shields.io/badge/Go-1.27+-00ADD8?logo=go&logoColor=white)
![Wails](https://img.shields.io/badge/Wails-v3.1.0-DF0000)

## Возможности

- **Двухтуннельная аудио-архитектура**
  - **Spotify Soloist** (рекомендуется): официальный DRM и **Lossless 24-bit/44.1 kHz** через локальный WebSocket-туннель.
  - **go-librespot** (`v0.10.8`): быстрая медиатека, поиск, загрузка контекстов, лайки, редактирование плейлистов и встроенный fallback-движок воспроизведения (`audio-toolbox` на macOS, `wasapi` на Windows, `pulseaudio` на Linux).
- **Полноценная поддержка Jam**: живая очередь (`upcoming` и `previous` из `queue_changed` с резервной подгрузкой контекста), список участников, ссылка-приглашение + чистый SVG QR-код, переключатель прав управления для хоста, выход/завершение сессии.
- **Быстрая навигация и поиск**: командный поиск `⌘K` / `Ctrl+K`, полноценная страница поиска с вкладками (Треки / Альбомы / Исполнители), Главная с сеткой быстрого доступа 2×4 и полками только с музыкой, история Назад/Вперёд, страницы исполнителей, альбомов, плейлистов, «Любимых треков» и «Радио по треку».
- **Контекстное меню (ПКМ)**: добавление и удаление из редактируемых плейлистов, лайк/дизлайк, добавление в очередь, переход к радио по треку, исполнителям, альбому и копирование ссылки или URI Spotify.
- **Оптимизация RAM**: `debug.SetMemoryLimit(24 << 20)`, `debug.SetGCPercent(50)`, `MaxTracks: 150`, обложки `medium` по умолчанию, виртуализация списка треков (`@tanstack/vue-virtual`), `decoding="async"` для всех изображений и отключённые `appManifest`/`payloadExtraction` в Nuxt.
- **Нативная интеграция**: macOS Now Playing, Linux MPRIS, медиа-контролы Windows, определение аудиоустройств вывода для каждой ОС и переключение устройств Spotify Connect.
- **Двуязычный интерфейс (RU / EN)**: встроенная система локализации без внешних зависимостей (`Auto` / `English` / `Русский`), переключение без перезапуска воспроизведения.

## Быстрый старт и подключение

### Шаг 1 — Настройка Spotify Soloist (рекомендуется)

Soloist обеспечивает официальный DRM Spotify и Lossless-звук на всех аккаунтах Premium (включая аккаунты, где сторонние клиенты получают ошибку `AES key error code 1`).

1. Получите персональный **Soloist API Key** в [Spotify Developer Dashboard](https://developer.spotify.com/dashboard).
2. Скачайте бинарник **Soloist** для вашей платформы (macOS ARM64 / Windows / Linux).
3. Сохраните API-ключ:
   ```bash
   soloist setup-api-key
   ```
   Вставьте ключ в stdin и подтвердите.
4. Поместите бинарник в один из стандартных путей (или укажите свой путь в **Настройках** / переменной `SPOTYGO_SOLOIST_BIN`):
   - **macOS / Linux**: `~/.local/bin/soloist`, `/usr/local/bin/soloist`, рядом с исполняемым файлом `SpotyGo` или в `PATH`.
   - **Windows**: `%LOCALAPPDATA%\SpotyGo\soloist.exe`, `%USERPROFILE%\.local\bin\soloist.exe`, рядом с `SpotyGo.exe` или в `PATH`.
5. Один раз выполните привязку через Spotify Connect:
   ```bash
   soloist --pair
   ```
   Выберите устройство Soloist в официальном приложении Spotify для сохранения учётных данных.

### Шаг 2 — Вход в SpotyGo

Запустите **SpotyGo** и авторизуйтесь для доступа к медиатеке, поиску и метаданным:

- **Device Auth (`spotify.com/pair`)** — рекомендуется. SpotyGo покажет короткий код и откроет браузер.
- **Zeroconf** — выберите `SpotyGo` в официальном приложении Spotify в той же локальной сети.

### Альтернатива — встроенный `go-librespot`

Для старых аккаунтов Premium без ограничения `AES key code 1` можно обойтись без Soloist: откройте **Настройки → Аудио-движок** и выберите **`go-librespot`**. SpotyGo автоматически задействует:

- `audio-toolbox` на macOS
- `wasapi` на Windows
- `pulseaudio` на Linux

## Сборка из исходников

Требуются **Go 1.27+**, **Bun** и **Wails v3 CLI**:

```bash
go install github.com/wailsapp/wails/v3/cmd/wails3@v3.1.0
```

### macOS (Apple Silicon / Intel)

```bash
brew install pkgconf flac libogg libvorbis mpg123
wails3 task bindings:generate
cd frontend && bun install --frozen-lockfile && bun run generate && cd ..
go build -tags production -o bin/SpotyGo .
```

### Arch Linux

```bash
sudo pacman -S --needed base-devel pkgconf gtk4 webkitgtk-6.0 flac libogg libvorbis mpg123 alsa-lib
wails3 task bindings:generate
cd frontend && bun install --frozen-lockfile && bun run generate && cd ..
go build -tags production -o bin/SpotyGo .
```

### Ubuntu / Debian (24.04+)

```bash
sudo apt-get update
sudo apt-get install -y libgtk-4-dev libwebkitgtk-6.0-dev pkg-config \
  libflac-dev libogg-dev libvorbis-dev libmpg123-dev libasound2-dev
wails3 task bindings:generate
cd frontend && bun install --frozen-lockfile && bun run generate && cd ..
go build -tags production -o bin/SpotyGo .
```

### Windows 11 (MSYS2 MINGW64)

Установите [MSYS2](https://www.msys2.org/) и откройте оболочку **MINGW64**:

```bash
pacman -S --needed mingw-w64-x86_64-gcc mingw-w64-x86_64-pkgconf \
  mingw-w64-x86_64-flac mingw-w64-x86_64-libogg mingw-w64-x86_64-libvorbis mingw-w64-x86_64-mpg123
mkdir -p frontend/dist && touch frontend/dist/.gitkeep
wails3 task bindings:generate
cd frontend && bun install --frozen-lockfile && bun run generate && cd ..
CGO_ENABLED=1 go build -tags production -o bin/SpotyGo.exe .
```

Запуск в dev-режиме с hot reload:

```bash
wails3 task dev
```

## Архитектура

```text
SpotyGo/
├── main.go                         # Точка входа Wails и embed frontend/dist
├── Taskfile.yml                    # Задачи сборки, dev-режима и генерации биндингов
├── .github/workflows/build.yml     # CI-матрица: macOS, Ubuntu, Windows
├── internal/
│   ├── domain/                     # Чистые модели, порты и события (только stdlib)
│   ├── storage/                    # Атомарное хранилище состояния и настроек (0600)
│   ├── soloist/                    # WebSocket-движок Soloist и поиск аудиоустройств по ОС
│   ├── spotify/                    # Метаданные и fallback-движок go-librespot
│   ├── api/                        # Медиатека, поиск, плейлисты, Connect и Jam API
│   ├── service/                    # Сервисы Wails: Auth, Player, Library, Settings, System
│   └── app/                        # Лимиты памяти, сборка зависимостей, шина событий
└── frontend/
    └── app/
        ├── app.vue                 # Каркас интерфейса, хоткеи, подписки на события
        ├── bindings/               # Автогенерируемые TS-биндинги Wails v3
        ├── composables/            # useI18n, usePlayerProgress, useWailsEvents
        ├── locales/                # Словари EN / RU без внешних зависимостей
        ├── stores/                 # Pinia stores: auth, player, library, settings
        └── components/             # Home, Sidebar, TopBar, TrackList, Search, Queue, Settings
```

## Горячие клавиши

| Комбинация | Действие |
| --- | --- |
| `⌘K` / `Ctrl+K` | Открыть быстрый поиск |
| `Space` | Воспроизведение / Пауза (вне полей ввода и диалогов) |
| `Enter` (в `⌘K`) | Открыть полную страницу результатов поиска |
| `ПКМ` по треку | Контекстное меню (плейлист, лайк, очередь, радио, поделиться) |

## Хранение настроек

Настройки сохраняются атомарно с правами `0600` в системном каталоге конфигурации:

- **macOS**: `~/Library/Application Support/SpotyGo/settings.json`
- **Linux**: `~/.config/SpotyGo/settings.json`
- **Windows**: `%APPDATA%\SpotyGo\settings.json`

Смена только языка интерфейса применяется мгновенно без перезапуска Soloist или демона метаданных.
