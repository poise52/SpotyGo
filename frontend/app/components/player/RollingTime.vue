<script setup lang="ts">
import { formatDuration } from '~/utils/format'

const DIGITS = [...'0123456789']

const props = defineProps<{ ms: number }>()

const label = computed(() => formatDuration(props.ms))
const symbols = computed(() => [...label.value])
</script>

<template>
  <span role="timer" :aria-label="label" class="inline-flex h-4 overflow-hidden leading-4 tabular-nums">
    <template v-for="(symbol, index) in symbols" :key="index - symbols.length">
      <span v-if="symbol === ':'" aria-hidden="true">:</span>
      <span
        v-else
        aria-hidden="true"
        class="flex flex-col text-center will-change-transform"
        :style="{ transform: `translateY(-${symbol}rem)` }"
      >
        <span v-for="digit in DIGITS" :key="digit" class="h-4 shrink-0">{{ digit }}</span>
      </span>
    </template>
  </span>
</template>
