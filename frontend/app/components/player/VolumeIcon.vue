<script setup lang="ts">
import { Volume1, Volume2, VolumeX } from '@lucide/vue'

const playerStore = usePlayerStore()
</script>

<template>
  <VolumeX v-if="playerStore.state.volume === 0" class="size-4" />
  <Volume1 v-else-if="playerStore.state.volume < 50" class="size-4" />
  <Volume2 v-else class="size-4" />
</template>
