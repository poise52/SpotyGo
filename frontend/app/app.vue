<script setup lang="ts">
import '@wailsio/runtime'
import 'vue-sonner/style.css'
import { toast } from 'vue-sonner'
import AuthScreen from '~/components/auth/AuthScreen.vue'
import HomeView from '~/components/home/HomeView.vue'
import AppSidebar from '~/components/layout/AppSidebar.vue'
import NowPlayingPanel from '~/components/layout/NowPlayingPanel.vue'
import PlayerBar from '~/components/layout/PlayerBar.vue'
import QueuePanel from '~/components/layout/QueuePanel.vue'
import TopBar from '~/components/layout/TopBar.vue'
import SearchCommand from '~/components/search/SearchCommand.vue'
import SearchView from '~/components/search/SearchView.vue'
import SettingsDialog from '~/components/settings/SettingsDialog.vue'
import TrackContextMenu from '~/components/tracks/TrackContextMenu.vue'
import TrackList from '~/components/tracks/TrackList.vue'
import type { AuthStatus, PlayerState } from '~/bindings/spotygo/internal/domain/models'
import type { AppErrorPayload } from '~/types/events'

const TOAST_OFFSET = { bottom: '100px', right: '16px' }

const authStore = useAuthStore()
const playerStore = usePlayerStore()
const libraryStore = useLibraryStore()
const settingsStore = useSettingsStore()
const { locale, t } = useI18n()

const searchOpen = ref(false)
const settingsOpen = ref(false)

watch(
  locale,
  (next) => {
    if (typeof document !== 'undefined') {
      document.documentElement.lang = next
    }
  },
  { immediate: true },
)

useWailsEvent<AuthStatus>('auth:changed', (status) => {
  authStore.setStatus(status)
})

useWailsEvent<PlayerState>('player:state', (state) => {
  playerStore.applyState(state)
})

useWailsEvent<AppErrorPayload>('app:error', (err) => {
  toast.error(err?.message || t('common.errorSpotify'))
})

watch(
  () => authStore.isAuthenticated,
  async (authenticated) => {
    if (authenticated) {
      libraryStore.openHome(libraryStore.history.length === 0)
      await Promise.all([
        libraryStore.loadLibrary(),
        libraryStore.loadFeatured(),
        playerStore.loadRecentlyPlayed(),
        playerStore.init(),
        settingsStore.load(),
      ])
    } else {
      libraryStore.reset()
    }
  },
)

const playerTrackUris = computed(() =>
  [playerStore.currentTrack, ...playerStore.recentlyPlayed, ...playerStore.upcoming]
    .flatMap((track) => track?.uri ?? [])
    .join(' '),
)

watch(
  [playerTrackUris, () => authStore.isAuthenticated],
  ([uris, authenticated]) => {
    if (uris && authenticated) void libraryStore.checkUnknownLikes(uris.split(' '))
  },
  { immediate: true },
)

function handleKeydown(event: KeyboardEvent) {
  if ((event.metaKey || event.ctrlKey) && event.key.toLowerCase() === 'k') {
    event.preventDefault()
    if (authStore.isAuthenticated && !settingsOpen.value) {
      searchOpen.value = !searchOpen.value
    }
    return
  }

  if (event.code !== 'Space' || !authStore.isAuthenticated || searchOpen.value || settingsOpen.value) {
    return
  }

  const active = document.activeElement as HTMLElement | null
  const tag = active?.tagName
  if (tag === 'INPUT' || tag === 'TEXTAREA' || tag === 'SELECT' || active?.isContentEditable) {
    return
  }

  event.preventDefault()
  playerStore.togglePlay()
}

onMounted(async () => {
  window.addEventListener('keydown', handleKeydown)
  await Promise.all([authStore.init(), playerStore.init(), settingsStore.load()])
})

onUnmounted(() => {
  window.removeEventListener('keydown', handleKeydown)
})
</script>

<template>
  <div class="h-screen w-screen overflow-hidden bg-background text-foreground">
    <AuthScreen v-if="!authStore.isAuthenticated" />

    <TrackContextMenu v-else>
      <div class="h-screen w-screen bg-background text-foreground flex flex-col overflow-hidden">
        <TopBar
          @open-search="searchOpen = true"
          @open-settings="settingsOpen = true"
        />

        <div class="flex-1 min-h-0 flex gap-2 px-2">
          <AppSidebar />
          <HomeView v-if="libraryStore.activeView === 'home'" />
          <SearchView v-else-if="libraryStore.activeView === 'search'" />
          <TrackList v-else />
          <NowPlayingPanel v-if="playerStore.nowPlayingOpen" />
          <QueuePanel v-else-if="playerStore.queueOpen" />
        </div>

        <PlayerBar />
        <SearchCommand v-model:open="searchOpen" />
        <SettingsDialog v-model:open="settingsOpen" />
      </div>
    </TrackContextMenu>

    <Toaster position="bottom-right" theme="dark" :offset="TOAST_OFFSET" :mobile-offset="TOAST_OFFSET" />
  </div>
</template>
