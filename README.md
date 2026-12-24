# SpotyGo

**[Русский](README.ru.md)** · [Quick Start](#quick-start--how-to-connect) · [Build & Package](#build--package) · [Architecture](#architecture)

A lightweight, fast, **music-only**, **100% pure-Go zero-CGO** desktop Spotify client built with **Go**, **Wails v3.1 (`purego`)**, **Nuxt 4 SPA**, and **shadcn-vue**.

SpotyGo strips away podcasts, audiobooks, promo banners, and visual clutter in favor of instant startup, tiny native binaries, tight memory budgets (`debug.SetMemoryLimit(64 << 20)` + virtualized track tables), and a crisp obsidian split-panel interface inspired by Spotify Desktop.

![Platforms](https://img.shields.io/badge/platform-macOS%20%7C%20Windows%20%7C%20Linux-1db954)
![Go](https://img.shields.io/badge/Go-1.27+-00ADD8?logo=go&logoColor=white)
![Zero CGO](https://img.shields.io/badge/CGO-disabled%20(purego)-1db954)
![Wails](https://img.shields.io/badge/Wails-v3.1.0-DF0000)

## Highlights

- **100% Pure Go Zero-CGO Architecture**
  - **Spotify Web API + OAuth 2.0 PKCE (`S256`)**: instant library, playlists, albums, artists, search including playlists (single request), likes, playlist editing, recently played, and Spotify Connect device switching with zero C dependencies (`go-librespot`, `flac`, `vorbis`, `ogg`, `mpg123`, `protobuf` completely removed).
  - **Spotify Soloist**: official DRM and **Lossless 24-bit/44.1 kHz** audio playback over a local loopback WebSocket tunnel.
- **Full Jam Support**: live queue sync (`upcoming` + `previous` via `queue_changed` + `get_state`/`get_queue` snapshots), graceful `social-connect` session/participants/invite link + pure-SVG QR code support.
- **Fast Navigation & Search**: `⌘K` / `Ctrl+K` command palette, full tabbed Search view (Tracks / Albums / Artists / Playlists) that also opens pasted Spotify playlist links, Home view with endless My Wave, popular Spotify playlists, 2×4 quick-access grid and music-only shelves, Back/Forward history stack, and dedicated Artist, Album, Playlist, and Liked Songs views.
- **Mini Player**: a small always-on-top window with the cover and controls; it replaces the main window, so the heavy WebView is unloaded while you listen.
- **Right-Click Context Menu**: add/remove from editable playlists, like/unlike, add to queue, start an endless Track Radio, jump to Artist(s) or Album, and copy Spotify links/URIs.
- **Low-Memory Engineering**: `debug.SetMemoryLimit(64 << 20)`, `debug.SetGCPercent(50)`, configurable cover quality (`small` / `medium` / `large`, default `medium`), virtualized track tables (`@tanstack/vue-virtual`), `decoding="async"` images, and Nuxt `appManifest`/`payloadExtraction` disabled.
- **Bilingual UI (RU / EN)**: zero-dependency i18n with automatic system detection (`Auto` / `English` / `Русский`) that switches live without restarting Soloist.

## Quick Start & How to Connect

### Step 1 — Create a Spotify App (Client ID)

1. Open the [Spotify Developer Dashboard](https://developer.spotify.com/dashboard) and create an app.
2. Under **Redirect URIs**, add:
   ```text
   http://127.0.0.1:8888/callback
   ```
   (If you change the port in **Settings**, use `http://127.0.0.1:<port>/callback`.)
3. Copy your **Client ID** (no Client Secret is required — SpotyGo uses RFC 8252 OAuth 2.0 PKCE with `S256`).

### Step 2 — Set up Spotify Soloist (Audio Engine)

Soloist unlocks official Spotify DRM and Lossless playback across all Premium accounts.

1. Obtain your personal **Soloist API Key** from the [Spotify Developer Dashboard](https://developer.spotify.com/dashboard).
2. Download the **Soloist** binary for your platform (macOS ARM64 / Windows / Linux).
3. Save your API key once:
   ```bash
   soloist setup-api-key
   ```
4. Place the binary in one of the auto-detected locations (or configure a custom path in **Settings** / `SPOTYGO_SOLOIST_BIN`):
   - **macOS / Linux**: `~/.local/bin/soloist`, `/usr/local/bin/soloist`, next to the `SpotyGo` executable, or anywhere in `PATH`.
   - **Windows**: `%LOCALAPPDATA%\SpotyGo\soloist.exe`, `%USERPROFILE%\.local\bin\soloist.exe`, next to `SpotyGo.exe`, or anywhere in `PATH`.
5. Link Soloist to your account once: start **SpotyGo**, open the Spotify app on a phone or computer in the same network, open **Devices** and choose **SpotyGo (computer name)**.

### Step 3 — Sign in to SpotyGo

Launch **SpotyGo**, paste your **Spotify Client ID** (or set `SPOTYGO_CLIENT_ID`), and click **Sign in with Spotify**. Your browser opens the Spotify consent page and redirects back to `http://127.0.0.1:8888/callback`. Tokens are stored atomically with `0600` permissions in your OS config directory.

## Build & Package

No C compiler, Xcode audio libraries, `pkg-config`, `flac`, `vorbis`, `ogg`, `mpg123`, or MSYS2 required!

Install **Go 1.27+**, **Bun**, and **Wails v3 CLI**:

```bash
go install github.com/wailsapp/wails/v3/cmd/wails3@v3.1.0
```

### macOS (Zero-CGO native)

```bash
wails3 task bindings:generate
cd frontend && bun install --frozen-lockfile && bun run generate && cd ..
CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -tags production,purego -o bin/SpotyGo .
```

### Cross-compile Windows from macOS (Zero-CGO)

```bash
mkdir -p bin
wails3 task windows:resources ARCH=amd64
CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -trimpath -ldflags="-s -w -H windowsgui" -tags production -o bin/SpotyGo.exe .
```

### Linux (Ubuntu / Arch — runtime WebKitGTK 6.0 / GTK4 only)

```bash
wails3 task bindings:generate
cd frontend && bun install --frozen-lockfile && bun run generate && cd ..
CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -tags production,purego -o bin/SpotyGo .
```

### Wake Packaging (`wails.yaml`)

SpotyGo ships with a Wails v3.1 Wake manifest (`wails.yaml`) and app icon (`build/appicon.png`):

```bash
WAILS_EXP_USE_WAKE=1 wails3 config check
WAILS_EXP_USE_WAKE=1 wails3 build --profile release-macos
```

Available profiles: `release-macos` (`bin/SpotyGo.signed.dmg`), `release-windows` (`nsis`), and `release-linux` (`appimage`).

For development with hot reload:

```bash
wails3 task dev
```

## Architecture

```text
SpotyGo/
├── main.go                         # Wails entrypoint + embedded frontend/dist
├── wails.yaml                      # Wails v3.1 Wake config (purego + packaging)
├── Taskfile.yml                    # Bindings & dev task shortcuts
├── build/appicon.png               # 1024x1024 app icon
├── .github/workflows/build.yml     # Zero-CGO CI matrix: macOS, Linux, Windows
├── internal/
│   ├── domain/                     # Pure Go models, ports, and events (stdlib only)
│   ├── storage/                    # Atomic 0600 JSON settings & OAuth token stores
│   ├── soloist/                    # Soloist WebSocket engine + per-OS audio discovery
│   ├── playback/                   # Play queue, track lists, shuffle/repeat, device routing
│   ├── api/                        # OAuth 2.0 PKCE + Spotify Web API + Jam client
│   ├── service/                    # Wails services: Auth, Player, Library, Settings, System
│   └── app/                        # Memory limits, wiring, event bus, window setup
└── frontend/
    └── app/
        ├── app.vue                 # Shell layout, keyboard shortcuts, event wiring
        ├── bindings/               # Auto-generated Wails v3 TypeScript bindings
        ├── composables/            # player/, library/, useI18n, useOptimistic, useWailsEvents
        ├── locales/                # Zero-dependency EN / RU dictionaries
        ├── stores/                 # Pinia stores: auth, player, library, settings
        └── components/             # Home, Sidebar, TopBar, TrackList, Search, Queue, Settings
```

## Keyboard Shortcuts

| Shortcut | Action |
| --- | --- |
| `⌘K` / `Ctrl+K` | Open global command search |
| `Space` | Play / Pause (when not typing in inputs or dialogs) |
| `Enter` (in `⌘K`) | Open full Search results view |
| `Right-Click` on track | Open context menu (playlist, like, queue, radio, share) |

## Local Storage

All files are written atomically with `0600` permissions:

- **macOS**: `~/Library/Application Support/SpotyGo/` (`settings.json`, `oauth_token.json`), library copy `~/Library/Caches/SpotyGo/library/`
- **Linux**: `~/.config/SpotyGo/` (`settings.json`, `oauth_token.json`), library copy `~/.cache/SpotyGo/library/`
- **Windows**: `%APPDATA%\SpotyGo\` (`settings.json`, `oauth_token.json`), log `%LOCALAPPDATA%\SpotyGo\SpotyGo.log`, library copy `%LOCALAPPDATA%\SpotyGo\library\`

Changing only the UI language or image quality applies live without restarting Soloist.
