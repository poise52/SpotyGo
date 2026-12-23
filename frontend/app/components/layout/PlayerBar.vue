<script setup lang="ts">
import {
  Loader2,
  Music2,
  Pause,
  Play,
  Repeat,
  Repeat1,
  Shuffle,
  SkipBack,
  SkipForward,
  Speaker,
  Volume1,
  Volume2,
  VolumeX,
} from '@lucide/vue'
import { Slider } from '~/components/ui/slider'
import { RepeatMode } from '~/bindings/spotygo/internal/domain/models'
import { formatArtists, formatDuration } from '~/utils/format'

const playerStore = usePlayerStore()
const { displayMs, onDrag, onCommit } = usePlayerProgress()

function onVolumeChange(values: number[] | undefined) {
  const next = values?.[0]
  if (next === undefined) return
  playerStore.setVolume(next)
}
</script>

<template>
  <footer class="h-[84px] shrink-0 px-4 bg-background flex items-center justify-between gap-4 select-none">
    <div class="w-[30%] min-w-[200px] flex items-center gap-3">
      <img
        v-if="playerStore.currentTrack?.album?.imageUrl"
        :src="playerStore.currentTrack.album.imageUrl"
        :alt="playerStore.currentTrack.name"
        class="size-14 rounded-md object-cover shrink-0 bg-card"
      >
      <div
        v-else
        class="size-14 rounded-md bg-card text-muted-foreground flex items-center justify-center shrink-0"
      >
        <Music2 class="size-5" />
      </div>

      <div class="min-w-0 flex-1">
        <template v-if="playerStore.currentTrack">
          <p class="text-sm font-medium text-foreground truncate">
            {{ playerStore.currentTrack.name }}
          </p>
          <p class="text-xs text-muted-foreground truncate">
            {{ formatArtists(playerStore.currentTrack.artists) }}
          </p>
        </template>
        <p v-else class="text-sm text-muted-foreground truncate">
          Ничего не играет
        </p>
      </div>
    </div>

    <div class="w-[40%] max-w-[620px] flex flex-col items-center gap-1.5">
      <div class="flex items-center gap-4">
        <button
          type="button"
          aria-label="Перемешать"
          :class="[
            'relative size-8 rounded-full flex items-center justify-center transition-colors cursor-pointer',
            playerStore.state.shuffle
              ? 'text-primary'
              : 'text-muted-foreground hover:text-foreground',
          ]"
          @click="playerStore.toggleShuffle()"
        >
          <Shuffle class="size-4" />
          <span
            v-if="playerStore.state.shuffle"
            class="absolute bottom-0.5 size-1 rounded-full bg-primary"
          />
        </button>

        <button
          type="button"
          aria-label="Предыдущий трек"
          class="size-8 rounded-full flex items-center justify-center text-muted-foreground hover:text-foreground transition-colors cursor-pointer"
          @click="playerStore.prev()"
        >
          <SkipBack class="size-4 fill-current" />
        </button>

        <button
          type="button"
          aria-label="Воспроизвести или пауза"
          class="size-9 rounded-full bg-foreground text-background flex items-center justify-center hover:scale-[1.04] active:scale-95 transition-transform duration-150 cursor-pointer"
          @click="playerStore.togglePlay()"
        >
          <Loader2 v-if="playerStore.isLoading" class="size-4 animate-spin" />
          <Pause v-else-if="playerStore.isPlaying" class="size-4 fill-current" />
          <Play v-else class="size-4 fill-current ml-0.5" />
        </button>

        <button
          type="button"
          aria-label="Следующий трек"
          class="size-8 rounded-full flex items-center justify-center text-muted-foreground hover:text-foreground transition-colors cursor-pointer"
          @click="playerStore.next()"
        >
          <SkipForward class="size-4 fill-current" />
        </button>

        <button
          type="button"
          aria-label="Повтор"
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

    <div class="w-[30%] min-w-[180px] flex items-center justify-end gap-2.5">
      <div class="hidden md:flex items-center gap-1.5 text-xs text-muted-foreground mr-1 min-w-0">
        <Speaker class="size-3.5 text-primary shrink-0" />
        <span class="truncate">{{ playerStore.state.deviceName || 'SpotyGo' }}</span>
      </div>

      <button
        type="button"
        aria-label="Громкость"
        class="size-8 rounded-full flex items-center justify-center text-muted-foreground hover:text-foreground transition-colors cursor-pointer shrink-0"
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
      />
    </div>
  </footer>
</template>
