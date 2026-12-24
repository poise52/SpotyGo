<script setup lang="ts">
import { Loader2, Pause, Play, Repeat, Repeat1, Shuffle, SkipBack, SkipForward } from '@lucide/vue'
import { RepeatMode } from '~/bindings/spotygo/internal/domain/models'
import ModeButton from '~/components/player/ModeButton.vue'

defineProps<{ large?: boolean }>()

const playerStore = usePlayerStore()
const { t } = useI18n()

const SKIP_BUTTON = 'size-8 rounded-full flex items-center justify-center text-muted-foreground hover:text-foreground transition-colors cursor-pointer shrink-0'
</script>

<template>
  <div :class="['flex items-center', large ? 'gap-1' : 'gap-4']">
    <ModeButton
      :label="t('player.shuffle')"
      :active="playerStore.state.shuffle"
      :disabled="!playerStore.state.canShuffle"
      @click="playerStore.toggleShuffle()"
    >
      <Shuffle class="size-4" />
    </ModeButton>

    <button type="button" :aria-label="t('player.previous')" :class="SKIP_BUTTON" @click="playerStore.prev()">
      <SkipBack :class="['fill-current', large ? 'size-5' : 'size-4']" />
    </button>

    <button
      type="button"
      :aria-label="t('player.playPause')"
      :class="[
        'rounded-full bg-foreground text-background flex items-center justify-center hover:scale-[1.04] active:scale-95 transition-transform duration-150 cursor-pointer shrink-0',
        large ? 'size-12 [&_svg]:size-5' : 'size-9 [&_svg]:size-4',
      ]"
      @click="playerStore.togglePlay()"
    >
      <Loader2 v-if="playerStore.isLoading" class="animate-spin" />
      <Pause v-else-if="playerStore.isPlaying" class="fill-current" />
      <Play v-else class="fill-current ml-0.5" />
    </button>

    <button type="button" :aria-label="t('player.next')" :class="SKIP_BUTTON" @click="playerStore.next()">
      <SkipForward :class="['fill-current', large ? 'size-5' : 'size-4']" />
    </button>

    <ModeButton
      :label="t('player.repeat')"
      :active="playerStore.state.repeat !== RepeatMode.RepeatOff"
      :disabled="!playerStore.state.canRepeat"
      @click="playerStore.cycleRepeat()"
    >
      <Repeat1 v-if="playerStore.state.repeat === RepeatMode.RepeatTrack" class="size-4" />
      <Repeat v-else class="size-4" />
    </ModeButton>
  </div>
</template>
