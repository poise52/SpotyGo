<script setup lang="ts">
import '@wailsio/runtime'
import 'vue-sonner/style.css'
import { toast } from 'vue-sonner'
import { useLikeLookup } from '~/composables/library/useLikeLookup'
import type { AuthStatus, PlayerState } from '~/bindings/spotygo/internal/domain/models'
import type { AppErrorPayload } from '~/types/events'

const isMini = new URLSearchParams(window.location.search).get('window') === 'mini'
const AppWindow = isMini
  ? defineAsyncComponent(() => import('~/components/mini/MiniPlayer.vue'))
  : defineAsyncComponent(() => import('~/components/layout/MainWindow.vue'))

const authStore = useAuthStore()
const playerStore = usePlayerStore()
const { locale, t } = useI18n()

watch(
  locale,
  (next) => {
    document.documentElement.lang = next
  },
  { immediate: true },
)

useLikeLookup(() => (authStore.isAuthenticated ? [playerStore.currentTrack?.uri, playerStore.nextTrack?.uri] : []))

useWailsEvent<AuthStatus>('auth:changed', (status) => {
  authStore.setStatus(status)
})

useWailsEvent<PlayerState>('player:state', (state) => {
  playerStore.applyState(state)
})

useWailsEvent<AppErrorPayload>('app:error', (err) => {
  toast.error(err?.message || t('common.errorSpotify'))
})

onMounted(() => Promise.all([authStore.init(), playerStore.init()]))
</script>

<template>
  <AppWindow />
</template>
