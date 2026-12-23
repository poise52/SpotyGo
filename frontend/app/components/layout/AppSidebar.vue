<script setup lang="ts">
import { Disc3, Heart, ListMusic, Music2, UserRound } from '@lucide/vue'
import { Separator } from '~/components/ui/separator'
import { Skeleton } from '~/components/ui/skeleton'
import type { SidebarFilter } from '~/stores/library'
import { thumbnailUrl } from '~/utils/cover'
import { formatArtists } from '~/utils/format'

const libraryStore = useLibraryStore()
const { t, formatTrackCount } = useI18n()

const filterTabs = computed<Array<{ id: SidebarFilter, label: string }>>(() => [
  { id: 'all', label: t('sidebar.filterAll') },
  { id: 'playlists', label: t('sidebar.filterPlaylists') },
  { id: 'albums', label: t('sidebar.filterAlbums') },
  { id: 'artists', label: t('sidebar.filterArtists') },
])

const showLiked = computed(() =>
  libraryStore.sidebarFilter === 'all' || libraryStore.sidebarFilter === 'playlists',
)
const showPlaylists = computed(() =>
  libraryStore.sidebarFilter === 'all' || libraryStore.sidebarFilter === 'playlists',
)
const showAlbums = computed(() =>
  libraryStore.sidebarFilter === 'all' || libraryStore.sidebarFilter === 'albums',
)
const showArtists = computed(() =>
  libraryStore.sidebarFilter === 'all' || libraryStore.sidebarFilter === 'artists',
)

const visibleCount = computed(() => {
  if (libraryStore.sidebarFilter === 'playlists') return libraryStore.playlists.length
  if (libraryStore.sidebarFilter === 'albums') return libraryStore.albums.length
  if (libraryStore.sidebarFilter === 'artists') return libraryStore.artists.length
  return libraryStore.playlists.length + libraryStore.albums.length + libraryStore.artists.length
})

const isEmptyVisible = computed(() => {
  if (libraryStore.loadingLibrary) return false
  if (libraryStore.sidebarFilter === 'playlists') return libraryStore.playlists.length === 0
  if (libraryStore.sidebarFilter === 'albums') return libraryStore.albums.length === 0
  if (libraryStore.sidebarFilter === 'artists') return libraryStore.artists.length === 0
  return (
    libraryStore.playlists.length === 0
    && libraryStore.albums.length === 0
    && libraryStore.artists.length === 0
  )
})

const emptyLabel = computed(() => {
  if (libraryStore.sidebarFilter === 'playlists') return t('sidebar.emptyPlaylists')
  if (libraryStore.sidebarFilter === 'albums') return t('sidebar.emptyAlbums')
  if (libraryStore.sidebarFilter === 'artists') return t('sidebar.emptyArtists')
  return t('sidebar.emptyAll')
})
</script>

<template>
  <aside class="w-[212px] lg:w-[264px] shrink-0 rounded-lg bg-card flex flex-col overflow-hidden">
    <div class="px-4 pt-3.5 pb-2.5 flex items-center justify-between gap-2 shrink-0">
      <div class="flex items-center gap-2 text-muted-foreground">
        <ListMusic class="size-4 shrink-0" />
        <h2 class="font-heading text-sm font-semibold">
          {{ t('sidebar.title') }}
        </h2>
      </div>
      <span
        v-if="!libraryStore.loadingLibrary && visibleCount > 0"
        class="text-xs text-muted-foreground tabular-nums"
      >
        {{ visibleCount }}
      </span>
    </div>

    <div class="px-3 pb-2.5 flex flex-wrap gap-1.5 shrink-0" role="tablist" :aria-label="t('sidebar.filterAria')">
      <button
        v-for="tab in filterTabs"
        :key="tab.id"
        type="button"
        role="tab"
        :aria-selected="libraryStore.sidebarFilter === tab.id"
        :class="[
          'h-7 px-2.5 rounded-full text-xs font-medium whitespace-nowrap transition-colors cursor-pointer',
          libraryStore.sidebarFilter === tab.id
            ? 'bg-foreground text-background'
            : 'bg-secondary text-foreground hover:bg-accent',
        ]"
        @click="libraryStore.sidebarFilter = tab.id"
      >
        {{ tab.label }}
      </button>
    </div>

    <div class="flex-1 min-h-0 overflow-y-auto overflow-x-hidden track-scroll px-2 pb-2">
      <div class="flex flex-col gap-0.5 pr-1">
        <template v-if="showLiked">
          <button
            type="button"
            :class="[
              'defer-row w-full flex items-center gap-3 p-2 rounded-md text-left transition-colors cursor-pointer',
              libraryStore.activeView === 'liked'
                ? 'bg-accent text-foreground'
                : 'hover:bg-accent/60 text-foreground',
            ]"
            @click="libraryStore.openLiked()"
          >
            <div class="size-11 rounded bg-primary/15 text-primary flex items-center justify-center shrink-0">
              <Heart class="size-5 fill-current" />
            </div>
            <div class="min-w-0 flex-1">
              <p class="text-sm font-medium truncate">
                {{ t('common.likedTracks') }}
              </p>
              <p class="text-xs text-muted-foreground truncate">
                {{ t('common.collection') }}
              </p>
            </div>
          </button>

          <Separator class="my-2 opacity-60" />
        </template>

        <template v-if="libraryStore.loadingLibrary">
          <div
            v-for="idx in 7"
            :key="idx"
            class="flex items-center gap-3 p-2"
          >
            <Skeleton class="size-11 rounded shrink-0" />
            <div class="flex-1 space-y-2 min-w-0">
              <Skeleton class="h-3.5 w-3/4" />
              <Skeleton class="h-3 w-1/2" />
            </div>
          </div>
        </template>

        <template v-else>
          <template v-if="showPlaylists">
            <button
              v-for="playlist in libraryStore.playlists"
              :key="`pl-${playlist.uri}`"
              type="button"
              :class="[
                'defer-row w-full flex items-center gap-3 p-2 rounded-md text-left transition-colors cursor-pointer',
                libraryStore.activeView === 'playlist' && libraryStore.activePlaylist?.uri === playlist.uri
                  ? 'bg-accent text-foreground'
                  : 'hover:bg-accent/60 text-foreground',
              ]"
              @click="libraryStore.openPlaylist(playlist)"
            >
              <img
                v-if="playlist.imageUrl"
                :src="thumbnailUrl(playlist.imageUrl)"
                :alt="playlist.name"
                class="size-11 rounded object-cover shrink-0 bg-secondary"
                loading="lazy"
                decoding="async"
              >
              <div
                v-else
                class="size-11 rounded bg-secondary text-muted-foreground flex items-center justify-center shrink-0"
              >
                <Music2 class="size-5" />
              </div>

              <div class="min-w-0 flex-1">
                <p class="text-sm font-medium truncate">
                  {{ playlist.name }}
                </p>
                <p class="text-xs text-muted-foreground truncate tabular-nums">
                  {{ t('sidebar.playlistMeta', { count: formatTrackCount(playlist.trackCount) }) }}
                </p>
              </div>
            </button>
          </template>

          <template v-if="showAlbums">
            <button
              v-for="album in libraryStore.albums"
              :key="`al-${album.uri}`"
              type="button"
              :class="[
                'defer-row w-full flex items-center gap-3 p-2 rounded-md text-left transition-colors cursor-pointer',
                libraryStore.activeView === 'album' && libraryStore.activeAlbum?.uri === album.uri
                  ? 'bg-accent text-foreground'
                  : 'hover:bg-accent/60 text-foreground',
              ]"
              @click="libraryStore.openAlbum(album)"
            >
              <img
                v-if="album.imageUrl"
                :src="thumbnailUrl(album.imageUrl)"
                :alt="album.name"
                class="size-11 rounded object-cover shrink-0 bg-secondary"
                loading="lazy"
                decoding="async"
              >
              <div
                v-else
                class="size-11 rounded bg-secondary text-muted-foreground flex items-center justify-center shrink-0"
              >
                <Disc3 class="size-5" />
              </div>

              <div class="min-w-0 flex-1">
                <p class="text-sm font-medium truncate">
                  {{ album.name }}
                </p>
                <p class="text-xs text-muted-foreground truncate tabular-nums">
                  {{ t('sidebar.albumMeta', { artists: formatArtists(album.artists) }) }}
                </p>
              </div>
            </button>
          </template>

          <template v-if="showArtists">
            <button
              v-for="artist in libraryStore.artists"
              :key="`ar-${artist.uri}`"
              type="button"
              :class="[
                'defer-row w-full flex items-center gap-3 p-2 rounded-md text-left transition-colors cursor-pointer',
                libraryStore.activeView === 'artist' && libraryStore.activeArtist?.uri === artist.uri
                  ? 'bg-accent text-foreground'
                  : 'hover:bg-accent/60 text-foreground',
              ]"
              @click="libraryStore.openArtist(artist)"
            >
              <img
                v-if="artist.imageUrl"
                :src="thumbnailUrl(artist.imageUrl)"
                :alt="artist.name"
                class="size-11 rounded-full object-cover shrink-0 bg-secondary"
                loading="lazy"
                decoding="async"
              >
              <div
                v-else
                class="size-11 rounded-full bg-secondary text-muted-foreground flex items-center justify-center shrink-0"
              >
                <UserRound class="size-5" />
              </div>

              <div class="min-w-0 flex-1">
                <p class="text-sm font-medium truncate">
                  {{ artist.name }}
                </p>
                <p class="text-xs text-muted-foreground truncate">
                  {{ t('common.artist') }}
                </p>
              </div>
            </button>
          </template>

          <p
            v-if="isEmptyVisible"
            class="px-2 py-6 text-center text-xs text-muted-foreground"
          >
            {{ emptyLabel }}
          </p>
        </template>
      </div>
    </div>
  </aside>
</template>
