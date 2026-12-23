<script setup lang="ts">
import { ListOrdered, Music2, Radio, Volume2, X } from '@lucide/vue'
import { ScrollArea } from '~/components/ui/scroll-area'
import type { Artist, Track } from '~/bindings/spotygo/internal/domain/models'
import { formatArtists, formatDuration } from '~/utils/format'

const playerStore = usePlayerStore()
const libraryStore = useLibraryStore()

function playQueueTrack(track: Track) {
  playerStore.play(track.uri, playerStore.state.contextUri || '')
}

function openArtist(artist: Artist) {
  if (!artist.uri) return
  libraryStore.openArtist(artist)
}
</script>

<template>
  <aside class="w-[280px] shrink-0 rounded-lg bg-card flex flex-col overflow-hidden">
    <div class="px-4 pt-3.5 pb-2.5 flex items-center justify-between gap-2 shrink-0 border-b border-border/60">
      <div class="flex items-center gap-2 text-foreground min-w-0">
        <ListOrdered class="size-4 text-muted-foreground shrink-0" />
        <h2 class="font-heading text-sm font-semibold truncate">
          Очередь
        </h2>
        <span
          v-if="playerStore.queue.length > 0"
          class="text-xs text-muted-foreground tabular-nums"
        >
          {{ playerStore.queue.length }}
        </span>
      </div>

      <button
        type="button"
        aria-label="Закрыть очередь"
        class="size-7 rounded-full flex items-center justify-center text-muted-foreground hover:text-foreground hover:bg-accent transition-colors cursor-pointer shrink-0"
        @click="playerStore.toggleQueue()"
      >
        <X class="size-4" />
      </button>
    </div>

    <div
      v-if="playerStore.isJam"
      class="mx-3 mt-2.5 px-2.5 py-1.5 rounded-md bg-primary/15 text-primary flex items-center gap-2 text-xs font-medium shrink-0"
    >
      <Radio class="size-3.5 shrink-0" />
      <span class="truncate">Джем активен</span>
    </div>

    <ScrollArea class="flex-1 min-h-0 px-2 py-3">
      <div class="flex flex-col gap-4 pr-1">
        <div class="flex flex-col gap-1.5">
          <p class="px-2 text-xs font-semibold text-muted-foreground uppercase tracking-wider">
            Сейчас играет
          </p>

          <div
            v-if="playerStore.currentTrack"
            class="flex items-center gap-3 p-2 rounded-md bg-secondary/70"
          >
            <img
              v-if="playerStore.currentTrack.album?.imageUrl"
              :src="playerStore.currentTrack.album.imageUrl"
              :alt="playerStore.currentTrack.name"
              class="size-11 rounded object-cover shrink-0 bg-secondary"
              decoding="async"
            >
            <div
              v-else
              class="size-11 rounded bg-secondary text-muted-foreground flex items-center justify-center shrink-0"
            >
              <Music2 class="size-4" />
            </div>

            <div class="min-w-0 flex-1">
              <p class="text-sm font-medium text-primary truncate">
                {{ playerStore.currentTrack.name }}
              </p>
              <p class="text-xs text-muted-foreground truncate">
                <template v-if="playerStore.currentTrack.artists?.length">
                  <template v-for="(artist, idx) in playerStore.currentTrack.artists" :key="artist.uri || idx">
                    <button
                      v-if="artist.uri"
                      type="button"
                      class="hover:text-foreground hover:underline cursor-pointer"
                      @click="openArtist(artist)"
                    >
                      {{ artist.name }}
                    </button>
                    <span v-else>{{ artist.name }}</span>
                    <span v-if="idx < playerStore.currentTrack.artists.length - 1">, </span>
                  </template>
                </template>
                <span v-else>{{ formatArtists(playerStore.currentTrack.artists) }}</span>
              </p>
            </div>

            <Volume2
              v-if="playerStore.isPlaying"
              class="size-4 text-primary shrink-0 mr-1"
            />
          </div>

          <p
            v-else
            class="px-2 py-2 text-xs text-muted-foreground"
          >
            Ничего не играет
          </p>
        </div>

        <div class="flex flex-col gap-1">
          <p class="px-2 text-xs font-semibold text-muted-foreground uppercase tracking-wider">
            Далее
          </p>

          <div
            v-if="playerStore.queue.length === 0"
            class="px-2 py-8 flex flex-col items-center justify-center gap-2 text-center text-muted-foreground"
          >
            <ListOrdered class="size-8 opacity-50" />
            <p class="text-xs">
              Очередь пуста
            </p>
          </div>

          <button
            v-for="(track, index) in playerStore.queue"
            :key="`${track.uri}-${index}`"
            type="button"
            class="w-full flex items-center gap-2.5 p-2 rounded-md text-left hover:bg-accent/70 transition-colors cursor-pointer group"
            @click="playQueueTrack(track)"
          >
            <img
              v-if="track.album?.imageUrl"
              :src="track.album.imageUrl"
              :alt="track.name"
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
              <p class="text-sm font-medium text-foreground truncate group-hover:text-primary transition-colors">
                {{ track.name }}
              </p>
              <p class="text-xs text-muted-foreground truncate">
                {{ formatArtists(track.artists) }}
              </p>
            </div>

            <span
              v-if="track.durationMs > 0"
              class="text-[11px] text-muted-foreground tabular-nums shrink-0"
            >
              {{ formatDuration(track.durationMs) }}
            </span>
          </button>
        </div>
      </div>
    </ScrollArea>
  </aside>
</template>
