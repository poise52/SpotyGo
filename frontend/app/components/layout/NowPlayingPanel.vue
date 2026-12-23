<script setup lang="ts">
import {
  ChevronRight,
  Heart,
  ListOrdered,
  ListPlus,
  Music2,
  Play,
  Radio,
  UserRound,
  X,
} from '@lucide/vue'
import TrackContextMenu from '~/components/tracks/TrackContextMenu.vue'
import { Skeleton } from '~/components/ui/skeleton'
import type { Artist, Track } from '~/bindings/spotygo/internal/domain/models'
import { formatArtists } from '~/utils/format'

const playerStore = usePlayerStore()
const libraryStore = useLibraryStore()
const { t } = useI18n()

const currentTrack = computed(() => playerStore.currentTrack)
const isCurrentLiked = computed(() =>
  Boolean(currentTrack.value?.uri && libraryStore.likedMap[currentTrack.value.uri]),
)
const primaryArtist = computed<Artist | null>(() => {
  const fromTrack = currentTrack.value?.artists?.[0] ?? null
  if (playerStore.currentArtist) {
    if (!fromTrack || playerStore.currentArtist.uri === fromTrack.uri) {
      return playerStore.currentArtist
    }
  }
  return fromTrack
})
const nextTrack = computed<Track | null>(() => playerStore.effectiveQueue[0] ?? null)

function openCurrentAlbum() {
  const album = currentTrack.value?.album
  if (!album?.uri) return
  void libraryStore.openAlbum(album)
}

function openArtistTarget(artist: Artist | null) {
  if (!artist?.uri) return
  void libraryStore.openArtist(artist)
}

function playNextTrack() {
  if (!nextTrack.value) return
  const ctxUri = playerStore.state.contextUri || ''
  if (ctxUri.startsWith('spotify:playlist:') || ctxUri.startsWith('spotify:album:')) {
    void playerStore.play(nextTrack.value.uri, ctxUri)
    return
  }
  void playerStore.playTracks(
    playerStore.effectiveQueue.map(tr => tr.uri),
    nextTrack.value.uri,
  )
}
</script>

<template>
  <aside class="w-[296px] shrink-0 rounded-lg bg-card flex flex-col overflow-hidden">
    <div class="h-11 px-3 flex items-center justify-between gap-2 shrink-0 border-b border-border/60">
      <button
        v-if="currentTrack?.album?.uri && currentTrack.album.name"
        type="button"
        class="text-xs font-semibold text-foreground hover:underline truncate text-left cursor-pointer min-w-0"
        @click="openCurrentAlbum"
      >
        {{ currentTrack.album.name }}
      </button>
      <h2 v-else class="font-heading text-xs font-semibold text-foreground truncate min-w-0">
        {{ t('nowPlaying.title') }}
      </h2>

      <button
        type="button"
        :aria-label="t('nowPlaying.close')"
        class="size-7 rounded-full flex items-center justify-center text-muted-foreground hover:text-foreground hover:bg-accent transition-colors cursor-pointer shrink-0"
        @click="playerStore.closeRightPanel()"
      >
        <X class="size-4" />
      </button>
    </div>

    <div class="flex-1 min-h-0 overflow-y-auto overflow-x-hidden track-scroll px-3 py-3">
      <div v-if="currentTrack" class="flex flex-col gap-4 pr-1">
        <TrackContextMenu :track="currentTrack">
          <button
            type="button"
            :aria-label="currentTrack.album?.name || currentTrack.name"
            class="w-full aspect-square rounded-md overflow-hidden bg-secondary flex items-center justify-center cursor-pointer group"
            @click="openCurrentAlbum"
          >
            <img
              v-if="currentTrack.album?.imageUrl"
              :src="currentTrack.album.imageUrl"
              :alt="currentTrack.album?.name || currentTrack.name"
              class="size-full object-cover"
              decoding="async"
            >
            <Music2 v-else class="size-12 text-muted-foreground" />
          </button>
        </TrackContextMenu>

        <div class="flex items-start justify-between gap-2 min-w-0">
          <div class="min-w-0 flex-1">
            <button
              v-if="currentTrack.album?.uri"
              type="button"
              class="block max-w-full font-heading text-lg font-bold leading-snug text-foreground hover:underline truncate text-left cursor-pointer"
              @click="openCurrentAlbum"
            >
              {{ currentTrack.name }}
            </button>
            <p v-else class="font-heading text-lg font-bold leading-snug text-foreground truncate">
              {{ currentTrack.name }}
            </p>

            <p class="text-sm text-muted-foreground truncate mt-0.5">
              <template v-if="currentTrack.artists?.length">
                <template
                  v-for="(artist, idx) in currentTrack.artists"
                  :key="artist.uri || idx"
                >
                  <button
                    v-if="artist.uri"
                    type="button"
                    class="hover:text-foreground hover:underline cursor-pointer"
                    @click="openArtistTarget(artist)"
                  >
                    {{ artist.name }}
                  </button>
                  <span v-else>{{ artist.name }}</span>
                  <span v-if="idx < currentTrack.artists.length - 1">, </span>
                </template>
              </template>
              <span v-else>{{ formatArtists(currentTrack.artists) }}</span>
            </p>
          </div>

          <div class="flex items-center gap-0.5 shrink-0 pt-0.5">
            <button
              type="button"
              :aria-label="isCurrentLiked ? t('tracklist.unlike') : t('tracklist.like')"
              :class="[
                'size-8 rounded-full flex items-center justify-center transition-colors cursor-pointer',
                isCurrentLiked
                  ? 'text-primary'
                  : 'text-muted-foreground hover:text-foreground hover:bg-accent',
              ]"
              @click="libraryStore.toggleLike(currentTrack.uri)"
            >
              <Heart :class="['size-4', isCurrentLiked ? 'fill-current' : '']" />
            </button>

            <button
              type="button"
              :aria-label="t('tracklist.addToQueue')"
              class="size-8 rounded-full flex items-center justify-center text-muted-foreground hover:text-foreground hover:bg-accent transition-colors cursor-pointer"
              @click="playerStore.addToQueue(currentTrack.uri)"
            >
              <ListPlus class="size-4" />
            </button>
          </div>
        </div>

        <button
          v-if="playerStore.isJam"
          type="button"
          class="w-fit inline-flex items-center gap-1.5 rounded-full bg-primary/15 text-primary px-3 py-1 text-xs font-medium hover:bg-primary/25 transition-colors cursor-pointer"
          @click="playerStore.openQueue()"
        >
          <Radio class="size-3.5 shrink-0" />
          <span>{{ t('nowPlaying.jamActive') }}</span>
        </button>

        <div
          v-if="primaryArtist"
          role="button"
          tabindex="0"
          class="rounded-lg bg-secondary/60 hover:bg-secondary overflow-hidden transition-colors cursor-pointer group"
          @click="openArtistTarget(primaryArtist)"
          @keydown.enter.prevent="openArtistTarget(primaryArtist)"
        >
          <div class="relative h-36 w-full bg-accent overflow-hidden flex items-center justify-center">
            <Skeleton v-if="playerStore.loadingCurrentArtist && !primaryArtist.imageUrl" class="size-full rounded-none" />
            <img
              v-else-if="primaryArtist.imageUrl"
              :src="primaryArtist.imageUrl"
              :alt="primaryArtist.name"
              class="size-full object-cover object-top"
              decoding="async"
            >
            <UserRound v-else class="size-10 text-muted-foreground" />
            <span class="absolute left-3 top-2.5 rounded-full bg-black/55 px-2.5 py-0.5 text-[11px] font-semibold text-foreground">
              {{ t('nowPlaying.aboutArtist') }}
            </span>
          </div>

          <div class="p-3 flex items-center justify-between gap-2">
            <div class="min-w-0 flex-1">
              <p class="text-sm font-semibold text-foreground truncate">
                {{ primaryArtist.name }}
              </p>
              <p class="text-xs text-muted-foreground truncate mt-0.5">
                {{ t('nowPlaying.openArtist') }}
              </p>
            </div>
            <ChevronRight class="size-4 text-muted-foreground group-hover:text-foreground transition-colors shrink-0" />
          </div>
        </div>

        <div class="rounded-lg bg-secondary/60 p-3 flex flex-col gap-2">
          <div class="flex items-center justify-between gap-2">
            <span class="text-xs font-semibold text-foreground">
              {{ t('nowPlaying.nextInQueue') }}
            </span>
            <button
              type="button"
              class="text-[11px] font-medium text-muted-foreground hover:text-foreground hover:underline cursor-pointer shrink-0"
              @click="playerStore.openQueue()"
            >
              {{ t('nowPlaying.openQueue') }}
            </button>
          </div>

          <TrackContextMenu v-if="nextTrack" :track="nextTrack">
            <button
              type="button"
              class="w-full flex items-center gap-2.5 p-1.5 -mx-1.5 rounded-md text-left hover:bg-accent transition-colors cursor-pointer group"
              @click="playNextTrack"
            >
              <div class="relative size-10 rounded-sm overflow-hidden shrink-0 bg-accent">
                <img
                  v-if="nextTrack.album?.imageUrl"
                  :src="nextTrack.album.imageUrl"
                  :alt="nextTrack.name"
                  class="size-full object-cover"
                  loading="lazy"
                  decoding="async"
                >
                <div v-else class="size-full flex items-center justify-center text-muted-foreground">
                  <Music2 class="size-4" />
                </div>
                <span class="absolute inset-0 bg-black/55 opacity-0 group-hover:opacity-100 flex items-center justify-center text-white transition-opacity">
                  <Play class="size-3.5 fill-current ml-0.5" />
                </span>
              </div>

              <div class="min-w-0 flex-1">
                <p class="text-xs font-medium text-foreground truncate group-hover:text-primary transition-colors">
                  {{ nextTrack.name }}
                </p>
                <p class="text-[11px] text-muted-foreground truncate">
                  {{ formatArtists(nextTrack.artists) }}
                </p>
              </div>
            </button>
          </TrackContextMenu>

          <div v-else class="py-2 flex items-center gap-2 text-xs text-muted-foreground">
            <ListOrdered class="size-4 opacity-60 shrink-0" />
            <span>{{ t('nowPlaying.queueEmpty') }}</span>
          </div>
        </div>
      </div>

      <div
        v-else
        class="py-16 px-4 flex flex-col items-center justify-center gap-2 text-center text-muted-foreground"
      >
        <Music2 class="size-9 opacity-50" />
        <p class="text-xs">
          {{ t('nowPlaying.nothingPlaying') }}
        </p>
      </div>
    </div>
  </aside>
</template>
