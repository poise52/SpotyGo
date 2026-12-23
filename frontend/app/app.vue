<script setup lang="ts">
import '@wailsio/runtime'
import 'vue-sonner/style.css'
import { toast } from 'vue-sonner'
import * as AuthService from '~/bindings/spotygo/internal/service/authservice'
import * as PlayerService from '~/bindings/spotygo/internal/service/playerservice'
import type { AppError, AuthStatus, DeviceAuthInfo, PlayerState } from '~/bindings/spotygo/internal/domain/models'

const auth = ref<AuthStatus | null>(null)
const authCode = ref<DeviceAuthInfo | null>(null)
const player = ref<PlayerState | null>(null)
const trackUri = ref('spotify:track:4cOdK2wGLETKBW3PvgPWqT')

useWailsEvent<AuthStatus>('auth:changed', (status) => {
  auth.value = status
  if (status.authenticated) {
    toast.success(`Вход выполнен: ${status.username}`)
  }
})

useWailsEvent<DeviceAuthInfo | null>('auth:code', (info) => {
  authCode.value = info
  if (info?.url) {
    AuthService.OpenExternalURL(info.url)
  }
})

useWailsEvent<PlayerState>('player:state', (state) => {
  player.value = state
})

useWailsEvent<AppError>('app:error', (err) => {
  toast.error(err.message || 'Ошибка Spotify')
})

onMounted(async () => {
  auth.value = await AuthService.GetStatus()
  player.value = await PlayerService.GetState()
})

async function loginDeviceAuth() {
  try {
    await AuthService.StartDeviceAuth()
  } catch (err) {
    toast.error(String(err))
  }
}

async function loginZeroconf() {
  try {
    await AuthService.StartZeroconf()
    toast.info('Zeroconf запущен — выбери «SpotyGo» в Spotify Connect')
  } catch (err) {
    toast.error(String(err))
  }
}

async function playTestTrack() {
  try {
    await PlayerService.Play(trackUri.value, '')
  } catch (err) {
    toast.error(String(err))
  }
}
</script>

<template>
  <div class="min-h-screen bg-background text-foreground flex flex-col">
    <header
      class="h-[38px] w-full shrink-0 border-b border-border/50 flex items-center justify-center text-xs text-muted-foreground select-none"
      style="--wails-draggable: drag"
    >
      SpotyGo — Step 3 Audio Test
    </header>

    <main class="flex-1 max-w-xl w-full mx-auto flex flex-col justify-center gap-6 p-6">
      <section class="rounded-xl border border-border bg-card p-5 space-y-3">
        <div class="flex items-center justify-between">
          <h2 class="text-sm font-medium">Spotify Session</h2>
          <span class="text-xs text-muted-foreground">
            {{ auth?.authenticated ? `Подключен: ${auth.username}` : 'Не авторизован' }}
          </span>
        </div>

        <div v-if="!auth?.authenticated" class="flex flex-wrap gap-2">
          <Button @click="loginDeviceAuth">Войти через браузер (Spotify)</Button>
          <Button variant="secondary" @click="loginZeroconf">Spotify Connect (Zeroconf)</Button>
        </div>

        <div v-else class="flex gap-2">
          <Button variant="outline" size="sm" @click="AuthService.Logout()">Выйти</Button>
        </div>

        <div v-if="authCode" class="rounded-lg bg-muted p-3 text-xs space-y-2">
          <p>Код подтверждения: <strong class="font-mono text-sm">{{ authCode.code }}</strong></p>
          <Button size="sm" variant="secondary" @click="AuthService.OpenExternalURL(authCode.url)">
            Открыть страницу входа Spotify
          </Button>
        </div>
      </section>

      <section v-if="auth?.authenticated" class="rounded-xl border border-border bg-card p-5 space-y-4">
        <div class="flex items-center gap-4">
          <img
            v-if="player?.track?.album?.imageUrl"
            :src="player.track.album.imageUrl"
            alt="cover"
            class="size-16 rounded-lg object-cover border border-border"
          >
          <div class="min-w-0">
            <p class="font-medium truncate">{{ player?.track?.name || 'Ничего не играет' }}</p>
            <p class="text-xs text-muted-foreground truncate">
              {{ player?.track?.artists?.map(a => a.name).join(', ') || 'Выбери трек или нажми Play' }}
            </p>
            <p class="text-xs text-muted-foreground mt-1">
              Статус: {{ player?.status }} · Громкость: {{ player?.volume }}%
            </p>
          </div>
        </div>

        <div class="flex gap-2">
          <input
            v-model="trackUri"
            class="flex-1 rounded-md border border-border bg-background px-3 py-1.5 text-xs font-mono"
            placeholder="spotify:track:..."
          >
          <Button size="sm" @click="playTestTrack">Play URI</Button>
        </div>

        <div class="flex gap-2">
          <Button variant="secondary" size="sm" @click="PlayerService.Prev()">Prev</Button>
          <Button size="sm" @click="PlayerService.TogglePlay()">
            {{ player?.status === 'playing' ? 'Pause' : 'Play' }}
          </Button>
          <Button variant="secondary" size="sm" @click="PlayerService.Next()">Next</Button>
        </div>
      </section>
    </main>

    <Toaster position="bottom-right" />
  </div>
</template>
