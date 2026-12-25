<script setup lang="ts">
import RollingTime from '~/components/player/RollingTime.vue'
import { Slider } from '~/components/ui/slider'
import { formatDuration } from '~/utils/format'

defineProps<{ stacked?: boolean }>()

const playerStore = usePlayerStore()
const { displayMs, onDragStart, onDrag, onDragEnd, onCommit } = usePlayerProgress()

const maxMs = computed(() => Math.max(playerStore.state.durationMs, 1))
const fillOffset = computed(() => Math.min(displayMs.value / maxMs.value, 1) * 100 - 100)
</script>

<template>
  <div :class="['w-full flex items-center text-[11px] text-muted-foreground', stacked ? 'flex-wrap justify-between gap-y-1.5' : 'gap-2.5']">
    <span :class="['w-9 flex', stacked ? '' : 'justify-end']">
      <RollingTime :ms="displayMs" />
    </span>

    <div :class="['group relative flex items-center', stacked ? 'order-last basis-full' : 'flex-1']">
      <Slider
        :model-value="[displayMs]"
        :max="maxMs"
        :step="1000"
        :disabled="!playerStore.currentTrack"
        class="cursor-pointer [&_[data-slot=slider-track]]:h-1 [&_[data-slot=slider-range]]:hidden [&_[data-slot=slider-thumb]]:z-10 [&_[data-slot=slider-thumb]]:size-3 [&_[data-slot=slider-thumb]]:will-change-transform [&_[data-slot=slider-thumb]]:opacity-0 group-hover:[&_[data-slot=slider-thumb]]:opacity-100 group-focus-within:[&_[data-slot=slider-thumb]]:opacity-100"
        @pointerdown.capture="onDragStart"
        @pointerup="onDragEnd"
        @pointercancel="onDragEnd"
        @update:model-value="onDrag"
        @value-commit="onCommit"
      />
      <div class="pointer-events-none absolute inset-x-0 h-1 rounded-full overflow-hidden">
        <div
          class="size-full bg-foreground group-hover:bg-primary will-change-transform"
          :style="{ transform: `translateX(${fillOffset}%)` }"
        />
      </div>
    </div>

    <span :class="['w-9 tabular-nums', stacked ? 'text-right' : '']">
      {{ formatDuration(playerStore.state.durationMs) }}
    </span>
  </div>
</template>
