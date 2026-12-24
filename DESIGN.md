# SpotyGo DESIGN.md

## Discovery Context

- **Artifact type:** Native macOS music-only desktop player (`Wails v3 + Nuxt 4 SPA`).
- **Audience & purpose:** Personal desktop Spotify listener seeking instant startup, minimal memory footprint, and zero podcast/audiobook/promo clutter.
- **Primary action:** Find and play music immediately (`⌘K` search, full search results view, library filter pills, history navigation, one-click playback, queue panel, zero-polling seek bar).
- **Reference grammar:** Spotify Desktop / Spotifast — split dark floating panels separated by crisp outer gutters, compact top bar integrated into macOS hidden-inset titlebar, pinned left library, flexible main panel (collections or full search), optional right queue panel, fixed bottom transport bar with active Jam strip.
- **Brand adjectives:** Fast, restrained, tactile, music-first, native.
- **Aesthetic essence:** Obsidian split-panel precision.

## Aesthetic Commitment & Signature Move

- **Committed aesthetic:** Utility-first dark desktop studio modeled directly on Spotify Desktop / Spotifast without decorative fluff, hero banners, promo cards, or podcast tabs.
- **Signature move:** Split `8px`-radius elevated dark panels floating over an obsidian canvas with `8px` gutters, paired with a traffic-light-safe macOS titlebar with `<` `>` navigation and centered `⌘K` search pill, a virtualized track table, a collapsible right queue panel, and a zero-polling `requestAnimationFrame` seek bar synced strictly by Wails Events.

## Typography System

- **Display / Headings:** `Plus Jakarta Sans` (weights `600`, `700`, `800`) — tight geometric headings for playlist/album/artist titles, library label, and auth wordmark.
- **Body / Controls:** `DM Sans` (weights `400`, `500`, `600`) — clean high-legibility UI face for track lists, artists, queue items, and settings controls.
- **Numerals:** `tabular-nums` applied to track indices, counts, durations, volume percentages, Soloist expiry days, and timestamps so values never jitter.
- **Deliberate exclusions:** No `Inter`, `Roboto`, `Arial`, or `system-ui` as the primary face.
- **Scale:** Compact dense desktop ratio suited to audio tools (`11px` timestamps/keycaps/badges floor, `12px` secondary metadata, `14px` primary rows/controls, `16px` section labels, `30-36px` collection title).

## Color System (OKLCH, Dark Mode Designed)

Dark mode is designed by lightness steps, never inverted from light mode and never pure `#000`/`#FFF`:

| Token | Value | Role |
| --- | --- | --- |
| `--background` | `oklch(0.115 0 0)` | Outer obsidian frame, gutters, bottom player backdrop |
| `--card` / `--sidebar` | `oklch(0.175 0 0)` | Primary elevated panels (sidebar, main view, queue panel, search pill) |
| `--popover` | `oklch(0.205 0 0)` | Command dialog, Connect devices popover, & toast surface |
| `--muted` | `oklch(0.22 0 0)` | Slider tracks, subtle skeletons |
| `--secondary` | `oklch(0.235 0 0)` | Hover pills, cover placeholders, header wash, form controls |
| `--accent` | `oklch(0.245 0 0)` | Active sidebar item and row hover surface |
| `--foreground` | `oklch(0.955 0 0)` | Off-white primary text |
| `--muted-foreground` | `oklch(0.72 0 0)` | Secondary metadata (artist, album, duration, icons) |
| `--primary` | `oklch(0.725 0.195 147)` | Signature Spotify green accent (Play FAB, active track, liked heart, active Jam strip, active toggles, slider hover) |
| `--primary-foreground` | `oklch(0.12 0 0)` | High-contrast dark ink on green accent |
| `--destructive` | `oklch(0.64 0.21 25)` | Error and expired status states |
| `--border` | `oklch(1 0 0 / 8%)` | Light hairline panel dividers |
| `--input` | `oklch(1 0 0 / 12%)` | Subtle control outlines |
| `--ring` | `oklch(0.725 0.195 147)` | Visible keyboard focus ring |

Roughly 60% obsidian/panel neutrals, 30% elevated surfaces and off-white typography, 10% (or less) green accent reserved strictly for playback emphasis.

## Layout, Spacing, Radius & Elevation

- **Base unit:** `4px` (`8px` gutters between outer frame, sidebar, main panel, and queue panel).
- **Radii:** Two-step scale — `8px` (`rounded-lg`) for floating panels, `4px–6px` (`rounded`/`rounded-md`) for rows and cover art, full pill (`rounded-full`) strictly for circular Play FAB, artist avatars, filter pills, transport buttons, and search trigger pill.
- **Elevation:** Lightness stepping only (`0.115` → `0.175` → `0.205` → `0.245`). No stacked border + diffuse drop shadow on cards.
- **Shell structure:**
  - `TopBar` (`48px`, draggable macOS inset header with `88px` traffic-light clearance, `<` `>` navigation history + Home shortcut, centered `⌘K` search pill reflecting active query, right concise user pill + Settings gear + logout).
  - Middle split row:
    - `AppSidebar` (`264px`) with music-only filter pills (`Все`, `Плейлисты`, `Альбомы`, `Артисты`), pinned «Любимые треки», playlists, saved albums, and followed artists.
    - Flexible main panel: `HomeView` (greeting, My Wave banner, 2×4 quick-access grid, playlists/popular on Spotify/recent/albums/artists shelves), `TrackList` (`'liked' | 'playlist' | 'album' | 'artist'`, virtualized rows, clickable artist/album navigation, inline Heart like toggle), OR `SearchView` (tabbed full search with top result card, tracks, album grid, and circular artist cards).
    - Collapsible `QueuePanel` (`296px`, toggled from PlayerBar or Jam strip) with `Очередь` / `Недавно прослушано` tabs, Jam header/members/invite QR (`uqr` pure SVG path)/control switch, «Сейчас играет», and clickable «Далее» upcoming tracks from Soloist `queue_changed` with context tracks fallback.
  - Bottom fixed transport bar (`PlayerBar`, `84px` transport row with clickable track/artist links, right-click `TrackContextMenu`, inline Heart toggle, zero-polling `rAF` seek slider, Queue toggle, Connect Devices popover, mute/volume slider, plus slim `24px` green Jam banner when `isJam` is active).
  - Mini player (`MiniPlayer`, separate always-on-top frameless `300×316` window at `/?window=mini`): it replaces the main window, whose WebView is unloaded, and closing it brings the main window back on the same page. Large cover on a card tinted from the cover colour, marquee title (WAAPI `transform`, holds `4s` at the start, static under reduced motion), green device line, Heart toggle; hovering reveals volume, shuffle, transport, repeat, share, and the stacked seek bar.
  - Overlays & Menus: `TrackContextMenu` (right-click menu on tracks across `TrackList`, `SearchView`, `QueuePanel`, `HomeView`, and `PlayerBar` for playlist add/remove, like, queue, track radio, artist/album navigation, and share link/URI), `SearchCommand` (`⌘K`/`Ctrl+K` quick palette navigating to Artist/Album views and opening `SearchView` on Enter or footer action), and `SettingsDialog` (language switcher, Spotify Web API Client ID + loopback redirect URI/port, CoreAudio/hardware output device, exclusive mode, volume normalization, cover quality, Soloist path & expiry badge).
  - Auth surface: `AuthScreen` (pre-login `EN / RU` switcher, Spotify Client ID field, copyable PKCE `Redirect URI`, Dashboard link, Soloist readiness indicator).

## Performance & Memory Optimizations

- **Pure Go Zero-CGO binary:** `go-librespot` and all C audio libraries removed; metadata/library/search run over `net/http` against Spotify Web API v1 with RFC 8252 OAuth 2.0 PKCE, while official Soloist handles DRM + Lossless playback (`~12 MiB` macOS binary / `~6.3 MiB` `.dmg`, Wake `wails.yaml` packaging).
- **Backend RAM caps:** `debug.SetMemoryLimit(64 << 20)` and `debug.SetGCPercent(50)` in `internal/app/app.go`.
- **Metadata & artwork:** Default `ImageSize = "medium"` (user-configurable to `small`/`medium`/`large` in Settings) and Soloist cover selection prioritizing `default -> medium -> small -> large` to curb texture memory.
- **SPA footprint:** `experimental: { appManifest: false, payloadExtraction: false }` in `nuxt.config.ts`.
- **DOM & GPU efficiency:** Track rows in `TrackList` are virtualized via `@tanstack/vue-virtual` (`useVirtualizer`, fixed `56px` row height, `overscan: 8`) inside a slim-scrollbar native viewport; all cover/avatar `<img>` elements use `decoding="async"` (and `loading="lazy"` for list/grid items).

## Craft Layer Decisions

- **Components & states:** Every interactive button, filter pill, sidebar item, track row, card, slider, switch, select, popover, and search item covers default, hover, active, disabled, loading (`Skeleton` / `Loader2`), empty, and keyboard `focus-visible` states. Font weight stays constant on hover/selected to prevent layout shift.
- **Motion:** Under `150–200ms`, `transform` and `opacity` only (slight scale on Play FAB hover/active, reveal on row Heart/Queue controls and Play FABs). `@media (prefers-reduced-motion: reduce)` removes transforms and transitions.
- **Iconography:** Unified `@lucide/vue` icon set with consistent stroke weight and accessible `aria-label` on every icon-only button.
- **Accessibility:** Full keyboard operability (`⌘K`/`Ctrl+K` search dialog, `Space` play/pause outside inputs/selects/modals, arrow-key navigation + `Enter`/`Esc` in search), minimum `28–36px` targets, visible green focus rings (`box-shadow`), semantic `tablist`/`tab` and `button` elements, `tabular-nums` alignment, and icon/position indicators paired with color so active/liked states are clear even in grayscale.

## Slop-Audit Result

- **Color:** Pass (no indigo/violet gradients, no gradient text, no neon glows, neutral obsidian + single green accent).
- **Typography:** Pass (`Plus Jakarta Sans` + `DM Sans`, zero `Inter`/`Roboto`/`system-ui`, `tabular-nums` on numbers, readable contrast).
- **Layout:** Pass (authentic split-panel music workspace, zero nested card stacks, zero podcast/marketing/promo clutter, clear visual hierarchy).
- **Dark mode:** Pass (elevation via OKLCH lightness steps, near-black canvas, off-white foreground).
- **Accessibility & Motion:** Pass (`focus-visible` rings, `aria-label` on icon buttons, `prefers-reduced-motion` honored, transform/opacity only).

## Changelog

- `2026-12-23`: Initial `DESIGN.md` created alongside Step 4.2B SpotyGo macOS UI implementation.
- `2026-12-23`: SpotyGo v2 upgrade — added traffic-light-safe `TopBar` history navigation + Settings trigger, music-only `AppSidebar` filter pills (playlists/albums/artists), virtualized `TrackList` with artist/album views + clickable navigation + inline likes, full `SearchView`, collapsible `QueuePanel` + active Jam banner, Connect Devices popover, `SettingsDialog`, and documented Go/SPA/DOM RAM optimizations.
- `2026-12-23`: SpotyGo v2.1 upgrade — added Spotify-style `HomeView` (greeting, 2×4 quick-access grid, music-only shelves), tabbed `QueuePanel` (`Очередь` / `Недавно прослушано`) with Jam participant avatars, pure-SVG QR invite card (`uqr`), control switch, and context tracks fallback, right-click `TrackContextMenu` across all track surfaces, and `'radio'` view support in `TrackList`.
- `2026-12-23`: SpotyGo v3.0 upgrade — migrated to 100% Pure Go Zero-CGO Spotify Web API (OAuth 2.0 PKCE + Soloist), redesigned `AuthScreen` with Client ID input, copyable loopback Redirect URI, `EN/RU` toggle, and Soloist readiness badge, updated `SettingsDialog` with Spotify Web API section (removed `go-librespot` backend selector), merged Web API + Soloist recently played history, and updated RAM/binary metrics (`12 MiB` / `20 MiB` Go limit).
