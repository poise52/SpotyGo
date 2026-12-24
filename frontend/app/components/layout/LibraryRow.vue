<script setup lang="ts">
import { thumbnailUrl } from '~/utils/cover'

defineProps<{
  title: string
  subtitle: string
  imageUrl?: string
  round?: boolean
  active?: boolean
  collapsed?: boolean
}>()
</script>

<template>
  <button
    type="button"
    :title="collapsed ? title : undefined"
    :aria-label="collapsed ? title : undefined"
    :aria-current="active ? 'page' : undefined"
    :class="[
      'defer-row w-full flex items-center rounded-md text-left text-foreground transition-colors cursor-pointer',
      collapsed ? 'justify-center p-1.5' : 'gap-3 p-2',
      active ? 'bg-accent' : 'hover:bg-accent/60',
    ]"
  >
    <img
      v-if="imageUrl"
      :src="thumbnailUrl(imageUrl)"
      :alt="collapsed ? '' : title"
      :class="['size-11 object-cover shrink-0 bg-secondary', round ? 'rounded-full' : 'rounded']"
      loading="lazy"
      decoding="async"
    >
    <slot v-else>
      <span
        :class="[
          'size-11 bg-secondary text-muted-foreground flex items-center justify-center shrink-0',
          round ? 'rounded-full' : 'rounded',
        ]"
      >
        <slot name="icon" />
      </span>
    </slot>

    <span v-if="!collapsed" class="min-w-0 flex-1">
      <span class="block text-sm font-medium truncate">{{ title }}</span>
      <span class="block text-xs text-muted-foreground truncate tabular-nums">{{ subtitle }}</span>
    </span>
  </button>
</template>
