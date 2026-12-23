<script setup lang="ts">
import {
  Clock,
  Disc3,
  Heart,
  ListPlus,
  Music2,
  Pause,
  Play,
  Radio,
  Shuffle,
  UserRound,
  Volume2,
} from '@lucide/vue'
import { useVirtualizer } from '@tanstack/vue-virtual'
import TrackContextMenu from '~/components/tracks/TrackContextMenu.vue'
import { Skeleton } from '~/components/ui/skeleton'
import type { Track } from '~/bindings/spotygo/internal/domain/models'
import { formatArtists, formatDuration } from '~/utils/format'

const libraryStore = useLibraryStore()
const playerStore = usePlayerStore()
const { t, formatTrackCount } = useI18n()

const scrollParentRef = ref<HTMLElement | null>(null)

const isLikedView = computed(() => libraryStore.activeView === 'liked')
const isAlbumView = computed(() => libraryStore.activeView === 'album')
const isArtistView = computed(() => libraryStore.activeView === 'artist')
const isRadioView = computed(() => libraryStore.activeView === 'radio')

const activePlaylistUri = computed(() =>
  libraryStore.activeView === 'playlist' ? libraryStore.activePlaylist?.uri : undefined,
)
const canEditActivePlaylist = computed(
  () => libraryStore.activeView === 'playlist' && Boolean(libraryStore.activePlaylist?.canEdit),
)

const headerTitle = computed(() => {
  if (isLikedView.value) return t('common.likedTracks')
  if (isAlbumView.value) return libraryStore.activeAlbum?.name || t('common.album')
  if (isArtistView.value) return libraryStore.activeArtist?.name || t('common.artist')
  if (isRadioView.value) return libraryStore.radioSeedTrack?.name || t('common.radio')
  return libraryStore.activePlaylist?.name || t('common.playlist')
})

const headerLabel = computed(() => {
  if (isLikedView.value) return t('common.collection')
  if (isAlbumView.value) return t('common.album')
  if (isArtistView.value) return t('common.artist')
  if (isRadioView.value) return t('common.trackRadio')
  return t('common.playlist')
})

const headerDescription = computed(() => {
  if (libraryStore.activeView === 'playlist') {
    return libraryStore.activePlaylist?.description || ''
  }
  return ''
})

const headerOwner = computed(() => {
  if (libraryStore.activeView === 'playlist') {
    return libraryStore.activePlaylist?.owner || ''
  }
  return ''
})

const headerCover = computed(() => {
  if (isAlbumView.value) return libraryStore.activeAlbum?.imageUrl || ''
  if (isArtistView.value) return libraryStore.activeArtist?.imageUrl || ''
  if (isRadioView.value) return libraryStore.radioSeedTrack?.album?.imageUrl || ''
  if (libraryStore.activeView === 'playlist') return libraryStore.activePlaylist?.imageUrl || ''
  return ''
})

const radioSeedArtists = computed(() =>
  isRadioView.value ? (libraryStore.radioSeedTrack?.artists ?? []) : [],
)

const albumYear = computed(() => (isAlbumView.value ? (libraryStore.activeAlbum?.year || 0) : 0))
const albumArtists = computed(() => (isAlbumView.value ? (libraryStore.activeAlbum?.artists ?? []) : []))
const displayedCount = computed(() => libraryStore.totalTracks || libraryStore.tracks.length)

const isCurrentContextActive = computed(() => {
  if (!libraryStore.tracks.length) return false
  if (libraryStore.activeContextUri && playerStore.state.contextUri === libraryStore.activeContextUri) {
    return true
  }
  return libraryStore.tracks.some(tr => playerStore.isCurrentTrack(tr.uri))
})

const isCurrentContextPlaying = computed(() => isCurrentContextActive.value && playerStore.isPlaying)

const rowVirtualizer = useVirtualizer(
  computed(() => ({
    count: libraryStore.tracks.length,
    getScrollElement: () => scrollParentRef.value,
    estimateSize: () => 56,
    overscan: 8,
  })),
)

const virtualRows = computed(() =>
  rowVirtualizer.value.getVirtualItems().flatMap((v) => {
    const track = libraryStore.tracks[v.index]
    if (!track) return []
    return [{
      key: `${track.uri}-${v.index}`,
      index: v.index,
      start: v.start,
      size: v.size,
      track,
    }]
  }),
)

watch(
  () => [libraryStore.activeView, libraryStore.activeContextUri],
  () => {
    if (scrollParentRef.value) {
      scrollParentRef.value.scrollTop = 0
    }
  },
)

function playRow(track: Track) {
  if (playerStore.isCurrentTrack(track.uri)) {
    playerStore.togglePlay()
    return
  }
  if (libraryStore.activeView === 'playlist' || libraryStore.activeView === 'album') {
    void playerStore.play(track.uri, libraryStore.activeContextUri)
    return
  }
  void playerStore.playTracks(libraryStore.tracks.map(tr => tr.uri), track.uri)
}

function playHeaderAction() {
  if (isCurrentContextActive.value) {
    playerStore.togglePlay()
    return
  }
  if (libraryStore.activeView === 'playlist' && activePlaylistUri.value) {
    const first = libraryStore.tracks[0]
    if (first) {
      void playerStore.play(first.uri, activePlaylistUri.value)
    } else {
      void playerStore.play(activePlaylistUri.value, activePlaylistUri.value)
    }
    return
  }
  if (libraryStore.activeView === 'album' && libraryStore.activeContextUri) {
    void playerStore.play(
      libraryStore.tracks[0]?.uri || libraryStore.activeContextUri,
      libraryStore.activeContextUri,
    )
    return
  }
  const first = libraryStore.tracks[0]
  if (!first) return
  void playerStore.playTracks(libraryStore.tracks.map(tr => tr.uri), first.uri)
}

function isLiked(uri: string): boolean {
  return Boolean(uri && libraryStore.likedMap[uri])
}
</script>

<template>
  <section class="flex-1 min-w-0 min-h-0 rounded-lg bg-card flex flex-col overflow-hidden">
    <div ref="scrollParentRef" class="flex-1 min-h-0 overflow-y-auto overflow-x-hidden track-scroll">
      <div class="px-6 pt-6 pb-5 flex items-end gap-5 bg-gradient-to-b from-secondary/70 to-card">
        <div
          :class="[
            'size-[152px] shrink-0 overflow-hidden flex items-center justify-center',
            isArtistView ? 'rounded-full' : 'rounded-md',
            isLikedView ? 'bg-primary/15 text-primary' : 'bg-secondary text-muted-foreground',
          ]"
        >
          <Heart v-if="isLikedView" class="size-16 fill-current" />
          <img
            v-else-if="headerCover"
            :src="headerCover"
            :alt="headerTitle"
            class="size-full object-cover"
            decoding="async"
          >
          <UserRound v-else-if="isArtistView" class="size-16" />
          <Radio v-else-if="isRadioView" class="size-16" />
          <Disc3 v-else-if="isAlbumView" class="size-16" />
          <Music2 v-else class="size-16" />
        </div>

        <div class="min-w-0 flex-1 flex flex-col gap-2 pb-1">
          <span class="text-xs font-semibold uppercase tracking-wider text-muted-foreground">
            {{ headerLabel }}
          </span>
          <h1 class="font-heading text-3xl sm:text-4xl font-extrabold tracking-tight leading-tight text-foreground line-clamp-2">
            {{ headerTitle }}
          </h1>
          <p
            v-if="headerDescription"
            class="text-sm text-muted-foreground line-clamp-2 max-w-[65ch]"
          >
            {{ headerDescription }}
          </p>
          <p class="text-sm text-muted-foreground tabular-nums flex flex-wrap items-center gap-x-1">
            <template v-if="isAlbumView && albumArtists.length > 0">
              <template v-for="(artist, idx) in albumArtists" :key="artist.uri || idx">
                <button
                  v-if="artist.uri"
                  type="button"
                  class="text-foreground font-medium hover:underline cursor-pointer"
                  @click="libraryStore.openArtist(artist)"
                >
                  {{ artist.name }}
                </button>
                <span v-else class="text-foreground font-medium">{{ artist.name }}</span>
                <span v-if="idx < albumArtists.length - 1">,</span>
              </template>
              <span> · </span>
            </template>
            <template v-if="isRadioView && radioSeedArtists.length > 0">
              <template v-for="(artist, idx) in radioSeedArtists" :key="artist.uri || idx">
                <button
                  v-if="artist.uri"
                  type="button"
                  class="text-foreground font-medium hover:underline cursor-pointer"
                  @click="libraryStore.openArtist(artist)"
                >
                  {{ artist.name }}
                </button>
                <span v-else class="text-foreground font-medium">{{ artist.name }}</span>
                <span v-if="idx < radioSeedArtists.length - 1">,</span>
              </template>
              <span> · </span>
            </template>
            <template v-if="isAlbumView && albumYear > 0">
              <span>{{ albumYear }}</span>
              <span> · </span>
            </template>
            <template v-if="headerOwner">
              <span class="text-foreground font-medium">{{ headerOwner }}</span>
              <span> · </span>
            </template>
            <span v-if="isArtistView">{{ t('tracklist.popularTracks', { count: displayedCount }) }}</span>
            <span v-else>{{ formatTrackCount(displayedCount) }}</span>
          </p>
        </div>
      </div>

      <div class="px-6 py-4 flex items-center gap-4">
        <button
          type="button"
          :disabled="libraryStore.tracks.length === 0 && !isCurrentContextActive && !activePlaylistUri"
          :aria-label="t('common.play')"
          class="size-[52px] rounded-full bg-primary text-primary-foreground flex items-center justify-center hover:scale-[1.03] active:scale-95 transition-transform duration-150 disabled:opacity-40 disabled:pointer-events-none cursor-pointer"
          @click="playHeaderAction"
        >
          <Pause v-if="isCurrentContextPlaying" class="size-6 fill-current" />
          <Play v-else class="size-6 fill-current ml-0.5" />
        </button>

        <button
          type="button"
          :aria-label="t('common.shuffle')"
          :class="[
            'size-9 rounded-full flex items-center justify-center transition-colors cursor-pointer',
            playerStore.state.shuffle
              ? 'text-primary bg-primary/10'
              : 'text-muted-foreground hover:text-foreground hover:bg-accent',
          ]"
          @click="playerStore.toggleShuffle()"
        >
          <Shuffle class="size-5" />
        </button>
      </div>

      <div class="px-4 pb-6">
        <div class="sticky top-0 z-10 bg-card grid grid-cols-[40px_1fr_minmax(120px,0.55fr)_124px] gap-3 items-center px-3 py-2 border-b border-border text-xs font-medium text-muted-foreground uppercase tracking-wider">
          <span class="text-right">#</span>
          <span>{{ t('tracklist.columnTitle') }}</span>
          <span>{{ t('tracklist.columnAlbum') }}</span>
          <span class="flex justify-end pr-1">
            <Clock class="size-4" />
          </span>
        </div>

        <template v-if="libraryStore.loadingTracks">
          <div
            v-for="idx in 10"
            :key="idx"
            class="grid grid-cols-[40px_1fr_minmax(120px,0.55fr)_124px] gap-3 items-center px-3 h-14"
          >
            <Skeleton class="h-4 w-5 justify-self-end" />
            <div class="flex items-center gap-3 min-w-0">
              <Skeleton class="size-10 rounded-sm shrink-0" />
              <div class="space-y-1.5 flex-1 min-w-0">
                <Skeleton class="h-3.5 w-2/5" />
                <Skeleton class="h-3 w-1/4" />
              </div>
            </div>
            <Skeleton class="h-3.5 w-3/5" />
            <Skeleton class="h-3.5 w-10 justify-self-end" />
          </div>
        </template>

        <div
          v-else-if="libraryStore.tracks.length === 0"
          class="py-16 px-4 flex flex-col items-center justify-center gap-3 text-muted-foreground text-center"
        >
          <Music2 class="size-10 opacity-60" />
          <p class="text-sm max-w-md">
            {{ libraryStore.playlistRestricted ? t('tracklist.playlistRestricted') : t('tracklist.empty') }}
          </p>
        </div>

        <div
          v-else
          class="mt-1 relative w-full"
          :style="{ height: `${rowVirtualizer.getTotalSize()}px` }"
        >
          <TrackContextMenu
            v-for="row in virtualRows"
            :key="row.key"
            :track="row.track"
            :playlist-uri="activePlaylistUri"
            :can-remove-from-playlist="canEditActivePlaylist"
          >
            <div
              class="grid grid-cols-[40px_1fr_minmax(120px,0.55fr)_124px] gap-3 items-center px-3 rounded-md group hover:bg-accent/70 transition-colors cursor-default"
              :style="{
                position: 'absolute',
                top: 0,
                left: 0,
                width: '100%',
                height: `${row.size}px`,
                transform: `translateY(${row.start}px)`,
              }"
              @dblclick="playRow(row.track)"
            >
              <div class="w-10 flex items-center justify-end">
                <div class="flex items-center justify-end group-hover:hidden group-focus-within:hidden">
                  <Volume2
                    v-if="playerStore.isCurrentTrack(row.track.uri) && playerStore.isPlaying"
                    class="size-4 text-primary"
                  />
                  <span
                    v-else
                    :class="[
                      'text-sm tabular-nums',
                      playerStore.isCurrentTrack(row.track.uri) ? 'text-primary' : 'text-muted-foreground',
                    ]"
                  >
                    {{ row.index + 1 }}
                  </span>
                </div>

                <button
                  type="button"
                  :aria-label="t('common.playTrack')"
                  class="hidden group-hover:flex group-focus-within:flex size-7 items-center justify-center rounded text-foreground cursor-pointer"
                  @click="playRow(row.track)"
                >
                  <Pause
                    v-if="playerStore.isCurrentTrack(row.track.uri) && playerStore.isPlaying"
                    class="size-4 fill-current"
                  />
                  <Play v-else class="size-4 fill-current ml-0.5" />
                </button>
              </div>

              <div class="flex items-center gap-3 min-w-0">
                <img
                  v-if="row.track.album?.imageUrl"
                  :src="row.track.album.imageUrl"
                  :alt="row.track.album?.name || row.track.name"
                  class="size-10 rounded-sm object-cover shrink-0 bg-secondary"
                  loading="lazy"
                  decoding="async"
                >
                <div
                  v-else
                  class="size-10 rounded-sm bg-secondary text-muted-foreground flex items-center justify-center shrink-0"
                >
                  <Music2 class="size-4" />
                </div>

                <div class="min-w-0 flex-1">
                  <p
                    :class="[
                      'text-sm font-medium truncate',
                      playerStore.isCurrentTrack(row.track.uri) ? 'text-primary' : 'text-foreground',
                    ]"
                  >
                    {{ row.track.name }}
                  </p>
                  <p class="text-xs text-muted-foreground truncate">
                    <template v-if="row.track.artists?.length">
                      <template v-for="(artist, idx) in row.track.artists" :key="artist.uri || idx">
                        <button
                          v-if="artist.uri"
                          type="button"
                          class="hover:underline hover:text-foreground cursor-pointer transition-colors"
                          @click.stop="libraryStore.openArtist(artist)"
                        >
                          {{ artist.name }}
                        </button>
                        <span v-else>{{ artist.name }}</span>
                        <span v-if="idx < row.track.artists.length - 1">, </span>
                      </template>
                    </template>
                    <span v-else>{{ formatArtists(row.track.artists) }}</span>
                  </p>
                </div>
              </div>

              <div class="min-w-0">
                <button
                  v-if="row.track.album?.uri && row.track.album?.name"
                  type="button"
                  class="max-w-full text-sm text-muted-foreground hover:text-foreground hover:underline truncate text-left cursor-pointer transition-colors"
                  @click.stop="libraryStore.openAlbum(row.track.album)"
                >
                  {{ row.track.album.name }}
                </button>
                <span v-else class="text-sm text-muted-foreground truncate block">
                  {{ row.track.album?.name }}
                </span>
              </div>

              <div class="flex items-center justify-end gap-1">
                <button
                  type="button"
                  :aria-label="isLiked(row.track.uri) ? t('tracklist.unlike') : t('tracklist.like')"
                  :class="[
                    'size-7 rounded flex items-center justify-center transition-[opacity,color] cursor-pointer',
                    isLiked(row.track.uri)
                      ? 'opacity-100 text-primary'
                      : 'opacity-0 group-hover:opacity-100 focus-visible:opacity-100 text-muted-foreground hover:text-foreground',
                  ]"
                  @click.stop="libraryStore.toggleLike(row.track.uri)"
                >
                  <Heart :class="['size-4', isLiked(row.track.uri) ? 'fill-current' : '']" />
                </button>

                <button
                  type="button"
                  :aria-label="t('tracklist.addToQueue')"
                  class="opacity-0 group-hover:opacity-100 focus-visible:opacity-100 size-7 rounded flex items-center justify-center text-muted-foreground hover:text-foreground transition-opacity cursor-pointer"
                  @click.stop="playerStore.addToQueue(row.track.uri)"
                >
                  <ListPlus class="size-4" />
                </button>

                <span class="text-xs text-muted-foreground tabular-nums w-10 text-right">
                  {{ formatDuration(row.track.durationMs) }}
                </span>
              </div>
            </div>
          </TrackContextMenu>
        </div>

        <section
          v-if="isArtistView && (libraryStore.loadingArtistAlbums || libraryStore.artistAlbums.length > 0)"
          class="mt-8 pt-6 border-t border-border/60 flex flex-col gap-3"
        >
          <h2 class="font-heading text-lg font-bold text-foreground px-2">
            {{ t('tracklist.discography') }}
          </h2>

          <div
            v-if="libraryStore.loadingArtistAlbums && libraryStore.artistAlbums.length === 0"
            class="grid grid-cols-2 sm:grid-cols-3 md:grid-cols-4 lg:grid-cols-5 gap-3"
          >
            <div v-for="idx in 5" :key="idx" class="rounded-lg bg-secondary/45 p-3 flex flex-col gap-3">
              <Skeleton class="aspect-square w-full rounded-md" />
              <div class="space-y-1.5">
                <Skeleton class="h-3.5 w-4/5" />
                <Skeleton class="h-3 w-1/3" />
              </div>
            </div>
          </div>

          <div
            v-else
            class="grid grid-cols-2 sm:grid-cols-3 md:grid-cols-4 lg:grid-cols-5 gap-3"
          >
            <div
              v-for="album in libraryStore.artistAlbums"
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
                  @click.stop="playerStore.play(album.uri, album.uri)"
                >
                  <Play class="size-4 fill-current ml-0.5" />
                </button>
              </div>

              <div class="min-w-0">
                <p class="text-sm font-medium text-foreground truncate">
                  {{ album.name }}
                </p>
                <p class="text-xs text-muted-foreground truncate tabular-nums mt-0.5">
                  <span v-if="album.year">{{ album.year }}</span>
                  <span v-else>{{ t('common.album') }}</span>
                </p>
              </div>
            </div>
          </div>
        </section>
      </div>
    </div>
  </section>
</template>
