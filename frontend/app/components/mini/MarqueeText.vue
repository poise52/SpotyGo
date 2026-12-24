<script setup lang="ts">
import { useElementSize, usePreferredReducedMotion } from '@vueuse/core'

const GAP_PX = 40
const SPEED_PX_PER_SECOND = 32
const HOLD_MS = 4000

defineProps<{ text: string }>()

const viewport = useTemplateRef('viewport')
const strip = useTemplateRef('strip')
const label = useTemplateRef('label')
const { width: viewportWidth } = useElementSize(viewport)
const { width: labelWidth } = useElementSize(label)
const reducedMotion = usePreferredReducedMotion()

const scrolls = computed(
  () => reducedMotion.value !== 'reduce' && viewportWidth.value > 0 && labelWidth.value > viewportWidth.value,
)

watch(
  [scrolls, labelWidth],
  (_state, _previous, onCleanup) => {
    if (!scrolls.value || !strip.value) return
    const distance = labelWidth.value + GAP_PX
    const duration = HOLD_MS + (distance / SPEED_PX_PER_SECOND) * 1000
    const animation = strip.value.animate(
      [
        { transform: 'translateX(0)' },
        { transform: 'translateX(0)', offset: HOLD_MS / duration },
        { transform: `translateX(-${distance}px)` },
      ],
      { duration, iterations: Number.POSITIVE_INFINITY },
    )
    onCleanup(() => animation.cancel())
  },
  { flush: 'post' },
)
</script>

<template>
  <div ref="viewport" class="overflow-hidden whitespace-nowrap">
    <div ref="strip" class="flex w-max" :style="{ gap: `${GAP_PX}px` }">
      <span ref="label">{{ text }}</span>
      <span v-if="scrolls" aria-hidden="true">{{ text }}</span>
    </div>
  </div>
</template>
