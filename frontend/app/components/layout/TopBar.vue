<script setup lang="ts">
import { LogOut, Search } from '@lucide/vue'

const emit = defineEmits<{
  openSearch: []
}>()

const authStore = useAuthStore()

const userLabel = computed(() => authStore.status.displayName || authStore.status.username || 'Spotify')
const userInitial = computed(() => userLabel.value.slice(0, 1).toUpperCase())
</script>

<template>
  <header
    class="h-12 shrink-0 flex items-center justify-between gap-3 px-3 pl-[80px] select-none"
    style="--wails-draggable: drag"
  >
    <div class="flex items-center min-w-[72px]">
      <span class="font-heading text-xs font-bold tracking-wide text-muted-foreground">
        SpotyGo
      </span>
    </div>

    <button
      type="button"
      style="--wails-draggable: no-drag"
      aria-label="Открыть поиск"
      class="w-[360px] max-w-[46vw] h-9 rounded-full bg-card hover:bg-secondary border border-border/80 px-3.5 flex items-center justify-between gap-2 text-sm text-muted-foreground hover:text-foreground transition-colors cursor-pointer"
      @click="emit('openSearch')"
    >
      <span class="flex items-center gap-2 min-w-0">
        <Search class="size-4 shrink-0" />
        <span class="truncate">Что хочешь включить?</span>
      </span>
      <kbd class="rounded bg-secondary px-1.5 py-0.5 text-[11px] font-medium text-muted-foreground shrink-0">
        ⌘K
      </kbd>
    </button>

    <div
      class="flex items-center gap-1.5 min-w-0"
      style="--wails-draggable: no-drag"
    >
      <div class="h-8 rounded-full bg-card border border-border/80 pl-1 pr-3 flex items-center gap-2 max-w-[160px]">
        <span class="size-6 rounded-full bg-secondary text-foreground text-xs font-semibold flex items-center justify-center shrink-0">
          {{ userInitial }}
        </span>
        <span class="text-xs font-medium text-foreground truncate">
          {{ userLabel }}
        </span>
      </div>

      <button
        type="button"
        aria-label="Выйти из аккаунта"
        class="size-8 rounded-full flex items-center justify-center text-muted-foreground hover:text-foreground hover:bg-card transition-colors cursor-pointer shrink-0"
        @click="authStore.logout()"
      >
        <LogOut class="size-4" />
      </button>
    </div>
  </header>
</template>
