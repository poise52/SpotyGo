<script setup lang="ts">
import {
  Disc3,
  Heart,
  ListPlus,
  Music2,
  Pause,
  Play,
  Search,
  UserRound,
  X,
} from '@lucide/vue'
import PlaylistCard from '~/components/playlists/PlaylistCard.vue'
import TrackContextMenu from '~/components/tracks/TrackContextMenu.vue'
import { Skeleton } from '~/components/ui/skeleton'
import type { Album, Artist, Track } from '~/bindings/spotygo/internal/domain/models'
import { formatArtists, formatDuration } from '~/utils/format'

type SearchTab = 'all' | 'tracks' | 'albums' | 'artists' | 'playlists'

const libraryStore = useLibraryStore()
const playerStore = usePlayerStore()
const { t } = useI18n()

const activeTab = ref<SearchTab>('all')
const inputValue = ref(libraryStore.searchQuery)
let debounceTimer: ReturnType<typeof setTimeout> | null = null

const tabs = computed<Array<{ id: SearchTab, label: string }>>(() => [
  { id: 'all', label: t('search.tabAll') },
  { id: 'tracks', label: t('search.tracks') },
  { id: 'albums', label: t('search.albums') },
  { id: 'artists', label: t('search.artists') },
  { id: 'playlists', label: t('search.playlists') },
])

watch(
  () => libraryStore.searchQuery,
  (next) => {
    if (next !== inputValue.value) {
      inputValue.value = next
    }
  },
)

onUnmounted(() => {
  if (debounceTimer) clearTimeout(debounceTimer)
})

function onInput(event: Event) {
  const value = (event.target as HTMLInputElement).value
  inputValue.value = value
  if (debounceTimer) clearTimeout(debounceTimer)
  debounceTimer = setTimeout(() => {
    void libraryStore.openSearch(value, false)
  }, 300)
}

function submitSearch() {
  if (debounceTimer) clearTimeout(debounceTimer)
  void libraryStore.openSearch(inputValue.value, true)
}

function clearSearch() {
  if (debounceTimer) clearTimeout(debounceTimer)
  inputValue.value = ''
  void libraryStore.openSearch('', false)
}

const results = computed(() => libraryStore.searchResults)
const hasAnyResults = computed(() => {
  const r = results.value
  if (!r) return false
  return r.tracks.length > 0 || r.albums.length > 0 || r.artists.length > 0 || r.playlists.length > 0
})

const topResult = computed<{
  kind: 'artist' | 'album' | 'track'
  title: string
  subtitle: string
  imageUrl: string
  artist?: Artist
  album?: Album
  track?: Track
} | null>(() => {
  const r = results.value
  if (!r) return null
  if (r.artists[0]) {
    const a = r.artists[0]
    return {
      kind: 'artist',
      title: a.name,
      subtitle: t('common.artist'),
      imageUrl: a.imageUrl || '',
      artist: a,
    }
  }
  if (r.albums[0]) {
    const al = r.albums[0]
    return {
      kind: 'album',
      title: al.name,
      subtitle: al.year
        ? t('search.albumYearMeta', { year: al.year })
        : t('sidebar.albumMeta', { artists: formatArtists(al.artists) }),
      imageUrl: al.imageUrl || '',
      album: al,
    }
  }
  if (r.tracks[0]) {
    const tr = r.tracks[0]
    return {
      kind: 'track',
      title: tr.name,
      subtitle: t('search.trackMeta', { artists: formatArtists(tr.artists) }),
      imageUrl: tr.album?.imageUrl || '',
      track: tr,
    }
  }
  return null
})

function openTopResult() {
  const top = topResult.value
  if (!top) return
  if (top.kind === 'artist' && top.artist) {
    void libraryStore.openArtist(top.artist)
  } else if (top.kind === 'album' && top.album) {
    void libraryStore.openAlbum(top.album)
  } else if (top.kind === 'track' && top.track) {
    playTrack(top.track)
  }
}

function playTopResult() {
  const top = topResult.value
  if (!top) return
  if (top.kind === 'artist' && top.artist) {
    void playerStore.playContext(top.artist.uri)
  } else if (top.kind === 'album' && top.album) {
    void playerStore.playContext(top.album.uri)
  } else if (top.kind === 'track' && top.track) {
    playTrack(top.track)
  }
}

function playTrack(track: Track) {
  if (playerStore.isCurrentTrack(track.uri)) {
    void playerStore.togglePlay()
    return
  }
  void playerStore.playTracks(results.value?.tracks ?? [track], track.uri)
}

function isLiked(uri: string): boolean {
  return Boolean(uri && libraryStore.likedMap[uri])
}

const displayedTracks = computed(() => {
  const items = results.value?.tracks ?? []
  return activeTab.value === 'all' ? items.slice(0, 4) : items
})

const displayedAlbums = computed(() => {
  const items = results.value?.albums ?? []
  return activeTab.value === 'all' ? items.slice(0, 5) : items
})

const displayedArtists = computed(() => {
  const items = results.value?.artists ?? []
  return activeTab.value === 'all' ? items.slice(0, 5) : items
})

const displayedPlaylists = computed(() => {
  const items = results.value?.playlists ?? []
  return activeTab.value === 'all' ? items.slice(0, 5) : items
})
</script>

<template>
  <section class="flex-1 min-w-0 min-h-0 rounded-lg bg-card flex flex-col overflow-hidden">
    <div class="px-6 pt-5 pb-3 flex flex-col gap-3 shrink-0 border-b border-border/60">
      <div class="flex items-center gap-3">
        <div class="relative flex-1 max-w-[460px]">
          <Search class="size-4 text-muted-foreground absolute left-3.5 top-1/2 -translate-y-1/2 pointer-events-none" />
          <input
            :value="inputValue"
            type="text"
            :placeholder="t('search.inputPlaceholder')"
            :aria-label="t('search.commandTitle')"
            class="w-full h-10 rounded-full bg-secondary text-sm text-foreground placeholder:text-muted-foreground pl-10 pr-9 outline-none"
            @input="onInput"
            @keydown.enter.prevent="submitSearch"
          >
          <button
            v-if="inputValue"
            type="button"
            :aria-label="t('search.clear')"
            class="size-7 rounded-full absolute right-1.5 top-1/2 -translate-y-1/2 flex items-center justify-center text-muted-foreground hover:text-foreground hover:bg-accent transition-colors cursor-pointer"
            @click="clearSearch"
          >
            <X class="size-3.5" />
          </button>
        </div>
      </div>

      <div class="flex items-center gap-2" role="tablist" :aria-label="t('search.categoriesAria')">
        <button
          v-for="tab in tabs"
          :key="tab.id"
          type="button"
          role="tab"
          :aria-selected="activeTab === tab.id"
          :class="[
            'h-8 px-3.5 rounded-full text-xs font-medium whitespace-nowrap transition-colors cursor-pointer',
            activeTab === tab.id
              ? 'bg-foreground text-background'
              : 'bg-secondary text-foreground hover:bg-accent',
          ]"
          @click="activeTab = tab.id"
        >
          {{ tab.label }}
        </button>
      </div>
    </div>

    <div class="flex-1 min-h-0 overflow-y-auto overflow-x-hidden track-scroll px-6 py-5">
      <div
        v-if="!libraryStore.searchQuery.trim() && !libraryStore.searching"
        class="py-20 flex flex-col items-center justify-center gap-3 text-muted-foreground"
      >
        <Search class="size-10 opacity-50" />
        <p class="text-sm">
          {{ t('search.startTyping') }}
        </p>
      </div>

      <div v-else-if="libraryStore.searching" class="space-y-6">
        <div class="grid grid-cols-1 lg:grid-cols-[minmax(280px,0.8fr)_1.2fr] gap-5">
          <Skeleton class="h-52 rounded-lg" />
          <div class="space-y-2">
            <Skeleton v-for="i in 4" :key="i" class="h-14 rounded-md" />
          </div>
        </div>
        <div class="grid grid-cols-2 sm:grid-cols-3 md:grid-cols-4 xl:grid-cols-5 gap-4">
          <Skeleton v-for="i in 5" :key="i" class="h-52 rounded-lg" />
        </div>
      </div>

      <div
        v-else-if="!hasAnyResults"
        class="py-20 flex flex-col items-center justify-center gap-3 text-muted-foreground"
      >
        <Music2 class="size-10 opacity-50" />
        <p class="text-sm">
          {{ t('search.noResultsFor', { query: libraryStore.searchQuery }) }}
        </p>
      </div>

      <div v-else class="flex flex-col gap-8 pb-6">
        <div
          v-if="activeTab === 'all' && topResult"
          class="grid grid-cols-1 lg:grid-cols-[minmax(260px,0.8fr)_1.2fr] gap-5"
        >
          <div v-if="topResult" class="flex flex-col gap-3 min-w-0">
            <h2 class="font-heading text-lg font-bold text-foreground">
              {{ t('search.topResult') }}
            </h2>

            <div
              role="button"
              tabindex="0"
              class="relative group rounded-lg bg-secondary/60 hover:bg-secondary p-5 flex flex-col gap-4 transition-colors cursor-pointer h-full min-h-[208px] justify-between"
              @click="openTopResult"
              @keydown.enter.prevent="openTopResult"
            >
              <img
                v-if="topResult.imageUrl"
                :src="topResult.imageUrl"
                :alt="topResult.title"
                :class="[
                  'size-24 object-cover bg-accent shrink-0',
                  topResult.kind === 'artist' ? 'rounded-full' : 'rounded-md',
                ]"
                decoding="async"
              >
              <div
                v-else
                :class="[
                  'size-24 bg-accent text-muted-foreground flex items-center justify-center shrink-0',
                  topResult.kind === 'artist' ? 'rounded-full' : 'rounded-md',
                ]"
              >
                <UserRound v-if="topResult.kind === 'artist'" class="size-10" />
                <Disc3 v-else-if="topResult.kind === 'album'" class="size-10" />
                <Music2 v-else class="size-10" />
              </div>

              <div class="min-w-0 pr-14">
                <p class="font-heading text-2xl font-extrabold text-foreground truncate">
                  {{ topResult.title }}
                </p>
                <p class="text-sm text-muted-foreground truncate mt-1">
                  {{ topResult.subtitle }}
                </p>
              </div>

              <button
                type="button"
                :aria-label="t('search.playTopResult')"
                class="size-12 rounded-full bg-primary text-primary-foreground flex items-center justify-center absolute right-5 bottom-5 opacity-0 translate-y-1.5 group-hover:opacity-100 group-hover:translate-y-0 focus-visible:opacity-100 focus-visible:translate-y-0 hover:scale-[1.04] active:scale-95 transition-[opacity,transform] duration-150 cursor-pointer"
                @click.stop="playTopResult"
              >
                <Pause
                  v-if="topResult.kind === 'track' && topResult.track && playerStore.isCurrentTrack(topResult.track.uri) && playerStore.isPlaying"
                  class="size-5 fill-current"
                />
                <Play v-else class="size-5 fill-current ml-0.5" />
              </button>
            </div>
          </div>

          <div v-if="displayedTracks.length > 0" class="flex flex-col gap-3 min-w-0">
            <h2 class="font-heading text-lg font-bold text-foreground">
              {{ t('search.tracks') }}
            </h2>

            <div class="flex flex-col gap-0.5">
              <TrackContextMenu
                v-for="track in displayedTracks"
                :key="track.uri"
                :track="track"
              >
                <div
                  class="flex items-center gap-3 px-2.5 h-14 rounded-md group hover:bg-accent/70 transition-colors cursor-default"
                  @dblclick="playTrack(track)"
                >
                  <button
                    type="button"
                    :aria-label="t('common.playTrack')"
                    class="relative size-10 rounded-sm overflow-hidden shrink-0 bg-secondary cursor-pointer"
                    @click="playTrack(track)"
                  >
                    <img
                      v-if="track.album?.imageUrl"
                      :src="track.album.imageUrl"
                      :alt="track.name"
                      class="size-full object-cover"
                      loading="lazy"
                      decoding="async"
                    >
                    <div v-else class="size-full flex items-center justify-center text-muted-foreground">
                      <Music2 class="size-4" />
                    </div>
                    <span class="absolute inset-0 bg-black/55 opacity-0 group-hover:opacity-100 flex items-center justify-center text-white transition-opacity">
                      <Pause v-if="playerStore.isCurrentTrack(track.uri) && playerStore.isPlaying" class="size-4 fill-current" />
                      <Play v-else class="size-4 fill-current ml-0.5" />
                    </span>
                  </button>

                  <div class="min-w-0 flex-1">
                    <p
                      :class="[
                        'text-sm font-medium truncate',
                        playerStore.isCurrentTrack(track.uri) ? 'text-primary' : 'text-foreground',
                      ]"
                    >
                      {{ track.name }}
                    </p>
                    <p class="text-xs text-muted-foreground truncate">
                      <template v-if="track.artists?.length">
                        <template v-for="(artist, idx) in track.artists" :key="artist.uri || idx">
                          <button
                            v-if="artist.uri"
                            type="button"
                            class="hover:underline hover:text-foreground cursor-pointer"
                            @click.stop="libraryStore.openArtist(artist)"
                          >
                            {{ artist.name }}
                          </button>
                          <span v-else>{{ artist.name }}</span>
                          <span v-if="idx < track.artists.length - 1">, </span>
                        </template>
                      </template>
                      <span v-else>{{ formatArtists(track.artists) }}</span>
                    </p>
                  </div>

                  <button
                    type="button"
                    :aria-label="isLiked(track.uri) ? t('tracklist.unlike') : t('tracklist.like')"
                    :class="[
                      'size-7 rounded flex items-center justify-center transition-[opacity,color] cursor-pointer shrink-0',
                      isLiked(track.uri)
                        ? 'opacity-100 text-primary'
                        : 'opacity-0 group-hover:opacity-100 focus-visible:opacity-100 text-muted-foreground hover:text-foreground',
                    ]"
                    @click.stop="libraryStore.toggleLike(track.uri)"
                  >
                    <Heart :class="['size-4', isLiked(track.uri) ? 'fill-current' : '']" />
                  </button>

                  <button
                    type="button"
                    :aria-label="t('tracklist.addToQueue')"
                    class="opacity-0 group-hover:opacity-100 focus-visible:opacity-100 size-7 rounded flex items-center justify-center text-muted-foreground hover:text-foreground transition-opacity cursor-pointer shrink-0"
                    @click.stop="playerStore.addToQueue(track)"
                  >
                    <ListPlus class="size-4" />
                  </button>

                  <span class="text-xs text-muted-foreground tabular-nums w-10 text-right shrink-0">
                    {{ formatDuration(track.durationMs) }}
                  </span>
                </div>
              </TrackContextMenu>
            </div>
          </div>
        </div>

        <div v-if="activeTab === 'tracks'" class="flex flex-col gap-3">
          <p v-if="displayedTracks.length === 0" class="py-12 text-center text-sm text-muted-foreground">
            {{ t('search.noTracks') }}
          </p>
          <div v-else class="flex flex-col gap-0.5">
            <TrackContextMenu
              v-for="track in displayedTracks"
              :key="track.uri"
              :track="track"
            >
              <div
                class="grid grid-cols-[1fr_minmax(120px,0.5fr)_124px] gap-3 items-center px-3 h-14 rounded-md group hover:bg-accent/70 transition-colors cursor-default"
                @dblclick="playTrack(track)"
              >
                <div class="flex items-center gap-3 min-w-0">
                  <button
                    type="button"
                    :aria-label="t('common.playTrack')"
                    class="relative size-10 rounded-sm overflow-hidden shrink-0 bg-secondary cursor-pointer"
                    @click="playTrack(track)"
                  >
                    <img
                      v-if="track.album?.imageUrl"
                      :src="track.album.imageUrl"
                      :alt="track.name"
                      class="size-full object-cover"
                      loading="lazy"
                      decoding="async"
                    >
                    <div v-else class="size-full flex items-center justify-center text-muted-foreground">
                      <Music2 class="size-4" />
                    </div>
                    <span class="absolute inset-0 bg-black/55 opacity-0 group-hover:opacity-100 flex items-center justify-center text-white transition-opacity">
                      <Pause v-if="playerStore.isCurrentTrack(track.uri) && playerStore.isPlaying" class="size-4 fill-current" />
                      <Play v-else class="size-4 fill-current ml-0.5" />
                    </span>
                  </button>

                  <div class="min-w-0 flex-1">
                    <p
                      :class="[
                        'text-sm font-medium truncate',
                        playerStore.isCurrentTrack(track.uri) ? 'text-primary' : 'text-foreground',
                      ]"
                    >
                      {{ track.name }}
                    </p>
                    <p class="text-xs text-muted-foreground truncate">
                      <template v-if="track.artists?.length">
                        <template v-for="(artist, idx) in track.artists" :key="artist.uri || idx">
                          <button
                            v-if="artist.uri"
                            type="button"
                            class="hover:underline hover:text-foreground cursor-pointer"
                            @click.stop="libraryStore.openArtist(artist)"
                          >
                            {{ artist.name }}
                          </button>
                          <span v-else>{{ artist.name }}</span>
                          <span v-if="idx < track.artists.length - 1">, </span>
                        </template>
                      </template>
                      <span v-else>{{ formatArtists(track.artists) }}</span>
                    </p>
                  </div>
                </div>

                <div class="min-w-0">
                  <button
                    v-if="track.album?.uri && track.album?.name"
                    type="button"
                    class="max-w-full text-sm text-muted-foreground hover:text-foreground hover:underline truncate text-left cursor-pointer"
                    @click.stop="libraryStore.openAlbum(track.album)"
                  >
                    {{ track.album.name }}
                  </button>
                  <span v-else class="text-sm text-muted-foreground truncate block">
                    {{ track.album?.name }}
                  </span>
                </div>

                <div class="flex items-center justify-end gap-1">
                  <button
                    type="button"
                    :aria-label="isLiked(track.uri) ? t('tracklist.unlike') : t('tracklist.like')"
                    :class="[
                      'size-7 rounded flex items-center justify-center transition-[opacity,color] cursor-pointer',
                      isLiked(track.uri)
                        ? 'opacity-100 text-primary'
                        : 'opacity-0 group-hover:opacity-100 focus-visible:opacity-100 text-muted-foreground hover:text-foreground',
                    ]"
                    @click.stop="libraryStore.toggleLike(track.uri)"
                  >
                    <Heart :class="['size-4', isLiked(track.uri) ? 'fill-current' : '']" />
                  </button>
                  <button
                    type="button"
                    :aria-label="t('tracklist.addToQueue')"
                    class="opacity-0 group-hover:opacity-100 focus-visible:opacity-100 size-7 rounded flex items-center justify-center text-muted-foreground hover:text-foreground transition-opacity cursor-pointer"
                    @click.stop="playerStore.addToQueue(track)"
                  >
                    <ListPlus class="size-4" />
                  </button>
                  <span class="text-xs text-muted-foreground tabular-nums w-10 text-right">
                    {{ formatDuration(track.durationMs) }}
                  </span>
                </div>
              </div>
            </TrackContextMenu>
          </div>
        </div>

        <div
          v-if="(activeTab === 'all' && displayedPlaylists.length > 0) || activeTab === 'playlists'"
          class="flex flex-col gap-3"
        >
          <h2 v-if="activeTab === 'all'" class="font-heading text-lg font-bold text-foreground">
            {{ t('search.playlists') }}
          </h2>

          <p v-if="displayedPlaylists.length === 0" class="py-12 text-center text-sm text-muted-foreground">
            {{ t('search.noPlaylists') }}
          </p>

          <div v-else class="grid grid-cols-2 sm:grid-cols-3 md:grid-cols-4 xl:grid-cols-5 gap-4">
            <PlaylistCard v-for="playlist in displayedPlaylists" :key="playlist.uri" :playlist="playlist" />
          </div>
        </div>

        <div
          v-if="(activeTab === 'all' && displayedAlbums.length > 0) || activeTab === 'albums'"
          class="flex flex-col gap-3"
        >
          <h2 v-if="activeTab === 'all'" class="font-heading text-lg font-bold text-foreground">
            {{ t('search.albums') }}
          </h2>

          <p v-if="displayedAlbums.length === 0" class="py-12 text-center text-sm text-muted-foreground">
            {{ t('search.noAlbums') }}
          </p>

          <div
            v-else
            class="grid grid-cols-2 sm:grid-cols-3 md:grid-cols-4 xl:grid-cols-5 gap-4"
          >
            <div
              v-for="album in displayedAlbums"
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
                  <Disc3 class="size-10" />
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
        </div>

        <div
          v-if="(activeTab === 'all' && displayedArtists.length > 0) || activeTab === 'artists'"
          class="flex flex-col gap-3"
        >
          <h2 v-if="activeTab === 'all'" class="font-heading text-lg font-bold text-foreground">
            {{ t('search.artists') }}
          </h2>

          <p v-if="displayedArtists.length === 0" class="py-12 text-center text-sm text-muted-foreground">
            {{ t('search.noArtists') }}
          </p>

          <div
            v-else
            class="grid grid-cols-2 sm:grid-cols-3 md:grid-cols-4 xl:grid-cols-5 gap-4"
          >
            <div
              v-for="artist in displayedArtists"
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
                    <UserRound class="size-10" />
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
        </div>
      </div>
    </div>
  </section>
</template>
