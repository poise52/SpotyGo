<script setup lang="ts">
import { AlertTriangle } from '@lucide/vue'

const soloist = useSoloistStatus()
</script>

<template>
  <div
    v-if="soloist.tone === 'warn'"
    role="status"
    class="mx-2 mb-2 flex shrink-0 items-start gap-3 rounded-lg bg-amber-500/10 px-4 py-2.5"
  >
    <AlertTriangle class="mt-0.5 size-4 shrink-0 text-amber-300" />
    <p class="min-w-0 text-xs text-foreground">
      <span class="font-semibold">{{ soloist.label }}.</span>
      {{ soloist.hint }}
    </p>
  </div>
</template>
