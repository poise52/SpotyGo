<script setup lang="ts">
import { AudioLines, Disc3, Heart, Music2, Pause, Play, UserRound } from '@lucide/vue'
import TrackContextMenu from '~/components/tracks/TrackContextMenu.vue'
import { Skeleton } from '~/components/ui/skeleton'
import type { Album, Playlist, Track } from '~/bindings/spotygo/internal/domain/models'
import { formatArtists } from '~/utils/format'

const libraryStore = useLibraryStore()
const playerStore = usePlayerStore()
const settingsStore = useSettingsStore()
const { t, formatTrackCount } = useI18n()

type QuickTile =
  | { key: string, kind: 'liked', title: string, imageUrl: string }
  | { key: string, kind: 'playlist', title: string, imageUrl: string, playlist: Playlist }
  | { key: string, kind: 'album', title: string, imageUrl: string, album: Album }

const shortcutHint = computed(() => (settingsStore.isMac ? '⌘K' : 'Ctrl+K'))

const greeting = computed(() => {
  const hour = new Date().getHours()
  if (hour < 6) return t('home.greetingNight')
  if (hour < 12) return t('home.greetingMorning')
  if (hour < 18) return t('home.greetingAfternoon')
  return t('home.greetingEvening')
})

const quickTiles = computed<QuickTile[]>(() => {
  const tiles: QuickTile[] = [
    { key: 'liked', kind: 'liked', title: t('common.likedTracks'), imageUrl: '' },
  ]
  for (const playlist of libraryStore.playlists) {
    if (tiles.length >= 8) break
    tiles.push({
      key: `pl-${playlist.uri}`,
      kind: 'playlist',
      title: playlist.name,
      imageUrl: playlist.imageUrl || '',
      playlist,
    })
  }
  for (const album of libraryStore.albums) {
    if (tiles.length >= 8) break
    tiles.push({
      key: `al-${album.uri}`,
      kind: 'album',
      title: album.name,
      imageUrl: album.imageUrl || '',
      album,
    })
  }
  return tiles
})

const shelfPlaylists = computed(() => libraryStore.playlists.slice(0, 12))
const shelfRecent = computed(() => playerStore.recentlyPlayed.slice(0, 10))
const shelfAlbums = computed(() => libraryStore.albums.slice(0, 12))
const shelfArtists = computed(() => libraryStore.artists.slice(0, 12))

function openTile(tile: QuickTile) {
  if (tile.kind === 'liked') {
    void libraryStore.openLiked()
  } else if (tile.kind === 'playlist') {
    void libraryStore.openPlaylist(tile.playlist)
  } else {
    void libraryStore.openAlbum(tile.album)
  }
}

function playTile(tile: QuickTile) {
  if (tile.kind === 'liked') {
    void libraryStore.openLiked()
  } else if (tile.kind === 'playlist') {
    void playerStore.playContext(tile.playlist.uri)
  } else {
    void playerStore.playContext(tile.album.uri)
  }
}

function playWave() {
  if (playerStore.isWave) {
    void playerStore.togglePlay()
    return
  }
  void playerStore.playWave()
}

function playRecent(track: Track) {
  if (playerStore.isCurrentTrack(track.uri)) {
    void playerStore.togglePlay()
    return
  }
  void playerStore.playTrack(track.uri)
}

function isLiked(uri: string): boolean {
  return Boolean(uri && libraryStore.likedMap[uri])
}
</script>

<template>
  <section class="flex-1 min-w-0 min-h-0 rounded-lg bg-card flex flex-col overflow-hidden">
    <div class="flex-1 min-h-0 overflow-y-auto overflow-x-hidden track-scroll px-6 py-6">
      <div class="flex flex-col gap-8 pb-6">
        <div class="flex flex-col gap-4">
          <h1 class="font-heading text-3xl font-extrabold tracking-tight text-foreground">
            {{ greeting }}
          </h1>

          <button
            type="button"
            class="group w-full rounded-lg bg-primary/12 hover:bg-primary/18 px-5 py-4 flex items-center gap-4 text-left transition-colors cursor-pointer"
            @click="playWave"
          >
            <AudioLines class="size-7 text-primary shrink-0" />
            <span class="min-w-0 flex-1">
              <span class="block font-heading text-lg font-bold text-foreground truncate">{{ t('home.wave') }}</span>
              <span class="block text-sm text-muted-foreground truncate">
                {{ playerStore.isWave ? t('home.wavePlaying') : t('home.waveHint') }}
              </span>
            </span>
            <span class="size-11 rounded-full bg-primary text-primary-foreground flex items-center justify-center shrink-0 group-hover:scale-[1.04] group-active:scale-95 transition-transform duration-150">
              <Pause v-if="playerStore.isWave && playerStore.isPlaying" class="size-5 fill-current" />
              <Play v-else class="size-5 fill-current ml-0.5" />
            </span>
          </button>

          <div
            v-if="libraryStore.loadingLibrary && libraryStore.playlists.length === 0 && libraryStore.albums.length === 0"
            class="grid grid-cols-2 lg:grid-cols-4 gap-2.5"
          >
            <Skeleton v-for="idx in 8" :key="idx" class="h-14 rounded-md" />
          </div>

          <div v-else class="grid grid-cols-2 lg:grid-cols-4 gap-2.5">
            <div
              v-for="tile in quickTiles"
              :key="tile.key"
              role="button"
              tabindex="0"
              class="h-14 rounded-md bg-secondary/70 hover:bg-accent flex items-center gap-3 overflow-hidden relative group cursor-pointer transition-colors"
              @click="openTile(tile)"
              @keydown.enter.prevent="openTile(tile)"
            >
              <div
                v-if="tile.kind === 'liked'"
                class="size-14 bg-primary/15 text-primary flex items-center justify-center shrink-0"
              >
                <Heart class="size-6 fill-current" />
              </div>
              <img
                v-else-if="tile.imageUrl"
                :src="tile.imageUrl"
                :alt="tile.title"
                class="size-14 object-cover shrink-0 bg-accent"
                loading="lazy"
                decoding="async"
              >
              <div
                v-else
                class="size-14 bg-accent text-muted-foreground flex items-center justify-center shrink-0"
              >
                <Disc3 v-if="tile.kind === 'album'" class="size-5" />
                <Music2 v-else class="size-5" />
              </div>

              <span class="text-sm font-semibold text-foreground truncate pr-12 min-w-0 flex-1">
                {{ tile.title }}
              </span>

              <button
                type="button"
                :aria-label="t('common.play')"
                class="size-9 rounded-full bg-primary text-primary-foreground flex items-center justify-center absolute right-2.5 opacity-0 scale-95 group-hover:opacity-100 group-hover:scale-100 focus-visible:opacity-100 focus-visible:scale-100 hover:scale-[1.04] active:scale-95 transition-[opacity,transform] duration-150 cursor-pointer"
                @click.stop="playTile(tile)"
              >
                <Play class="size-4 fill-current ml-0.5" />
              </button>
            </div>
          </div>
        </div>

        <section v-if="shelfRecent.length > 0" class="defer-shelf flex flex-col gap-3">
          <h2 class="font-heading text-xl font-bold tracking-tight text-foreground">
            {{ t('home.recentlyPlayed') }}
          </h2>

          <div class="flex gap-4 overflow-x-auto track-scroll pb-2">
            <TrackContextMenu
              v-for="(track, idx) in shelfRecent"
              :key="`${track.uri}-${idx}`"
              :track="track"
            >
              <div
                role="button"
                tabindex="0"
                class="w-[164px] shrink-0 group rounded-lg bg-secondary/45 hover:bg-secondary p-3 flex flex-col gap-3 transition-colors cursor-pointer"
                @click="playRecent(track)"
                @keydown.enter.prevent="playRecent(track)"
              >
                <div class="relative aspect-square w-full rounded-md overflow-hidden bg-accent">
                  <img
                    v-if="track.album?.imageUrl"
                    :src="track.album.imageUrl"
                    :alt="track.name"
                    class="size-full object-cover"
                    loading="lazy"
                    decoding="async"
                  >
                  <div v-else class="size-full flex items-center justify-center text-muted-foreground">
                    <Music2 class="size-9" />
                  </div>

                  <button
                    type="button"
                    :aria-label="t('common.playTrack')"
                    class="size-10 rounded-full bg-primary text-primary-foreground flex items-center justify-center absolute right-2 bottom-2 opacity-0 translate-y-1.5 group-hover:opacity-100 group-hover:translate-y-0 focus-visible:opacity-100 focus-visible:translate-y-0 hover:scale-[1.05] active:scale-95 transition-[opacity,transform] duration-150 cursor-pointer"
                    @click.stop="playRecent(track)"
                  >
                    <Pause v-if="playerStore.isCurrentTrack(track.uri) && playerStore.isPlaying" class="size-4 fill-current" />
                    <Play v-else class="size-4 fill-current ml-0.5" />
                  </button>
                </div>

                <div class="min-w-0">
                  <div class="flex items-center justify-between gap-1.5">
                    <p
                      :class="[
                        'text-sm font-medium truncate',
                        playerStore.isCurrentTrack(track.uri) ? 'text-primary' : 'text-foreground',
                      ]"
                    >
                      {{ track.name }}
                    </p>
                    <Heart
                      v-if="isLiked(track.uri)"
                      class="size-3.5 text-primary fill-current shrink-0"
                    />
                  </div>
                  <p class="text-xs text-muted-foreground truncate mt-0.5">
                    {{ formatArtists(track.artists) }}
                  </p>
                </div>
              </div>
            </TrackContextMenu>
          </div>
        </section>

        <section v-if="shelfPlaylists.length > 0" class="defer-shelf flex flex-col gap-3">
          <h2 class="font-heading text-xl font-bold tracking-tight text-foreground">
            {{ t('home.yourPlaylists') }}
          </h2>

          <div class="grid grid-cols-2 sm:grid-cols-3 md:grid-cols-4 xl:grid-cols-5 2xl:grid-cols-6 gap-4">
            <div
              v-for="playlist in shelfPlaylists"
              :key="playlist.uri"
              role="button"
              tabindex="0"
              class="group rounded-lg bg-secondary/45 hover:bg-secondary p-3 flex flex-col gap-3 transition-colors cursor-pointer"
              @click="libraryStore.openPlaylist(playlist)"
              @keydown.enter.prevent="libraryStore.openPlaylist(playlist)"
            >
              <div class="relative aspect-square w-full rounded-md overflow-hidden bg-accent">
                <img
                  v-if="playlist.imageUrl"
                  :src="playlist.imageUrl"
                  :alt="playlist.name"
                  class="size-full object-cover"
                  loading="lazy"
                  decoding="async"
                >
                <div v-else class="size-full flex items-center justify-center text-muted-foreground">
                  <Music2 class="size-9" />
                </div>

                <button
                  type="button"
                  :aria-label="t('common.playPlaylist')"
                  class="size-10 rounded-full bg-primary text-primary-foreground flex items-center justify-center absolute right-2 bottom-2 opacity-0 translate-y-1.5 group-hover:opacity-100 group-hover:translate-y-0 focus-visible:opacity-100 focus-visible:translate-y-0 hover:scale-[1.05] active:scale-95 transition-[opacity,transform] duration-150 cursor-pointer"
                  @click.stop="playerStore.playContext(playlist.uri)"
                >
                  <Play class="size-4 fill-current ml-0.5" />
                </button>
              </div>

              <div class="min-w-0">
                <p class="text-sm font-medium text-foreground truncate">
                  {{ playlist.name }}
                </p>
                <p class="text-xs text-muted-foreground truncate tabular-nums mt-0.5">
                  {{ formatTrackCount(playlist.trackCount) }}
                </p>
              </div>
            </div>
          </div>
        </section>

        <section v-if="shelfAlbums.length > 0" class="defer-shelf flex flex-col gap-3">
          <h2 class="font-heading text-xl font-bold tracking-tight text-foreground">
            {{ t('home.savedAlbums') }}
          </h2>

          <div class="grid grid-cols-2 sm:grid-cols-3 md:grid-cols-4 xl:grid-cols-5 2xl:grid-cols-6 gap-4">
            <div
              v-for="album in shelfAlbums"
              :key="album.uri"
              role="button"
              tabindex="0"
              class="group rounded-lg bg-secondary/45 hover:bg-secondary p-3 flex flex-col gap-3 transition-colors cursor-pointer"
              @click="libraryStore.openAlbum(album)"
              @keydown.enter.prevent="libraryStore.openAlbum(album)"
            >
              <div class="relative aspect-square w-full rounded-md overflow-hidden bg-accent">
                <img
                  v-if="album.imageUrl"
                  :src="album.imageUrl"
                  :alt="album.name"
                  class="size-full object-cover"
                  loading="lazy"
                  decoding="async"
                >
                <div v-else class="size-full flex items-center justify-center text-muted-foreground">
                  <Disc3 class="size-9" />
                </div>

                <button
                  type="button"
                  :aria-label="t('common.playAlbum')"
                  class="size-10 rounded-full bg-primary text-primary-foreground flex items-center justify-center absolute right-2 bottom-2 opacity-0 translate-y-1.5 group-hover:opacity-100 group-hover:translate-y-0 focus-visible:opacity-100 focus-visible:translate-y-0 hover:scale-[1.05] active:scale-95 transition-[opacity,transform] duration-150 cursor-pointer"
                  @click.stop="playerStore.playContext(album.uri)"
                >
                  <Play class="size-4 fill-current ml-0.5" />
                </button>
              </div>

              <div class="min-w-0">
                <p class="text-sm font-medium text-foreground truncate">
                  {{ album.name }}
                </p>
                <p class="text-xs text-muted-foreground truncate tabular-nums mt-0.5">
                  <span v-if="album.year">{{ album.year }} · </span>
                  <span>{{ formatArtists(album.artists) }}</span>
                </p>
              </div>
            </div>
          </div>
        </section>

        <section v-if="shelfArtists.length > 0" class="defer-shelf flex flex-col gap-3">
          <h2 class="font-heading text-xl font-bold tracking-tight text-foreground">
            {{ t('home.favoriteArtists') }}
          </h2>

          <div class="grid grid-cols-2 sm:grid-cols-3 md:grid-cols-4 xl:grid-cols-5 2xl:grid-cols-6 gap-4">
            <div
              v-for="artist in shelfArtists"
              :key="artist.uri"
              role="button"
              tabindex="0"
              class="group rounded-lg bg-secondary/45 hover:bg-secondary p-3 flex flex-col gap-3 transition-colors cursor-pointer"
              @click="libraryStore.openArtist(artist)"
              @keydown.enter.prevent="libraryStore.openArtist(artist)"
            >
              <div class="relative aspect-square w-full">
                <div class="size-full rounded-full overflow-hidden bg-accent">
                  <img
                    v-if="artist.imageUrl"
                    :src="artist.imageUrl"
                    :alt="artist.name"
                    class="size-full object-cover"
                    loading="lazy"
                    decoding="async"
                  >
                  <div v-else class="size-full flex items-center justify-center text-muted-foreground">
                    <UserRound class="size-9" />
                  </div>
                </div>

                <button
                  type="button"
                  :aria-label="t('common.playArtist')"
                  class="size-10 rounded-full bg-primary text-primary-foreground flex items-center justify-center absolute right-1 bottom-1 opacity-0 translate-y-1.5 group-hover:opacity-100 group-hover:translate-y-0 focus-visible:opacity-100 focus-visible:translate-y-0 hover:scale-[1.05] active:scale-95 transition-[opacity,transform] duration-150 cursor-pointer"
                  @click.stop="playerStore.playContext(artist.uri)"
                >
                  <Play class="size-4 fill-current ml-0.5" />
                </button>
              </div>

              <div class="min-w-0">
                <p class="text-sm font-medium text-foreground truncate">
                  {{ artist.name }}
                </p>
                <p class="text-xs text-muted-foreground truncate mt-0.5">
                  {{ t('common.artist') }}
                </p>
              </div>
            </div>
          </div>
        </section>

        <div
          v-if="!libraryStore.loadingLibrary && shelfPlaylists.length === 0 && shelfAlbums.length === 0 && shelfArtists.length === 0 && shelfRecent.length === 0"
          class="py-12 flex flex-col items-center justify-center gap-2 text-muted-foreground"
        >
          <Music2 class="size-9 opacity-50" />
          <p class="text-sm">
            {{ t('home.emptyHint', { shortcut: shortcutHint }) }}
          </p>
        </div>
      </div>
    </div>
  </section>
</template>
