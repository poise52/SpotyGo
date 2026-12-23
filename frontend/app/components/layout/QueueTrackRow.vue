<script setup lang="ts">
import { Music2, X } from '@lucide/vue'
import TrackContextMenu from '~/components/tracks/TrackContextMenu.vue'
import type { Track } from '~/bindings/spotygo/internal/domain/models'
import { formatArtists, formatDuration } from '~/utils/format'

defineProps<{ track: Track }>()

const emit = defineEmits<{
  play: [track: Track]
  remove: [track: Track]
}>()

const { t } = useI18n()
</script>

<template>
  <TrackContextMenu :track="track">
    <div class="flex items-center gap-1 pr-1 rounded-md hover:bg-accent/70 transition-colors group">
      <button
        type="button"
        class="min-w-0 flex-1 flex items-center gap-2.5 p-2 text-left cursor-pointer"
        @click="emit('play', track)"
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
            {{ track.name || t('common.track') }}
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

      <button
        v-if="track.queueId"
        type="button"
        :aria-label="t('queue.remove')"
        class="size-6 rounded flex items-center justify-center text-muted-foreground opacity-0 group-hover:opacity-100 focus-visible:opacity-100 hover:text-foreground transition-opacity shrink-0 cursor-pointer"
        @click="emit('remove', track)"
      >
        <X class="size-3.5" />
      </button>
    </div>
  </TrackContextMenu>
</template>
