# SpotyGo DESIGN.md

## Discovery Context

- **Artifact type:** Native macOS music-only desktop player (`Wails v3 + Nuxt 4 SPA`).
- **Audience & purpose:** Personal desktop Spotify listener seeking instant startup, minimal memory footprint, and zero podcast/audiobook/promo clutter.
- **Primary action:** Find and play music immediately (`⌘K` search, playlist navigation, one-click track playback, zero-polling seek bar).
- **Reference grammar:** Spotify Desktop / Spotifast — split dark floating panels separated by crisp outer gutters, compact top bar integrated into macOS hidden-inset titlebar, pinned left library, scrolling track table, fixed bottom transport bar.
- **Brand adjectives:** Fast, restrained, tactile, music-first, native.
- **Aesthetic essence:** Obsidian split-panel precision.

## Aesthetic Commitment & Signature Move

- **Committed aesthetic:** Utility-first dark desktop studio modeled directly on Spotify Desktop / Spotifast without decorative fluff, hero banners, promo cards, or podcast tabs.
- **Signature move:** Split `8px`-radius elevated dark panels floating over an obsidian canvas with `8px` gutters, paired with a centered macOS titlebar search pill (`⌘K`) and a zero-polling `requestAnimationFrame` seek bar synced strictly by Wails Events.

## Typography System

- **Display / Headings:** `Plus Jakarta Sans` (weights `600`, `700`, `800`) — tight geometric headings for playlist titles, library label, and auth wordmark.
- **Body / Controls:** `DM Sans` (weights `400`, `500`, `600`) — clean high-legibility UI face for track lists, artists, and controls.
- **Numerals:** `tabular-nums` applied to track indices, counts, and timestamps so values never jitter during playback.
- **Deliberate exclusions:** No `Inter`, `Roboto`, `Arial`, or `system-ui` as the primary face.
- **Scale:** Compact dense desktop ratio suited to audio tools (`11px` timestamps/keycaps floor, `12px` secondary metadata, `14px` primary rows/controls, `16px` section labels, `30-36px` playlist title).

## Color System (OKLCH, Dark Mode Designed)

Dark mode is designed by lightness steps, never inverted from light mode and never pure `#000`/`#FFF`:

| Token | Value | Role |
| --- | --- | --- |
| `--background` | `oklch(0.115 0 0)` | Outer obsidian frame, gutters, bottom player backdrop |
| `--card` / `--sidebar` | `oklch(0.175 0 0)` | Primary elevated panels (sidebar, main track view, search pill) |
| `--popover` | `oklch(0.205 0 0)` | Command dialog & toast popover surface |
| `--muted` | `oklch(0.22 0 0)` | Slider tracks, subtle skeletons |
| `--secondary` | `oklch(0.235 0 0)` | Hover pills, cover placeholders, header wash |
| `--accent` | `oklch(0.245 0 0)` | Active sidebar item and row hover surface |
| `--foreground` | `oklch(0.955 0 0)` | Off-white primary text |
| `--muted-foreground` | `oklch(0.72 0 0)` | Secondary metadata (artist, album, duration, icons) |
| `--primary` | `oklch(0.725 0.195 147)` | Signature Spotify green accent (FAB, active track, active toggles, slider hover) |
| `--primary-foreground` | `oklch(0.12 0 0)` | High-contrast dark ink on green accent |
| `--destructive` | `oklch(0.64 0.21 25)` | Error states |
| `--border` | `oklch(1 0 0 / 8%)` | Light hairline panel dividers |
| `--input` | `oklch(1 0 0 / 12%)` | Subtle control outlines |
| `--ring` | `oklch(0.725 0.195 147)` | Visible keyboard focus ring |

Roughly 60% obsidian/panel neutrals, 30% elevated surfaces and off-white typography, 10% (or less) green accent reserved strictly for playback emphasis.

## Layout, Spacing, Radius & Elevation

- **Base unit:** `4px` (`8px` gutters between outer frame, sidebar, and main panel).
- **Radii:** Two-step scale — `8px` (`rounded-lg`) for floating panels, `4px–6px` (`rounded`/`rounded-md`) for rows and cover art, full pill (`rounded-full`) strictly for circular Play FAB, transport button, and search trigger pill.
- **Elevation:** Lightness stepping only (`0.115` → `0.175` → `0.205` → `0.245`). No stacked border + diffuse drop shadow on cards.
- **Shell structure:**
  - Top bar (`48px`, draggable macOS inset header with `80px` traffic-light clearance, centered `⌘K` search pill, right user pill + logout).
  - Middle split row (`AppSidebar` fixed `264px` + `TrackList` flexible main view inside `ScrollArea`).
  - Bottom fixed transport bar (`84px` `PlayerBar`: left track info, center transport + `rAF` seek slider, right device indicator + mute/volume slider).

## Craft Layer Decisions

- **Components & states:** Every interactive button, sidebar item, track row, slider, and search item covers default, hover, active, disabled, loading (`Skeleton` / `Loader2`), empty, and keyboard `focus-visible` states. Font weight stays constant on hover/selected to prevent layout shift.
- **Motion:** Under `150–200ms`, `transform` and `opacity` only (slight scale on Play FAB hover/active, opacity reveal on track queue button and slider thumb). `@media (prefers-reduced-motion: reduce)` removes transforms and transitions. No bouncing or pulsing dots.
- **Iconography:** Unified `@lucide/vue` icon set with consistent stroke weight and accessible `aria-label` on every icon-only button.
- **Accessibility:** Full keyboard operability (`⌘K`/`Ctrl+K` search dialog, `Space` play/pause outside inputs, arrow-key navigation + `Enter`/`Esc` in search), minimum `28–36px` targets, visible green focus rings (`box-shadow`), `tabular-nums` alignment, and icon/position indicators paired with color so active track is clear even in grayscale.

## Slop-Audit Result

- **Color:** Pass (no indigo/violet gradients, no gradient text, no neon glows, neutral obsidian + single green accent).
- **Typography:** Pass (`Plus Jakarta Sans` + `DM Sans`, zero `Inter`/`Roboto`/`system-ui`, `tabular-nums` on numbers, readable contrast).
- **Layout:** Pass (authentic split-panel music workspace, zero nested card stacks, zero marketing/promo clutter, single signature move).
- **Dark mode:** Pass (elevation via OKLCH lightness steps, near-black canvas, off-white foreground).
- **Accessibility & Motion:** Pass (`focus-visible` rings, `aria-label` on icon buttons, `prefers-reduced-motion` honored, transform/opacity only).

## Changelog

- `2026-12-23`: Initial `DESIGN.md` created alongside Step 4.2B SpotyGo macOS UI implementation.
