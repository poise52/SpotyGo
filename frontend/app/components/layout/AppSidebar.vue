<script setup lang="ts">
import { Disc3, Heart, ListMusic, Music2, PanelLeftClose, PanelLeftOpen, UserRound } from '@lucide/vue'
import { useLocalStorage } from '@vueuse/core'
import LibraryRow from '~/components/layout/LibraryRow.vue'
import { Separator } from '~/components/ui/separator'
import { Skeleton } from '~/components/ui/skeleton'
import type { SidebarFilter } from '~/stores/library'
import { formatArtists } from '~/utils/format'

const libraryStore = useLibraryStore()
const { t, formatTrackCount } = useI18n()

const collapsed = useLocalStorage('sidebar-collapsed', false)
const toggleLabel = computed(() => (collapsed.value ? t('sidebar.expand') : t('sidebar.collapse')))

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
  <aside
    :class="[
      'shrink-0 rounded-lg bg-card flex flex-col overflow-hidden',
      collapsed ? 'w-[72px]' : 'w-[212px] lg:w-[264px]',
    ]"
  >
    <div :class="['pt-3 pb-2 flex items-center gap-2 shrink-0', collapsed ? 'justify-center' : 'justify-between pl-2.5 pr-4']">
      <button
        type="button"
        :title="toggleLabel"
        :aria-label="toggleLabel"
        :aria-expanded="!collapsed"
        :class="[
          'group h-8 flex items-center gap-2 rounded-md text-muted-foreground hover:text-foreground transition-colors cursor-pointer',
          collapsed ? 'w-8 justify-center' : 'px-1.5',
        ]"
        @click="collapsed = !collapsed"
      >
        <ListMusic class="size-4 shrink-0 group-hover:hidden" />
        <PanelLeftOpen v-if="collapsed" class="size-4 shrink-0 hidden group-hover:block" />
        <PanelLeftClose v-else class="size-4 shrink-0 hidden group-hover:block" />
        <span v-if="!collapsed" class="font-heading text-sm font-semibold">{{ t('sidebar.title') }}</span>
      </button>
      <span
        v-if="!collapsed && !libraryStore.loadingLibrary && visibleCount > 0"
        class="text-xs text-muted-foreground tabular-nums"
      >
        {{ visibleCount }}
      </span>
    </div>

    <div
      v-if="!collapsed"
      class="px-3 pb-2.5 flex flex-wrap gap-1.5 shrink-0"
      role="tablist"
      :aria-label="t('sidebar.filterAria')"
    >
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

    <div :class="['flex-1 min-h-0 overflow-y-auto overflow-x-hidden px-2 pb-2', collapsed ? 'no-scrollbar' : 'track-scroll']">
      <div :class="['flex flex-col gap-0.5', collapsed ? '' : 'pr-1']">
        <template v-if="showLiked">
          <LibraryRow
            :title="t('common.likedTracks')"
            :subtitle="t('common.collection')"
            :active="libraryStore.activeView === 'liked'"
            :collapsed="collapsed"
            @click="libraryStore.openLiked()"
          >
            <span class="size-11 rounded bg-primary/15 text-primary flex items-center justify-center shrink-0">
              <Heart class="size-5 fill-current" />
            </span>
          </LibraryRow>

          <Separator class="my-2 opacity-60" />
        </template>

        <template v-if="libraryStore.loadingLibrary">
          <div
            v-for="idx in 7"
            :key="idx"
            :class="['flex items-center', collapsed ? 'justify-center p-1.5' : 'gap-3 p-2']"
          >
            <Skeleton class="size-11 rounded shrink-0" />
            <div v-if="!collapsed" class="flex-1 space-y-2 min-w-0">
              <Skeleton class="h-3.5 w-3/4" />
              <Skeleton class="h-3 w-1/2" />
            </div>
          </div>
        </template>

        <template v-else>
          <template v-if="showPlaylists">
            <LibraryRow
              v-for="playlist in libraryStore.playlists"
              :key="`pl-${playlist.uri}`"
              :title="playlist.name"
              :subtitle="t('sidebar.playlistMeta', { count: formatTrackCount(playlist.trackCount) })"
              :image-url="playlist.imageUrl"
              :active="libraryStore.activeView === 'playlist' && libraryStore.activePlaylist?.uri === playlist.uri"
              :collapsed="collapsed"
              @click="libraryStore.openPlaylist(playlist)"
            >
              <template #icon>
                <Music2 class="size-5" />
              </template>
            </LibraryRow>
          </template>

          <template v-if="showAlbums">
            <LibraryRow
              v-for="album in libraryStore.albums"
              :key="`al-${album.uri}`"
              :title="album.name"
              :subtitle="t('sidebar.albumMeta', { artists: formatArtists(album.artists) })"
              :image-url="album.imageUrl"
              :active="libraryStore.activeView === 'album' && libraryStore.activeAlbum?.uri === album.uri"
              :collapsed="collapsed"
              @click="libraryStore.openAlbum(album)"
            >
              <template #icon>
                <Disc3 class="size-5" />
              </template>
            </LibraryRow>
          </template>

          <template v-if="showArtists">
            <LibraryRow
              v-for="artist in libraryStore.artists"
              :key="`ar-${artist.uri}`"
              :title="artist.name"
              :subtitle="t('common.artist')"
              :image-url="artist.imageUrl"
              round
              :active="libraryStore.activeView === 'artist' && libraryStore.activeArtist?.uri === artist.uri"
              :collapsed="collapsed"
              @click="libraryStore.openArtist(artist)"
            >
              <template #icon>
                <UserRound class="size-5" />
              </template>
            </LibraryRow>
          </template>

          <p
            v-if="isEmptyVisible && !collapsed"
            class="px-2 py-6 text-center text-xs text-muted-foreground"
          >
            {{ emptyLabel }}
          </p>
        </template>
      </div>
    </div>
  </aside>
</template>
