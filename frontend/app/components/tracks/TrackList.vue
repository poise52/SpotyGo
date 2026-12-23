<script setup lang="ts">
import { Clock, Heart, ListPlus, Music2, Pause, Play, Shuffle, Volume2 } from '@lucide/vue'
import { ScrollArea } from '~/components/ui/scroll-area'
import { Skeleton } from '~/components/ui/skeleton'
import type { Track } from '~/bindings/spotygo/internal/domain/models'
import { formatArtists, formatDuration } from '~/utils/format'

const libraryStore = useLibraryStore()
const playerStore = usePlayerStore()

const isLikedView = computed(() => libraryStore.activeView === 'liked')
const headerTitle = computed(() => (isLikedView.value ? 'Любимые треки' : (libraryStore.activePlaylist?.name || 'Плейлист')))
const headerLabel = computed(() => (isLikedView.value ? 'Коллекция' : 'Плейлист'))
const headerDescription = computed(() => (isLikedView.value ? '' : (libraryStore.activePlaylist?.description || '')))
const headerOwner = computed(() => (isLikedView.value ? '' : (libraryStore.activePlaylist?.owner || '')))
const headerCover = computed(() => (isLikedView.value ? '' : (libraryStore.activePlaylist?.imageUrl || '')))
const displayedCount = computed(() => libraryStore.totalTracks || libraryStore.tracks.length)

const isCurrentContextActive = computed(() => {
  if (!libraryStore.tracks.length) return false
  if (libraryStore.activeContextUri && playerStore.state.contextUri === libraryStore.activeContextUri) {
    return true
  }
  return libraryStore.tracks.some(t => playerStore.isCurrentTrack(t.uri))
})

const isCurrentContextPlaying = computed(() => isCurrentContextActive.value && playerStore.isPlaying)

function playRow(track: Track) {
  if (playerStore.isCurrentTrack(track.uri)) {
    playerStore.togglePlay()
    return
  }
  playerStore.play(track.uri, libraryStore.activeContextUri)
}

function playHeaderAction() {
  if (isCurrentContextActive.value) {
    playerStore.togglePlay()
    return
  }
  const first = libraryStore.tracks[0]
  if (!first) return
  playerStore.play(first.uri, libraryStore.activeContextUri)
}
</script>

<template>
  <section class="flex-1 min-w-0 min-h-0 rounded-lg bg-card flex flex-col overflow-hidden">
    <ScrollArea class="h-full w-full">
      <div class="px-6 pt-6 pb-5 flex items-end gap-5 bg-gradient-to-b from-secondary/70 to-card">
        <div
          :class="[
            'size-[152px] rounded-md shrink-0 overflow-hidden flex items-center justify-center',
            isLikedView ? 'bg-primary/15 text-primary' : 'bg-secondary text-muted-foreground',
          ]"
        >
          <Heart v-if="isLikedView" class="size-16 fill-current" />
          <img
            v-else-if="headerCover"
            :src="headerCover"
            :alt="headerTitle"
            class="size-full object-cover"
          >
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
          <p class="text-sm text-muted-foreground tabular-nums">
            <span v-if="headerOwner" class="text-foreground font-medium">{{ headerOwner }}</span>
            <span v-if="headerOwner"> · </span>
            <span>{{ displayedCount }} треков</span>
          </p>
        </div>
      </div>

      <div class="px-6 py-4 flex items-center gap-4">
        <button
          type="button"
          :disabled="libraryStore.tracks.length === 0 && !isCurrentContextActive"
          aria-label="Воспроизвести"
          class="size-[52px] rounded-full bg-primary text-primary-foreground flex items-center justify-center hover:scale-[1.03] active:scale-95 transition-transform duration-150 disabled:opacity-40 disabled:pointer-events-none cursor-pointer"
          @click="playHeaderAction"
        >
          <Pause v-if="isCurrentContextPlaying" class="size-6 fill-current" />
          <Play v-else class="size-6 fill-current ml-0.5" />
        </button>

        <button
          type="button"
          aria-label="Перемешать"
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
        <div class="sticky top-0 z-10 bg-card grid grid-cols-[40px_1fr_minmax(140px,0.7fr)_88px] gap-3 items-center px-3 py-2 border-b border-border text-xs font-medium text-muted-foreground uppercase tracking-wider">
          <span class="text-right">#</span>
          <span>Название</span>
          <span>Альбом</span>
          <span class="flex justify-end pr-1">
            <Clock class="size-4" />
          </span>
        </div>

        <template v-if="libraryStore.loadingTracks">
          <div
            v-for="idx in 10"
            :key="idx"
            class="grid grid-cols-[40px_1fr_minmax(140px,0.7fr)_88px] gap-3 items-center px-3 py-2"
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
          class="py-16 flex flex-col items-center justify-center gap-3 text-muted-foreground"
        >
          <Music2 class="size-10 opacity-60" />
          <p class="text-sm">
            Здесь пока нет треков
          </p>
        </div>

        <div v-else class="mt-1 flex flex-col">
          <div
            v-for="(track, index) in libraryStore.tracks"
            :key="`${track.uri}-${index}`"
            class="grid grid-cols-[40px_1fr_minmax(140px,0.7fr)_88px] gap-3 items-center px-3 py-2 rounded-md group hover:bg-accent/70 transition-colors cursor-default"
            @dblclick="playRow(track)"
          >
            <div class="w-10 flex items-center justify-end">
              <div class="flex items-center justify-end group-hover:hidden group-focus-within:hidden">
                <Volume2
                  v-if="playerStore.isCurrentTrack(track.uri) && playerStore.isPlaying"
                  class="size-4 text-primary"
                />
                <span
                  v-else
                  :class="[
                    'text-sm tabular-nums',
                    playerStore.isCurrentTrack(track.uri) ? 'text-primary' : 'text-muted-foreground',
                  ]"
                >
                  {{ index + 1 }}
                </span>
              </div>

              <button
                type="button"
                aria-label="Воспроизвести трек"
                class="hidden group-hover:flex group-focus-within:flex size-7 items-center justify-center rounded text-foreground cursor-pointer"
                @click="playRow(track)"
              >
                <Pause
                  v-if="playerStore.isCurrentTrack(track.uri) && playerStore.isPlaying"
                  class="size-4 fill-current"
                />
                <Play v-else class="size-4 fill-current ml-0.5" />
              </button>
            </div>

            <div class="flex items-center gap-3 min-w-0">
              <img
                v-if="track.album?.imageUrl"
                :src="track.album.imageUrl"
                :alt="track.album?.name || track.name"
                class="size-10 rounded-sm object-cover shrink-0 bg-secondary"
                loading="lazy"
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
                    playerStore.isCurrentTrack(track.uri) ? 'text-primary' : 'text-foreground',
                  ]"
                >
                  {{ track.name }}
                </p>
                <p class="text-xs text-muted-foreground truncate">
                  {{ formatArtists(track.artists) }}
                </p>
              </div>
            </div>

            <span class="text-sm text-muted-foreground truncate">
              {{ track.album?.name }}
            </span>

            <div class="flex items-center justify-end gap-2">
              <button
                type="button"
                aria-label="Добавить в очередь"
                class="opacity-0 group-hover:opacity-100 focus-visible:opacity-100 size-7 rounded flex items-center justify-center text-muted-foreground hover:text-foreground transition-opacity cursor-pointer"
                @click.stop="playerStore.addToQueue(track.uri)"
              >
                <ListPlus class="size-4" />
              </button>
              <span class="text-xs text-muted-foreground tabular-nums w-10 text-right">
                {{ formatDuration(track.durationMs) }}
              </span>
            </div>
          </div>
        </div>
      </div>
    </ScrollArea>
  </section>
</template>
