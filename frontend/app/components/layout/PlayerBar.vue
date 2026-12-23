<script setup lang="ts">
import {
  Check,
  ChevronDown,
  ChevronUp,
  Heart,
  Laptop,
  ListOrdered,
  Loader2,
  Music2,
  Pause,
  Play,
  RefreshCw,
  Repeat,
  Repeat1,
  Shuffle,
  SkipBack,
  SkipForward,
  Smartphone,
  Sparkles,
  Speaker,
  SquarePlay,
  Tv,
  Users,
  Volume1,
  Volume2,
  VolumeX,
} from '@lucide/vue'
import {
  PopoverContent,
  PopoverPortal,
  PopoverRoot,
  PopoverTrigger,
} from 'reka-ui'
import TrackContextMenu from '~/components/tracks/TrackContextMenu.vue'
import { Slider } from '~/components/ui/slider'
import { RepeatMode } from '~/bindings/spotygo/internal/domain/models'
import { formatArtists, formatDuration } from '~/utils/format'

const playerStore = usePlayerStore()
const libraryStore = useLibraryStore()
const { displayMs, onDrag, onCommit } = usePlayerProgress()
const { t } = useI18n()

const devicesOpen = ref(false)

const isCurrentLiked = computed(() => {
  const uri = playerStore.currentTrack?.uri
  return Boolean(uri && libraryStore.likedMap[uri])
})

function onVolumeChange(values: number[] | undefined) {
  const next = values?.[0]
  if (next === undefined) return
  playerStore.setVolume(next)
}

function onVolumeCommit(values: number[] | undefined) {
  const next = values?.[0]
  if (next === undefined) return
  void playerStore.commitVolume(next)
}

function onDevicesOpenChange(open: boolean) {
  devicesOpen.value = open
  if (open) {
    void playerStore.loadDevices()
  }
}

function deviceIcon(type: string) {
  const normalized = type.toLowerCase()
  if (normalized.includes('computer') || normalized.includes('laptop')) return Laptop
  if (normalized.includes('smartphone') || normalized.includes('phone')) return Smartphone
  if (normalized.includes('tv')) return Tv
  return Speaker
}

function openCurrentAlbum() {
  const album = playerStore.currentTrack?.album
  if (!album?.uri) return
  libraryStore.openAlbum(album)
}

function openQueuePanel() {
  playerStore.openQueue()
}

async function selectDevice(deviceId: string) {
  await playerStore.transferDevice(deviceId)
  devicesOpen.value = false
}
</script>

<template>
  <footer class="shrink-0 bg-background flex flex-col select-none">
    <div class="h-[84px] px-4 flex items-center justify-between gap-4">
      <TrackContextMenu v-if="playerStore.currentTrack" :track="playerStore.currentTrack">
        <div class="w-[30%] min-w-[210px] flex items-center gap-3">
          <button
            type="button"
            :aria-label="t('player.nowPlayingView')"
            class="relative size-14 rounded-md overflow-hidden shrink-0 bg-card group cursor-pointer"
            @click="playerStore.toggleNowPlaying()"
          >
            <img
              v-if="playerStore.currentTrack.album?.imageUrl"
              :src="playerStore.currentTrack.album.imageUrl"
              :alt="playerStore.currentTrack.name"
              class="size-full object-cover"
              decoding="async"
            >
            <div
              v-else
              class="size-full text-muted-foreground flex items-center justify-center"
            >
              <Music2 class="size-5" />
            </div>
            <span class="absolute top-1 right-1 size-5 rounded-full bg-black/65 text-white flex items-center justify-center opacity-0 group-hover:opacity-100 focus-visible:opacity-100 transition-opacity">
              <ChevronDown v-if="playerStore.nowPlayingOpen" class="size-3.5" />
              <ChevronUp v-else class="size-3.5" />
            </span>
          </button>

          <div class="min-w-0 flex-1">
            <button
              v-if="playerStore.currentTrack.album?.uri"
              type="button"
              class="block max-w-full text-sm font-medium text-foreground hover:underline truncate text-left cursor-pointer"
              @click="openCurrentAlbum"
            >
              {{ playerStore.currentTrack.name }}
            </button>
            <p v-else class="text-sm font-medium text-foreground truncate">
              {{ playerStore.currentTrack.name }}
            </p>

            <p class="text-xs text-muted-foreground truncate">
              <template v-if="playerStore.currentTrack.artists?.length">
                <template
                  v-for="(artist, idx) in playerStore.currentTrack.artists"
                  :key="artist.uri || idx"
                >
                  <button
                    v-if="artist.uri"
                    type="button"
                    class="hover:text-foreground hover:underline cursor-pointer"
                    @click="libraryStore.openArtist(artist)"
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

          <button
            type="button"
            :aria-label="isCurrentLiked ? t('tracklist.unlike') : t('tracklist.like')"
            :class="[
              'size-8 rounded-full flex items-center justify-center transition-colors cursor-pointer shrink-0',
              isCurrentLiked
                ? 'text-primary'
                : 'text-muted-foreground hover:text-foreground',
            ]"
            @click="libraryStore.toggleLike(playerStore.currentTrack.uri)"
          >
            <Heart :class="['size-4', isCurrentLiked ? 'fill-current' : '']" />
          </button>
        </div>
      </TrackContextMenu>

      <div v-else class="w-[30%] min-w-[210px] flex items-center gap-3">
        <div class="size-14 rounded-md bg-card text-muted-foreground flex items-center justify-center shrink-0">
          <Music2 class="size-5" />
        </div>
        <div class="min-w-0 flex-1">
          <p class="text-sm text-muted-foreground truncate">
            {{ t('player.nothingPlaying') }}
          </p>
        </div>
      </div>

      <div class="w-[40%] max-w-[620px] flex flex-col items-center gap-1.5">
        <div class="flex items-center gap-4">
          <button
            type="button"
            :aria-label="playerStore.isSmartShuffle ? t('player.smartShuffle') : t('player.shuffle')"
            :title="playerStore.isSmartShuffle ? t('player.smartShuffle') : t('player.shuffle')"
            :class="[
              'relative size-8 rounded-full flex items-center justify-center transition-colors cursor-pointer',
              playerStore.state.shuffle || playerStore.isSmartShuffle
                ? 'text-primary'
                : 'text-muted-foreground hover:text-foreground',
            ]"
            @click="playerStore.toggleShuffle()"
          >
            <Shuffle class="size-4" />
            <Sparkles
              v-if="playerStore.isSmartShuffle"
              class="size-2.5 text-primary absolute top-1 right-0.5"
            />
            <span
              v-if="playerStore.state.shuffle || playerStore.isSmartShuffle"
              class="absolute bottom-0.5 size-1 rounded-full bg-primary"
            />
          </button>

          <button
            type="button"
            :aria-label="t('player.previous')"
            class="size-8 rounded-full flex items-center justify-center text-muted-foreground hover:text-foreground transition-colors cursor-pointer"
            @click="playerStore.prev()"
          >
            <SkipBack class="size-4 fill-current" />
          </button>

          <button
            type="button"
            :aria-label="t('player.playPause')"
            class="size-9 rounded-full bg-foreground text-background flex items-center justify-center hover:scale-[1.04] active:scale-95 transition-transform duration-150 cursor-pointer"
            @click="playerStore.togglePlay()"
          >
            <Loader2 v-if="playerStore.isLoading" class="size-4 animate-spin" />
            <Pause v-else-if="playerStore.isPlaying" class="size-4 fill-current" />
            <Play v-else class="size-4 fill-current ml-0.5" />
          </button>

          <button
            type="button"
            :aria-label="t('player.next')"
            class="size-8 rounded-full flex items-center justify-center text-muted-foreground hover:text-foreground transition-colors cursor-pointer"
            @click="playerStore.next()"
          >
            <SkipForward class="size-4 fill-current" />
          </button>

          <button
            type="button"
            :aria-label="t('player.repeat')"
            :class="[
              'relative size-8 rounded-full flex items-center justify-center transition-colors cursor-pointer',
              playerStore.state.repeat !== RepeatMode.RepeatOff
                ? 'text-primary'
                : 'text-muted-foreground hover:text-foreground',
            ]"
            @click="playerStore.cycleRepeat()"
          >
            <Repeat1 v-if="playerStore.state.repeat === RepeatMode.RepeatTrack" class="size-4" />
            <Repeat v-else class="size-4" />
            <span
              v-if="playerStore.state.repeat !== RepeatMode.RepeatOff"
              class="absolute bottom-0.5 size-1 rounded-full bg-primary"
            />
          </button>
        </div>

        <div class="w-full flex items-center gap-2.5">
          <span class="text-[11px] text-muted-foreground tabular-nums w-9 text-right">
            {{ formatDuration(displayMs) }}
          </span>

          <Slider
            :model-value="[displayMs]"
            :max="Math.max(playerStore.state.durationMs, 1)"
            :step="1000"
            :disabled="!playerStore.currentTrack"
            class="flex-1 cursor-pointer [&_[data-slot=slider-track]]:h-1 [&_[data-slot=slider-thumb]]:size-3 [&_[data-slot=slider-thumb]]:opacity-0 hover:[&_[data-slot=slider-thumb]]:opacity-100 focus-within:[&_[data-slot=slider-thumb]]:opacity-100 [&_[data-slot=slider-range]]:bg-foreground hover:[&_[data-slot=slider-range]]:bg-primary"
            @update:model-value="onDrag"
            @value-commit="onCommit"
          />

          <span class="text-[11px] text-muted-foreground tabular-nums w-9 text-left">
            {{ formatDuration(playerStore.state.durationMs) }}
          </span>
        </div>
      </div>

      <div class="w-[30%] min-w-[200px] flex items-center justify-end gap-1.5">
        <button
          type="button"
          :aria-label="t('player.nowPlayingView')"
          :class="[
            'relative size-8 rounded-full flex items-center justify-center transition-colors cursor-pointer shrink-0',
            playerStore.nowPlayingOpen
              ? 'text-primary'
              : 'text-muted-foreground hover:text-foreground',
          ]"
          @click="playerStore.toggleNowPlaying()"
        >
          <SquarePlay class="size-4" />
          <span
            v-if="playerStore.nowPlayingOpen"
            class="absolute bottom-0.5 size-1 rounded-full bg-primary"
          />
        </button>

        <button
          type="button"
          :aria-label="t('player.queue')"
          :class="[
            'relative size-8 rounded-full flex items-center justify-center transition-colors cursor-pointer shrink-0',
            playerStore.queueOpen
              ? 'text-primary'
              : 'text-muted-foreground hover:text-foreground',
          ]"
          @click="playerStore.toggleQueue()"
        >
          <ListOrdered class="size-4" />
          <span
            v-if="playerStore.queueOpen"
            class="absolute bottom-0.5 size-1 rounded-full bg-primary"
          />
        </button>

        <PopoverRoot :open="devicesOpen" @update:open="onDevicesOpenChange">
          <PopoverTrigger as-child>
            <button
              type="button"
              :aria-label="t('player.devices')"
              :class="[
                'relative size-8 rounded-full flex items-center justify-center transition-colors cursor-pointer shrink-0',
                devicesOpen
                  ? 'text-primary bg-card'
                  : 'text-muted-foreground hover:text-foreground',
              ]"
            >
              <Speaker class="size-4" />
            </button>
          </PopoverTrigger>

          <PopoverPortal>
            <PopoverContent
              side="top"
              :side-offset="10"
              align="end"
              class="z-50 w-64 rounded-lg bg-popover border border-border p-2 text-popover-foreground shadow-xl outline-none"
            >
              <div class="px-2 py-1.5 flex items-center justify-between gap-2 border-b border-border/60 mb-1.5">
                <span class="text-xs font-semibold text-foreground">
                  {{ t('player.devicesTitle') }}
                </span>
                <button
                  type="button"
                  :aria-label="t('player.refreshDevices')"
                  class="size-6 rounded flex items-center justify-center text-muted-foreground hover:text-foreground hover:bg-accent transition-colors cursor-pointer"
                  @click="playerStore.loadDevices()"
                >
                  <RefreshCw :class="['size-3.5', playerStore.loadingDevices ? 'animate-spin' : '']" />
                </button>
              </div>

              <div
                v-if="playerStore.loadingDevices && playerStore.devices.length === 0"
                class="py-6 flex items-center justify-center gap-2 text-xs text-muted-foreground"
              >
                <Loader2 class="size-4 animate-spin" />
                <span>{{ t('player.searchingDevices') }}</span>
              </div>

              <p
                v-else-if="playerStore.devices.length === 0"
                class="px-2 py-5 text-center text-xs text-muted-foreground"
              >
                {{ t('player.noDevices') }}
              </p>

              <div v-else class="flex flex-col gap-0.5 max-h-60 overflow-y-auto track-scroll">
                <button
                  v-for="device in playerStore.devices"
                  :key="device.id"
                  type="button"
                  :class="[
                    'w-full flex items-center gap-2.5 px-2 py-2 rounded-md text-left transition-colors cursor-pointer',
                    device.isActive
                      ? 'bg-primary/15 text-primary'
                      : 'hover:bg-accent text-foreground',
                  ]"
                  @click="selectDevice(device.id)"
                >
                  <component :is="deviceIcon(device.type)" class="size-4 shrink-0" />
                  <div class="min-w-0 flex-1">
                    <p class="text-xs font-medium truncate">
                      {{ device.name }}
                    </p>
                    <p
                      :class="[
                        'text-[11px] truncate tabular-nums',
                        device.isActive ? 'text-primary/90' : 'text-muted-foreground',
                      ]"
                    >
                      {{ device.isActive ? t('player.deviceActive') : device.type || t('player.deviceFallback') }}
                      <span> · {{ device.volume }}%</span>
                    </p>
                  </div>
                  <Check v-if="device.isActive" class="size-3.5 shrink-0" />
                </button>
              </div>
            </PopoverContent>
          </PopoverPortal>
        </PopoverRoot>

        <button
          type="button"
          :aria-label="t('player.volume')"
          class="size-8 rounded-full flex items-center justify-center text-muted-foreground hover:text-foreground transition-colors cursor-pointer shrink-0 ml-1"
          @click="playerStore.toggleMute()"
        >
          <VolumeX v-if="playerStore.state.volume === 0" class="size-4" />
          <Volume1 v-else-if="playerStore.state.volume < 50" class="size-4" />
          <Volume2 v-else class="size-4" />
        </button>

        <Slider
          :model-value="[playerStore.state.volume]"
          :max="100"
          :step="1"
          class="w-24 cursor-pointer [&_[data-slot=slider-track]]:h-1 [&_[data-slot=slider-thumb]]:size-3 [&_[data-slot=slider-thumb]]:opacity-0 hover:[&_[data-slot=slider-thumb]]:opacity-100 focus-within:[&_[data-slot=slider-thumb]]:opacity-100 [&_[data-slot=slider-range]]:bg-foreground hover:[&_[data-slot=slider-range]]:bg-primary"
          @update:model-value="onVolumeChange"
          @value-commit="onVolumeCommit"
        />
      </div>
    </div>

    <button
      v-if="playerStore.isJam"
      type="button"
      class="bg-primary text-primary-foreground h-6 px-4 text-xs font-semibold flex items-center justify-end gap-2 w-full cursor-pointer hover:brightness-95 transition-[filter]"
      @click="openQueuePanel"
    >
      <Users class="size-3.5 shrink-0" />
      <span>{{ t('player.jamBanner') }}</span>
    </button>
  </footer>
</template>
