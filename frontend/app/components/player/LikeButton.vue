<script setup lang="ts">
import { Heart } from '@lucide/vue'

const props = defineProps<{ uri: string }>()

const libraryStore = useLibraryStore()
const { t } = useI18n()

const liked = computed(() => Boolean(libraryStore.likedMap[props.uri]))
</script>

<template>
  <button
    type="button"
    :aria-label="liked ? t('tracklist.unlike') : t('tracklist.like')"
    :class="[
      'size-8 rounded-full flex items-center justify-center transition-colors cursor-pointer shrink-0',
      liked ? 'text-primary' : 'text-muted-foreground hover:text-foreground',
    ]"
    @click="libraryStore.toggleLike(uri)"
  >
    <Heart :class="['size-4', liked ? 'fill-current' : '']" />
  </button>
</template>
