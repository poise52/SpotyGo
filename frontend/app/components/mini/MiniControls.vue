<script setup lang="ts">
import { Share2 } from '@lucide/vue'
import type { Track } from '~/bindings/spotygo/internal/domain/models'
import PlaybackProgress from '~/components/player/PlaybackProgress.vue'
import TransportControls from '~/components/player/TransportControls.vue'
import VolumeIcon from '~/components/player/VolumeIcon.vue'
import VolumeSlider from '~/components/player/VolumeSlider.vue'
import { trackShareUrl } from '~/utils/spotifyLink'

defineProps<{ track: Track }>()

const { t } = useI18n()
const copyText = useCopyText()

const volumeOpen = ref(false)

const SIDE_BUTTON = 'size-8 rounded-full flex items-center justify-center transition-colors cursor-pointer shrink-0'
</script>

<template>
  <div class="flex flex-col bg-black/65 p-2 [--muted-foreground:oklch(0.88_0_0)] [&_[data-slot=slider-track]]:bg-white/25">
    <div class="relative flex-1 min-h-0 flex items-center justify-center gap-1">
      <VolumeSlider v-if="volumeOpen" class="absolute bottom-[calc(50%+2.25rem)] w-40 no-drag" />

      <button
        type="button"
        :aria-label="t('player.volume')"
        :aria-expanded="volumeOpen"
        :class="[SIDE_BUTTON, 'no-drag', volumeOpen ? 'text-foreground' : 'text-muted-foreground hover:text-foreground']"
        @click="volumeOpen = !volumeOpen"
      >
        <VolumeIcon />
      </button>

      <TransportControls large class="no-drag" />

      <button
        type="button"
        :aria-label="t('menu.copyTrackLink')"
        :title="t('menu.copyTrackLink')"
        :class="[SIDE_BUTTON, 'no-drag text-muted-foreground hover:text-foreground']"
        @click="copyText(trackShareUrl(track), t('menu.trackLinkCopied'))"
      >
        <Share2 class="size-4" />
      </button>
    </div>

    <PlaybackProgress stacked class="no-drag" />
  </div>
</template>
