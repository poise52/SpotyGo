<script setup lang="ts">
defineProps<{ label: string; active: boolean; disabled?: boolean }>()
</script>

<template>
  <button
    type="button"
    :aria-label="label"
    :title="label"
    :aria-pressed="active"
    :disabled="disabled"
    :class="[
      'relative size-8 rounded-full flex items-center justify-center transition-colors cursor-pointer shrink-0 disabled:opacity-35 disabled:pointer-events-none',
      active ? 'text-primary' : 'text-muted-foreground hover:text-foreground',
    ]"
  >
    <slot />
    <span v-if="active" class="absolute bottom-0.5 size-1 rounded-full bg-primary" />
  </button>
</template>
