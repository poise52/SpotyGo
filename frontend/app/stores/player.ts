import { defineStore } from 'pinia'
import { toast } from 'vue-sonner'
import * as PlayerService from '~/bindings/spotygo/internal/service/playerservice'
import {
  type ConnectDevice,
  PlaybackStatus,
  PlayerState,
  RepeatMode,
  type Track,
} from '~/bindings/spotygo/internal/domain/models'

export const usePlayerStore = defineStore('player', () => {
  const state = ref<PlayerState>(
    new PlayerState({
      status: PlaybackStatus.StatusStopped,
      volume: 50,
      repeat: RepeatMode.RepeatOff,
      deviceName: 'SpotyGo',
      isJam: false,
      queue: [],
    }),
  )
  const lastNonZeroVolume = ref(50)
  const queueOpen = ref(false)
  const devices = ref<ConnectDevice[]>([])
  const loadingDevices = ref(false)

  const isPlaying = computed(() => state.value.status === PlaybackStatus.StatusPlaying)
  const isLoading = computed(() => state.value.status === PlaybackStatus.StatusLoading)
  const currentTrack = computed(() => state.value.track ?? null)
  const queue = computed<Track[]>(() => state.value.queue ?? [])
  const isJam = computed(() => Boolean(state.value.isJam))

  function toggleQueue() {
    queueOpen.value = !queueOpen.value
  }

  async function init() {
    try {
      state.value = await PlayerService.GetState()
      if (state.value.volume > 0) {
        lastNonZeroVolume.value = state.value.volume
      }
    } catch (err) {
      toast.error(`Не удалось получить состояние плеера: ${String(err)}`)
    }
  }

  function applyState(next: PlayerState) {
    state.value = next
    if (next.volume > 0) {
      lastNonZeroVolume.value = next.volume
    }
  }

  function isCurrentTrack(uri: string): boolean {
    return Boolean(uri && state.value.track?.uri === uri)
  }

  async function loadDevices() {
    loadingDevices.value = true
    try {
      devices.value = await PlayerService.GetConnectDevices()
    } catch (err) {
      toast.error(`Не удалось загрузить устройства: ${String(err)}`)
    } finally {
      loadingDevices.value = false
    }
  }

  async function transferDevice(deviceId: string) {
    if (!deviceId) return
    try {
      await PlayerService.TransferPlayback(deviceId)
      toast.success('Воспроизведение переключено')
      await loadDevices()
    } catch (err) {
      toast.error(`Не удалось переключить устройство: ${String(err)}`)
    }
  }

  async function play(uri: string, contextUri = '') {
    try {
      await PlayerService.Play(uri, contextUri)
    } catch (err) {
      toast.error(`Не удалось запустить трек: ${String(err)}`)
    }
  }

  async function togglePlay() {
    try {
      await PlayerService.TogglePlay()
    } catch (err) {
      toast.error(String(err))
    }
  }

  async function next() {
    try {
      await PlayerService.Next()
    } catch (err) {
      toast.error(String(err))
    }
  }

  async function prev() {
    try {
      await PlayerService.Prev()
    } catch (err) {
      toast.error(String(err))
    }
  }

  async function seek(positionMs: number) {
    try {
      await PlayerService.Seek(positionMs)
    } catch (err) {
      toast.error(String(err))
    }
  }

  async function setVolume(volume: number) {
    const clamped = Math.max(0, Math.min(100, Math.round(volume)))
    state.value.volume = clamped
    if (clamped > 0) {
      lastNonZeroVolume.value = clamped
    }
    try {
      await PlayerService.SetVolume(clamped)
    } catch (err) {
      toast.error(String(err))
    }
  }

  async function toggleMute() {
    if (state.value.volume > 0) {
      await setVolume(0)
    } else {
      await setVolume(lastNonZeroVolume.value || 50)
    }
  }

  async function toggleShuffle() {
    const nextVal = !state.value.shuffle
    try {
      await PlayerService.SetShuffle(nextVal)
    } catch (err) {
      toast.error(String(err))
    }
  }

  async function cycleRepeat() {
    const order = [RepeatMode.RepeatOff, RepeatMode.RepeatContext, RepeatMode.RepeatTrack]
    const idx = order.indexOf(state.value.repeat)
    const nextMode = order[(idx + 1) % order.length] ?? RepeatMode.RepeatOff
    try {
      await PlayerService.SetRepeat(nextMode)
    } catch (err) {
      toast.error(String(err))
    }
  }

  async function addToQueue(trackUri: string) {
    try {
      await PlayerService.AddToQueue(trackUri)
      toast.success('Трек добавлен в очередь')
    } catch (err) {
      toast.error(`Не удалось добавить в очередь: ${String(err)}`)
    }
  }

  return {
    state,
    isPlaying,
    isLoading,
    currentTrack,
    queue,
    isJam,
    queueOpen,
    devices,
    loadingDevices,
    toggleQueue,
    init,
    applyState,
    isCurrentTrack,
    loadDevices,
    transferDevice,
    play,
    togglePlay,
    next,
    prev,
    seek,
    setVolume,
    toggleMute,
    toggleShuffle,
    cycleRepeat,
    addToQueue,
  }
})
