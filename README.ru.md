# SpotyGo

**[English](README.md)** · [Быстрый старт](#быстрый-старт-и-подключение) · [Сборка и упаковка](#сборка-и-упаковка) · [Архитектура](#архитектура)

Лёгкий, быстрый и строго **музыкальный** десктопный клиент Spotify на **100% чистом Go без CGO** (**Go**, **Wails v3.1 `purego`**, **Nuxt 4 SPA**, **shadcn-vue**).

В SpotyGo нет подкастов, аудиокниг, промо-баннеров и визуального шума — только мгновенный запуск, компактный нативный бинарник, жёсткий лимит памяти (`debug.SetMemoryLimit(64 << 20)` + виртуализация треков) и строгий тёмный интерфейс в стиле Spotify Desktop.

![Platforms](https://img.shields.io/badge/platform-macOS%20%7C%20Windows%20%7C%20Linux-1db954)
![Go](https://img.shields.io/badge/Go-1.27+-00ADD8?logo=go&logoColor=white)
![Zero CGO](https://img.shields.io/badge/CGO-disabled%20(purego)-1db954)
![Wails](https://img.shields.io/badge/Wails-v3.1.0-DF0000)

## Возможности

- **100% Pure Go / Zero-CGO архитектура**
  - **Spotify Web API + OAuth 2.0 PKCE (`S256`)**: мгновенная медиатека, плейлисты, альбомы, исполнители, поиск, включая плейлисты (одним HTTP-запросом), лайки, редактирование плейлистов, история прослушиваний и переключение устройств Spotify Connect — без единой C-зависимости (`go-librespot`, `flac`, `vorbis`, `ogg`, `mpg123`, `protobuf` полностью удалены).
  - **Spotify Soloist**: официальный DRM и **Lossless 24-bit/44.1 kHz** через локальный WebSocket-туннель.
- **Поддержка Jam**: живая очередь (`upcoming` и `previous` из `queue_changed` + запросы `get_state`/`get_queue`), аккуратная интеграция `social-connect` (участники, ссылка-приглашение, чистый SVG QR-код и права управления).
- **Быстрая навигация и поиск**: командный поиск `⌘K` / `Ctrl+K`, полноценная страница поиска (Треки / Альбомы / Исполнители / Плейлисты), которая открывает и вставленные ссылки на плейлисты, Главная с бесконечной «Моей волной», популярными плейлистами Spotify, сеткой быстрого доступа 2×4 и полками только с музыкой, история Назад/Вперёд, страницы исполнителей, альбомов, плейлистов и «Любимых треков».
- **Мини-плеер**: небольшое окно поверх остальных с обложкой и управлением; большое окно при этом закрывается, и его WebView не занимает память.
- **Контекстное меню (ПКМ)**: добавление и удаление из редактируемых плейлистов, лайк/дизлайк, очередь, бесконечное радио по треку, переход к исполнителям и альбому, копирование ссылки и URI Spotify.
- **Оптимизация RAM**: `debug.SetMemoryLimit(64 << 20)`, `debug.SetGCPercent(50)`, настраиваемое качество обложек (`small` / `medium` / `large`, по умолчанию `medium`), виртуализация списка треков (`@tanstack/vue-virtual`), `decoding="async"` для всех изображений и отключённые `appManifest`/`payloadExtraction` в Nuxt.
- **Двуязычный интерфейс (RU / EN)**: встроенная локализация без внешних зависимостей (`Auto` / `English` / `Русский`), мгновенное переключение без перезапуска Soloist.

## Быстрый старт и подключение

### Шаг 1 — Создайте приложение Spotify (Client ID)

1. Откройте [Spotify Developer Dashboard](https://developer.spotify.com/dashboard) и создайте приложение.
2. В поле **Redirect URIs** добавьте:
   ```text
   http://127.0.0.1:8888/callback
   ```
   (Если измените порт в **Настройках**, укажите `http://127.0.0.1:<порт>/callback`.)
3. Скопируйте **Client ID** (Client Secret не нужен — SpotyGo использует RFC 8252 OAuth 2.0 PKCE с `S256`).

### Шаг 2 — Настройка Spotify Soloist (аудио-движок)

Soloist обеспечивает официальный DRM Spotify и Lossless-звук на всех аккаунтах Premium.

1. Получите персональный **Soloist API Key** в [Spotify Developer Dashboard](https://developer.spotify.com/dashboard).
2. Скачайте бинарник **Soloist** для вашей ОС (macOS ARM64 / Windows / Linux).
3. Сохраните API-ключ:
   ```bash
   soloist setup-api-key
   ```
4. Поместите бинарник в стандартный каталог (или укажите путь в **Настройках** / переменной `SPOTYGO_SOLOIST_BIN`):
   - **macOS / Linux**: `~/.local/bin/soloist`, `/usr/local/bin/soloist`, рядом с `SpotyGo` или в `PATH`.
   - **Windows**: `%LOCALAPPDATA%\SpotyGo\soloist.exe`, `%USERPROFILE%\.local\bin\soloist.exe`, рядом с `SpotyGo.exe` или в `PATH`.
5. Один раз привяжите Soloist к аккаунту: запустите **SpotyGo**, откройте Spotify на телефоне или компьютере в той же сети, нажмите **Устройства** и выберите **SpotyGo (имя компьютера)**.

### Шаг 3 — Вход в SpotyGo

Запустите **SpotyGo**, вставьте **Spotify Client ID** (или задайте `SPOTYGO_CLIENT_ID`) и нажмите **Войти через Spotify**. Браузер откроет страницу подтверждения Spotify и вернётся на `http://127.0.0.1:8888/callback`. Токены сохраняются атомарно с правами `0600`.

## Сборка и упаковка

Не нужны C-компилятор, `pkg-config`, `flac`, `vorbis`, `ogg`, `mpg123` или MSYS2!

Установите **Go 1.27+**, **Bun** и **Wails v3 CLI**:

```bash
go install github.com/wailsapp/wails/v3/cmd/wails3@v3.1.0
```

### macOS (Zero-CGO)

```bash
wails3 task bindings:generate
cd frontend && bun install --frozen-lockfile && bun run generate && cd ..
CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -tags production,purego -o bin/SpotyGo .
```

### Кросс-компиляция Windows с macOS (Zero-CGO)

```bash
mkdir -p bin
wails3 task windows:resources ARCH=amd64
CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -trimpath -ldflags="-s -w -H windowsgui" -tags production -o bin/SpotyGo.exe .
```

### Linux (Ubuntu / Arch — в рантайме нужен только WebKitGTK 6.0 / GTK4)

```bash
wails3 task bindings:generate
cd frontend && bun install --frozen-lockfile && bun run generate && cd ..
CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -tags production,purego -o bin/SpotyGo .
```

### Упаковка Wake (`wails.yaml`)

В проект добавлен манифест Wails v3.1 Wake (`wails.yaml`) и иконка приложения (`build/appicon.png`):

```bash
WAILS_EXP_USE_WAKE=1 wails3 config check
WAILS_EXP_USE_WAKE=1 wails3 build --profile release-macos
```

Доступные профили: `release-macos` (`bin/SpotyGo.signed.dmg`), `release-windows` (`nsis`) и `release-linux` (`appimage`).

Запуск в dev-режиме с hot reload:

```bash
wails3 task dev
```

## Архитектура

```text
SpotyGo/
├── main.go                         # Точка входа Wails и embed frontend/dist
├── wails.yaml                      # Конфиг Wails v3.1 Wake (purego + упаковка)
├── Taskfile.yml                    # Задачи генерации биндингов и dev-режима
├── build/appicon.png               # Иконка приложения 1024x1024
├── .github/workflows/build.yml     # Zero-CGO CI: macOS, Linux, Windows
├── internal/
│   ├── domain/                     # Чистые модели, порты и события (только stdlib)
│   ├── storage/                    # Атомарное хранилище настроек и OAuth-токенов (0600)
│   ├── soloist/                    # WebSocket-движок Soloist и поиск аудиоустройств по ОС
│   ├── playback/                   # Очередь, списки треков, shuffle/repeat, выбор устройства
│   ├── api/                        # OAuth 2.0 PKCE + Spotify Web API + Jam API
│   ├── service/                    # Сервисы Wails: Auth, Player, Library, Settings, System
│   └── app/                        # Лимиты памяти, сборка зависимостей, шина событий
└── frontend/
    └── app/
        ├── app.vue                 # Каркас интерфейса, хоткеи, подписки на события
        ├── bindings/               # Автогенерируемые TS-биндинги Wails v3
        ├── composables/            # player/, library/, useI18n, useOptimistic, useWailsEvents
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

## Локальное хранилище

Все файлы сохраняются атомарно с правами `0600`:

- **macOS**: `~/Library/Application Support/SpotyGo/` (`settings.json`, `oauth_token.json`), копия библиотеки `~/Library/Caches/SpotyGo/library/`
- **Linux**: `~/.config/SpotyGo/` (`settings.json`, `oauth_token.json`), копия библиотеки `~/.cache/SpotyGo/library/`
- **Windows**: `%APPDATA%\SpotyGo\` (`settings.json`, `oauth_token.json`), лог `%LOCALAPPDATA%\SpotyGo\SpotyGo.log`, копия библиотеки `%LOCALAPPDATA%\SpotyGo\library\`

Смена языка интерфейса или качества обложек применяется мгновенно без перезапуска Soloist.
