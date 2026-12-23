# SpotyGo

**[Русский](README.ru.md)** · [Quick Start](#quick-start--how-to-connect) · [Build from Source](#build-from-source) · [Architecture](#architecture)

A lightweight, fast, **music-only** desktop Spotify client built with **Go**, **Wails v3**, **Nuxt 4 SPA**, and **shadcn-vue**.

SpotyGo strips away podcasts, audiobooks, promo banners, and visual clutter in favor of instant startup, tight memory budgets (~200–220 MB vs ~950 MB for the official Spotify desktop app — **~4.4x lower RAM**), and a crisp obsidian split-panel interface inspired by Spotify Desktop.

![Platforms](https://img.shields.io/badge/platform-macOS%20%7C%20Windows%20%7C%20Linux-1db954)
![Go](https://img.shields.io/badge/Go-1.27+-00ADD8?logo=go&logoColor=white)
![Wails](https://img.shields.io/badge/Wails-v3.1.0-DF0000)

## Highlights

- **Two-Tunnel Audio Architecture**
  - **Spotify Soloist** (recommended): official DRM and **Lossless 24-bit/44.1 kHz** playback over a local WebSocket tunnel.
  - **go-librespot** (`v0.10.8`): instant library, search, context resolution, likes, playlist editing, and optional built-in audio fallback (`audio-toolbox` on macOS, `wasapi` on Windows, `pulseaudio` on Linux).
- **Full Jam Support**: live queue sync (`upcoming` + `previous` via `queue_changed` with context-track fallback), participant list, shareable invite link + pure-SVG QR code, host playback-control toggle, and leave/end actions.
- **Fast Navigation & Search**: `⌘K` / `Ctrl+K` command palette, full tabbed Search view (Tracks / Albums / Artists), Home view with 2×4 quick-access grid and music-only shelves, Back/Forward history stack, and dedicated Artist, Album, Playlist, Liked Songs, and Track Radio views.
- **Right-Click Context Menu**: add/remove from editable playlists, like/unlike, add to queue, launch Track Radio, jump to Artist(s) or Album, and copy Spotify links/URIs.
- **Low-Memory Engineering**: `debug.SetMemoryLimit(24 << 20)`, `debug.SetGCPercent(50)`, `MaxTracks: 150`, default `medium` cover art size, virtualized track tables (`@tanstack/vue-virtual`), `decoding="async"` images, and Nuxt `appManifest`/`payloadExtraction` disabled.
- **Native System Integration**: macOS Now Playing, Linux MPRIS, Windows media controls, per-OS audio output device discovery, and Spotify Connect device switching.
- **Bilingual UI (RU / EN)**: zero-dependency i18n with automatic system detection (`Auto` / `English` / `Русский`) that switches live without restarting playback.

## Quick Start & How to Connect

### Step 1 — Set up Spotify Soloist (Recommended)

Soloist unlocks official Spotify DRM and Lossless playback across all Premium accounts (including accounts where third-party clients hit `AES key error code 1`).

1. Obtain your personal **Soloist API Key** from the [Spotify Developer Dashboard](https://developer.spotify.com/dashboard).
2. Download the **Soloist** binary for your platform (macOS ARM64 / Windows / Linux).
3. Configure your API key once:
   ```bash
   soloist setup-api-key
   ```
   Paste your key on stdin and confirm.
4. Place the binary in one of the auto-detected locations (or set a custom path in **Settings** or `SPOTYGO_SOLOIST_BIN`):
   - **macOS / Linux**: `~/.local/bin/soloist`, `/usr/local/bin/soloist`, next to the `SpotyGo` executable, or anywhere in `PATH`.
   - **Windows**: `%LOCALAPPDATA%\SpotyGo\soloist.exe`, `%USERPROFILE%\.local\bin\soloist.exe`, next to `SpotyGo.exe`, or anywhere in `PATH`.
5. Pair Soloist once via Spotify Connect:
   ```bash
   soloist --pair
   ```
   Select the Soloist device inside the official Spotify app to cache credentials.

### Step 2 — Sign in to SpotyGo

Launch **SpotyGo** and sign in for library, search, and metadata access:

- **Device Auth (`spotify.com/pair`)** — recommended. SpotyGo displays a short pairing code and opens the browser.
- **Zeroconf** — select `SpotyGo` in your official Spotify app on the same local network.

### Alternative — Built-in `go-librespot` Audio Fallback

If you have a legacy Premium account without the `AES key code 1` restriction and prefer not to run Soloist, open **Settings → Audio Backend** and select **`go-librespot`**. SpotyGo will switch playback cleanly to:

- `audio-toolbox` on macOS
- `wasapi` on Windows
- `pulseaudio` on Linux

## Build from Source

Requires **Go 1.27+**, **Bun**, and **Wails v3 CLI**:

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

Install [MSYS2](https://www.msys2.org/) and open the **MINGW64** shell:

```bash
pacman -S --needed mingw-w64-x86_64-gcc mingw-w64-x86_64-pkgconf \
  mingw-w64-x86_64-flac mingw-w64-x86_64-libogg mingw-w64-x86_64-libvorbis mingw-w64-x86_64-mpg123
mkdir -p frontend/dist && touch frontend/dist/.gitkeep
wails3 task bindings:generate
cd frontend && bun install --frozen-lockfile && bun run generate && cd ..
CGO_ENABLED=1 go build -tags production -o bin/SpotyGo.exe .
```

For development with hot reload on any OS:

```bash
wails3 task dev
```

## Architecture

```text
SpotyGo/
├── main.go                         # Wails entrypoint + embedded frontend/dist
├── Taskfile.yml                    # Build, dev, and TS binding generation tasks
├── .github/workflows/build.yml     # CI matrix: macOS, Ubuntu, Windows
├── internal/
│   ├── domain/                     # Pure Go models, ports, and events (stdlib only)
│   ├── storage/                    # Atomic 0600 JSON state & settings stores
│   ├── soloist/                    # Soloist WebSocket engine + per-OS audio discovery
│   ├── spotify/                    # go-librespot metadata/fallback engine
│   ├── api/                        # Library, search, playlists, Connect & Jam client
│   ├── service/                    # Wails-exposed Auth, Player, Library, Settings, System
│   └── app/                        # Memory limits, wiring, event bus, window setup
└── frontend/
    └── app/
        ├── app.vue                 # Shell layout, keyboard shortcuts, event wiring
        ├── bindings/               # Auto-generated Wails v3 TypeScript bindings
        ├── composables/            # useI18n, usePlayerProgress, useWailsEvents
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

## Settings Storage

Preferences are persisted atomically with `0600` permissions in your OS config directory:

- **macOS**: `~/Library/Application Support/SpotyGo/settings.json`
- **Linux**: `~/.config/SpotyGo/settings.json`
- **Windows**: `%APPDATA%\SpotyGo\settings.json`

Changing only the UI language applies immediately without restarting Soloist or the metadata daemon.
