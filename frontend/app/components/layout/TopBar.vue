<script setup lang="ts">
import { ChevronLeft, ChevronRight, Home, LogOut, Search, Settings } from '@lucide/vue'

const emit = defineEmits<{
  openSearch: []
  openSettings: []
}>()

const authStore = useAuthStore()
const libraryStore = useLibraryStore()

const userLabel = computed(() => authStore.displayName)
const userInitial = computed(() => userLabel.value.slice(0, 1).toUpperCase())
const searchPillText = computed(() => {
  if (libraryStore.activeView === 'search' && libraryStore.searchQuery) {
    return libraryStore.searchQuery
  }
  return 'Что хочешь включить?'
})
</script>

<template>
  <header
    class="h-12 shrink-0 flex items-center justify-between gap-3 px-3 pl-[88px] select-none"
    style="--wails-draggable: drag"
  >
    <div
      class="flex items-center gap-1.5 shrink-0"
      style="--wails-draggable: no-drag"
    >
      <button
        type="button"
        aria-label="Назад"
        :disabled="!libraryStore.canGoBack"
        class="size-8 rounded-full bg-card hover:bg-secondary flex items-center justify-center text-foreground transition-colors disabled:opacity-35 disabled:pointer-events-none cursor-pointer"
        @click="libraryStore.goBack()"
      >
        <ChevronLeft class="size-4" />
      </button>

      <button
        type="button"
        aria-label="Вперёд"
        :disabled="!libraryStore.canGoForward"
        class="size-8 rounded-full bg-card hover:bg-secondary flex items-center justify-center text-foreground transition-colors disabled:opacity-35 disabled:pointer-events-none cursor-pointer"
        @click="libraryStore.goForward()"
      >
        <ChevronRight class="size-4" />
      </button>

      <button
        type="button"
        aria-label="Любимые треки"
        :class="[
          'size-8 rounded-full flex items-center justify-center transition-colors cursor-pointer ml-1',
          libraryStore.activeView === 'liked'
            ? 'bg-secondary text-foreground'
            : 'bg-card text-muted-foreground hover:text-foreground hover:bg-secondary',
        ]"
        @click="libraryStore.openLiked()"
      >
        <Home class="size-4" />
      </button>
    </div>

    <button
      type="button"
      style="--wails-draggable: no-drag"
      aria-label="Открыть поиск"
      class="w-[360px] max-w-[44vw] h-9 rounded-full bg-card hover:bg-secondary border border-border/80 px-3.5 flex items-center justify-between gap-2 text-sm text-muted-foreground hover:text-foreground transition-colors cursor-pointer"
      @click="emit('openSearch')"
    >
      <span class="flex items-center gap-2 min-w-0">
        <Search class="size-4 shrink-0" />
        <span :class="['truncate', libraryStore.activeView === 'search' && libraryStore.searchQuery ? 'text-foreground' : '']">
          {{ searchPillText }}
        </span>
      </span>
      <kbd class="rounded bg-secondary px-1.5 py-0.5 text-[11px] font-medium text-muted-foreground shrink-0">
        ⌘K
      </kbd>
    </button>

    <div
      class="flex items-center gap-1.5 min-w-0 shrink-0"
      style="--wails-draggable: no-drag"
    >
      <div class="h-8 rounded-full bg-card border border-border/80 pl-1 pr-3 flex items-center gap-2 max-w-[144px]">
        <span class="size-6 rounded-full bg-secondary text-foreground text-xs font-semibold flex items-center justify-center shrink-0">
          {{ userInitial }}
        </span>
        <span class="text-xs font-medium text-foreground truncate">
          {{ userLabel }}
        </span>
      </div>

      <button
        type="button"
        aria-label="Настройки"
        class="size-8 rounded-full flex items-center justify-center text-muted-foreground hover:text-foreground hover:bg-card transition-colors cursor-pointer shrink-0"
        @click="emit('openSettings')"
      >
        <Settings class="size-4" />
      </button>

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
