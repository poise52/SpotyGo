<script setup lang="ts">
import { ArrowRight, Disc3, ListPlus, Loader2, Music2, Search, UserRound } from '@lucide/vue'
import {
  CommandDialog,
  CommandGroup,
  CommandItem,
  CommandList,
  CommandSeparator,
} from '~/components/ui/command'
import type { Album, Artist, Playlist, SearchResult } from '~/bindings/spotygo/internal/domain/models'
import { thumbnailUrl } from '~/utils/cover'
import { formatArtists, formatDuration } from '~/utils/format'

const props = defineProps<{
  open: boolean
}>()

const emit = defineEmits<{
  'update:open': [value: boolean]
}>()

const libraryStore = useLibraryStore()
const playerStore = usePlayerStore()
const { t } = useI18n()
const reportFailure = useFailureToast()

const SEARCH_DELAY_MS = 280

const latest = useLatest()
const query = ref('')
const loading = ref(false)
const failed = ref(false)
const results = shallowRef<SearchResult | null>(null)
let searchedText = ''
let debounceTimer: ReturnType<typeof setTimeout> | undefined

const trimmedQuery = computed(() => query.value.trim())
const hasResults = computed(() => {
  const r = results.value
  if (!r) return false
  return r.tracks.length > 0 || r.albums.length > 0 || r.artists.length > 0 || r.playlists.length > 0
})

function cancelSearch() {
  clearTimeout(debounceTimer)
  latest.cancel()
  loading.value = false
}

function scheduleSearch(delayMs: number) {
  cancelSearch()
  failed.value = false
  const text = trimmedQuery.value
  if (!text) {
    results.value = null
    searchedText = ''
    return
  }
  loading.value = true
  debounceTimer = setTimeout(() => void runSearch(text), delayMs)
}

async function runSearch(text: string) {
  const isLatest = latest.claim()
  try {
    const found = await libraryStore.search(text, 8)
    if (!isLatest()) return
    results.value = found
    searchedText = text
  } catch (err) {
    if (!isLatest()) return
    results.value = null
    searchedText = ''
    failed.value = true
    reportFailure(err, 'toast.searchError')
  }
  loading.value = false
}

watch(trimmedQuery, () => scheduleSearch(SEARCH_DELAY_MS))

watch(
  () => props.open,
  (isOpen) => {
    if (!isOpen) {
      cancelSearch()
    } else if (trimmedQuery.value !== searchedText) {
      results.value = null
      scheduleSearch(0)
    }
  },
)

onUnmounted(cancelSearch)

function closeDialog() {
  emit('update:open', false)
}

function playTrack(uri: string) {
  void playerStore.playTrack(uri)
  closeDialog()
}

function openAlbum(album: Album) {
  void libraryStore.openAlbum(album)
  closeDialog()
}

function openArtist(artist: Artist) {
  void libraryStore.openArtist(artist)
  closeDialog()
}

function openPlaylist(playlist: Playlist) {
  void libraryStore.openPlaylist(playlist)
  closeDialog()
}

function openFullSearch() {
  if (!trimmedQuery.value) return
  void libraryStore.openSearch(trimmedQuery.value)
  closeDialog()
}
</script>

<template>
  <CommandDialog
    :open="open"
    :title="t('search.commandTitle')"
    :description="t('search.commandDescription')"
    @update:open="emit('update:open', $event)"
  >
    <div class="flex h-11 items-center gap-2.5 border-b border-border px-3.5">
      <Search class="size-4 shrink-0 text-muted-foreground" />
      <input
        autocorrect="off"
        autocapitalize="off"
        spellcheck="false"
        v-model="query"
        type="text"
        autofocus
        :placeholder="t('search.commandPlaceholder')"
        class="h-10 w-full bg-transparent text-sm text-foreground placeholder:text-muted-foreground outline-hidden focus-visible:shadow-none"
        @keydown.enter.prevent="openFullSearch"
      >
      <Loader2 v-if="loading" class="size-4 shrink-0 animate-spin text-muted-foreground" />
    </div>

    <CommandList class="max-h-[420px]">
      <div
        v-if="!trimmedQuery"
        class="py-10 px-4 text-center text-sm text-muted-foreground"
      >
        {{ t('search.commandPrompt') }}
      </div>

      <div
        v-else-if="loading && !hasResults"
        class="py-10 px-4 text-center text-sm text-muted-foreground"
      >
        {{ t('search.searching') }}
      </div>

      <div
        v-else-if="!loading && !hasResults"
        class="py-10 px-4 text-center text-sm text-muted-foreground"
      >
        {{ failed ? t('search.failed') : t('search.noResults') }}
      </div>

      <template v-else-if="results">
        <CommandGroup v-if="results.tracks.length > 0" :heading="t('search.tracks')">
          <CommandItem
            v-for="track in results.tracks"
            :key="track.uri"
            :value="track.uri"
            class="flex items-center gap-3 px-2 py-2 rounded-md cursor-pointer"
            @select="playTrack(track.uri)"
          >
            <img
              v-if="track.album?.imageUrl"
              :src="thumbnailUrl(track.album.imageUrl)"
              :alt="track.name"
              class="size-9 rounded-sm object-cover shrink-0 bg-secondary"
              decoding="async"
            >
            <div
              v-else
              class="size-9 rounded-sm bg-secondary text-muted-foreground flex items-center justify-center shrink-0"
            >
              <Music2 class="size-4" />
            </div>

            <div class="min-w-0 flex-1">
              <p class="text-sm font-medium text-foreground truncate">
                {{ track.name }}
              </p>
              <p class="text-xs text-muted-foreground truncate">
                {{ formatArtists(track.artists) }}
              </p>
            </div>

            <button
              type="button"
              :aria-label="t('tracklist.addToQueue')"
              class="size-7 rounded flex items-center justify-center text-muted-foreground hover:text-foreground transition-colors shrink-0 cursor-pointer"
              @click.stop="playerStore.addToQueue(track)"
            >
              <ListPlus class="size-4" />
            </button>

            <span class="text-xs text-muted-foreground tabular-nums shrink-0 w-10 text-right">
              {{ formatDuration(track.durationMs) }}
            </span>
          </CommandItem>
        </CommandGroup>

        <CommandSeparator v-if="results.tracks.length > 0 && results.albums.length > 0" />

        <CommandGroup v-if="results.albums.length > 0" :heading="t('search.albums')">
          <CommandItem
            v-for="album in results.albums"
            :key="album.uri"
            :value="album.uri"
            class="flex items-center gap-3 px-2 py-2 rounded-md cursor-pointer"
            @select="openAlbum(album)"
          >
            <img
              v-if="album.imageUrl"
              :src="thumbnailUrl(album.imageUrl)"
              :alt="album.name"
              class="size-9 rounded-sm object-cover shrink-0 bg-secondary"
              decoding="async"
            >
            <div
              v-else
              class="size-9 rounded-sm bg-secondary text-muted-foreground flex items-center justify-center shrink-0"
            >
              <Disc3 class="size-4" />
            </div>

            <div class="min-w-0 flex-1">
              <p class="text-sm font-medium text-foreground truncate">
                {{ album.name }}
              </p>
              <p class="text-xs text-muted-foreground truncate tabular-nums">
                {{ formatArtists(album.artists) }}
                <span v-if="album.year"> · {{ album.year }}</span>
              </p>
            </div>
          </CommandItem>
        </CommandGroup>

        <CommandSeparator
          v-if="(results.tracks.length > 0 || results.albums.length > 0) && results.artists.length > 0"
        />

        <CommandGroup v-if="results.artists.length > 0" :heading="t('search.artists')">
          <CommandItem
            v-for="artist in results.artists"
            :key="artist.uri"
            :value="artist.uri"
            class="flex items-center gap-3 px-2 py-2 rounded-md cursor-pointer"
            @select="openArtist(artist)"
          >
            <img
              v-if="artist.imageUrl"
              :src="thumbnailUrl(artist.imageUrl)"
              :alt="artist.name"
              class="size-9 rounded-full object-cover shrink-0 bg-secondary"
              decoding="async"
            >
            <div
              v-else
              class="size-9 rounded-full bg-secondary text-muted-foreground flex items-center justify-center shrink-0"
            >
              <UserRound class="size-4" />
            </div>

            <div class="min-w-0 flex-1">
              <p class="text-sm font-medium text-foreground truncate">
                {{ artist.name }}
              </p>
              <p class="text-xs text-muted-foreground truncate">
                {{ t('common.artist') }}
              </p>
            </div>
          </CommandItem>
        </CommandGroup>

        <CommandSeparator
          v-if="results.playlists.length > 0 && (results.tracks.length > 0 || results.albums.length > 0 || results.artists.length > 0)"
        />

        <CommandGroup v-if="results.playlists.length > 0" :heading="t('search.playlists')">
          <CommandItem
            v-for="playlist in results.playlists"
            :key="playlist.uri"
            :value="playlist.uri"
            class="flex items-center gap-3 px-2 py-2 rounded-md cursor-pointer"
            @select="openPlaylist(playlist)"
          >
            <img
              v-if="playlist.imageUrl"
              :src="thumbnailUrl(playlist.imageUrl)"
              :alt="playlist.name"
              class="size-9 rounded-sm object-cover shrink-0 bg-secondary"
              decoding="async"
            >
            <div
              v-else
              class="size-9 rounded-sm bg-secondary text-muted-foreground flex items-center justify-center shrink-0"
            >
              <Music2 class="size-4" />
            </div>

            <div class="min-w-0 flex-1">
              <p class="text-sm font-medium text-foreground truncate">
                {{ playlist.name }}
              </p>
              <p class="text-xs text-muted-foreground truncate">
                {{ playlist.owner }}
              </p>
            </div>
          </CommandItem>
        </CommandGroup>
      </template>
    </CommandList>

    <div
      v-if="trimmedQuery"
      class="border-t border-border p-1.5"
    >
      <button
        type="button"
        class="w-full h-9 px-3 rounded-md flex items-center justify-between gap-2 text-xs font-medium text-foreground hover:bg-accent transition-colors cursor-pointer"
        @click="openFullSearch"
      >
        <span class="truncate">{{ t('search.showAllResults', { query: trimmedQuery }) }}</span>
        <ArrowRight class="size-3.5 shrink-0 text-muted-foreground" />
      </button>
    </div>
  </CommandDialog>
</template>
