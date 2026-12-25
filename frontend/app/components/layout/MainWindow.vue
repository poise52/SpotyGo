<script setup lang="ts">
import AuthScreen from '~/components/auth/AuthScreen.vue'
import BrowseView from '~/components/browse/BrowseView.vue'
import HomeView from '~/components/home/HomeView.vue'
import AppSidebar from '~/components/layout/AppSidebar.vue'
import NowPlayingPanel from '~/components/layout/NowPlayingPanel.vue'
import PlayerBar from '~/components/layout/PlayerBar.vue'
import QueuePanel from '~/components/layout/QueuePanel.vue'
import TopBar from '~/components/layout/TopBar.vue'
import SoloistNotice from '~/components/layout/SoloistNotice.vue'
import SearchCommand from '~/components/search/SearchCommand.vue'
import SearchView from '~/components/search/SearchView.vue'
import SettingsDialog from '~/components/settings/SettingsDialog.vue'
import TrackContextMenu from '~/components/tracks/TrackContextMenu.vue'
import TrackList from '~/components/tracks/TrackList.vue'
import { shortcutLetter } from '~/utils/events'

const TOAST_OFFSET = { bottom: '100px', right: '16px' }

const authStore = useAuthStore()
const playerStore = usePlayerStore()
const libraryStore = useLibraryStore()
const settingsStore = useSettingsStore()
const { restoreView } = useWindowSwitch()

useWailsEvent('soloist:changed', () => {
  void settingsStore.loadSoloist().catch(() => undefined)
})

const searchOpen = ref(false)
const settingsOpen = ref(false)

watch(
  () => authStore.isAuthenticated,
  async (authenticated) => {
    if (authenticated) {
      if (!(await restoreView())) libraryStore.openHome(libraryStore.history.length === 0)
      await Promise.all([
        libraryStore.loadLibrary(),
        libraryStore.loadFeatured(),
        playerStore.loadRecentlyPlayed(),
        playerStore.init(),
      ])
    } else {
      libraryStore.reset()
      playerStore.restoreRecentlyPlayed(null)
    }
  },
  { immediate: true },
)

function handleKeydown(event: KeyboardEvent) {
  if ((event.metaKey || event.ctrlKey) && shortcutLetter(event) === 'k') {
    event.preventDefault()
    if (!event.repeat && authStore.isAuthenticated && !settingsOpen.value) {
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
  if (!event.repeat) void playerStore.togglePlay()
}

onMounted(() => {
  window.addEventListener('keydown', handleKeydown)
  void settingsStore.load()
})

onUnmounted(() => {
  window.removeEventListener('keydown', handleKeydown)
})
</script>

<template>
  <div class="h-screen w-screen overflow-hidden bg-background text-foreground">
    <AuthScreen v-if="authStore.checked && !authStore.isAuthenticated" />

    <TrackContextMenu v-else-if="authStore.isAuthenticated">
      <div class="h-screen w-screen bg-background text-foreground flex flex-col overflow-hidden">
        <TopBar
          @open-search="searchOpen = true"
          @open-settings="settingsOpen = true"
        />

        <SoloistNotice />

        <div class="flex-1 min-h-0 flex gap-2 px-2">
          <AppSidebar />
          <HomeView v-if="libraryStore.activeView === 'home'" />
          <SearchView v-else-if="libraryStore.activeView === 'search'" />
          <BrowseView v-else-if="libraryStore.activeView === 'browse'" />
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
