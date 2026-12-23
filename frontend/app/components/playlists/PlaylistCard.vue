<script setup lang="ts">
import { Music2, Play } from '@lucide/vue'
import type { Playlist } from '~/bindings/spotygo/internal/domain/models'

const props = defineProps<{
  playlist: Playlist
}>()

const libraryStore = useLibraryStore()
const playerStore = usePlayerStore()
const { t, formatTrackCount } = useI18n()

const subtitle = computed(() =>
  props.playlist.trackCount > 0 ? formatTrackCount(props.playlist.trackCount) : (props.playlist.owner ?? ''),
)
</script>

<template>
  <div
    role="button"
    tabindex="0"
    class="group rounded-lg bg-secondary/45 hover:bg-secondary p-3 flex flex-col gap-3 transition-colors cursor-pointer"
    @click="libraryStore.openPlaylist(playlist)"
    @keydown.enter.prevent="libraryStore.openPlaylist(playlist)"
  >
    <div class="relative aspect-square w-full rounded-md overflow-hidden bg-accent">
      <img
        v-if="playlist.imageUrl"
        :src="playlist.imageUrl"
        :alt="playlist.name"
        class="size-full object-cover"
        loading="lazy"
        decoding="async"
      >
      <div v-else class="size-full flex items-center justify-center text-muted-foreground">
        <Music2 class="size-9" />
      </div>

      <button
        type="button"
        :aria-label="t('common.playPlaylist')"
        class="size-10 rounded-full bg-primary text-primary-foreground flex items-center justify-center absolute right-2 bottom-2 opacity-0 translate-y-1.5 group-hover:opacity-100 group-hover:translate-y-0 focus-visible:opacity-100 focus-visible:translate-y-0 hover:scale-[1.05] active:scale-95 transition-[opacity,transform] duration-150 cursor-pointer"
        @click.stop="playerStore.playContext(playlist.uri)"
      >
        <Play class="size-4 fill-current ml-0.5" />
      </button>
    </div>

    <div class="min-w-0">
      <p class="text-sm font-medium text-foreground truncate">
        {{ playlist.name }}
      </p>
      <p class="text-xs text-muted-foreground truncate tabular-nums mt-0.5">
        {{ subtitle }}
      </p>
    </div>
  </div>
</template>
