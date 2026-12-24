<script setup lang="ts">
import { Slider } from '~/components/ui/slider'

const playerStore = usePlayerStore()
const { t } = useI18n()

function onChange(values: number[] | undefined) {
  const next = values?.[0]
  if (next !== undefined) playerStore.setVolume(next)
}

function onCommit(values: number[] | undefined) {
  const next = values?.[0]
  if (next !== undefined) void playerStore.commitVolume(next)
}
</script>

<template>
  <Slider
    :model-value="[playerStore.state.volume]"
    :max="100"
    :step="1"
    :aria-label="t('player.volume')"
    class="cursor-pointer [&_[data-slot=slider-track]]:h-1 [&_[data-slot=slider-thumb]]:size-3 [&_[data-slot=slider-thumb]]:opacity-0 hover:[&_[data-slot=slider-thumb]]:opacity-100 focus-within:[&_[data-slot=slider-thumb]]:opacity-100 [&_[data-slot=slider-range]]:bg-foreground hover:[&_[data-slot=slider-range]]:bg-primary"
    @update:model-value="onChange"
    @value-commit="onCommit"
  />
</template>
