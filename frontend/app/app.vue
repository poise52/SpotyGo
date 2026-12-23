<script setup lang="ts">
import '@wailsio/runtime'
import 'vue-sonner/style.css'
import { toast } from 'vue-sonner'
import AuthScreen from '~/components/auth/AuthScreen.vue'
import AppSidebar from '~/components/layout/AppSidebar.vue'
import PlayerBar from '~/components/layout/PlayerBar.vue'
import TopBar from '~/components/layout/TopBar.vue'
import SearchCommand from '~/components/search/SearchCommand.vue'
import TrackList from '~/components/tracks/TrackList.vue'
import type { AuthStatus, PlayerState } from '~/bindings/spotygo/internal/domain/models'
import type { AppErrorPayload, DeviceAuthInfo } from '~/types/events'

const authStore = useAuthStore()
const playerStore = usePlayerStore()
const libraryStore = useLibraryStore()

const searchOpen = ref(false)

useWailsEvent<AuthStatus>('auth:changed', (status) => {
  authStore.setStatus(status)
})

useWailsEvent<DeviceAuthInfo | null>('auth:code', (info) => {
  authStore.setAuthCode(info)
})

useWailsEvent<PlayerState>('player:state', (state) => {
  playerStore.applyState(state)
})

useWailsEvent<AppErrorPayload>('app:error', (err) => {
  toast.error(err?.message || 'Ошибка Spotify')
})

watch(
  () => authStore.isAuthenticated,
  async (authenticated) => {
    if (authenticated) {
      await Promise.all([
        libraryStore.loadPlaylists(),
        libraryStore.openLiked(),
        playerStore.init(),
      ])
    } else {
      libraryStore.reset()
    }
  },
)

function handleKeydown(event: KeyboardEvent) {
  if ((event.metaKey || event.ctrlKey) && event.key.toLowerCase() === 'k') {
    event.preventDefault()
    if (authStore.isAuthenticated) {
      searchOpen.value = !searchOpen.value
    }
    return
  }

  if (event.code !== 'Space' || !authStore.isAuthenticated || searchOpen.value) {
    return
  }

  const active = document.activeElement as HTMLElement | null
  const tag = active?.tagName
  if (tag === 'INPUT' || tag === 'TEXTAREA' || active?.isContentEditable) {
    return
  }

  event.preventDefault()
  playerStore.togglePlay()
}

onMounted(async () => {
  window.addEventListener('keydown', handleKeydown)
  await Promise.all([authStore.init(), playerStore.init()])
})

onUnmounted(() => {
  window.removeEventListener('keydown', handleKeydown)
})
</script>

<template>
  <div class="h-screen w-screen overflow-hidden bg-background text-foreground">
    <AuthScreen v-if="!authStore.isAuthenticated" />

    <div v-else class="h-screen w-screen bg-background text-foreground flex flex-col overflow-hidden">
      <TopBar @open-search="searchOpen = true" />

      <div class="flex-1 min-h-0 flex gap-2 px-2">
        <AppSidebar />
        <TrackList />
      </div>

      <PlayerBar />
      <SearchCommand v-model:open="searchOpen" />
    </div>

    <Toaster position="bottom-right" theme="dark" />
  </div>
</template>
