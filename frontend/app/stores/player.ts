import { defineStore } from 'pinia'
import { toast } from 'vue-sonner'
import * as LibraryService from '~/bindings/spotygo/internal/service/libraryservice'
import * as PlayerService from '~/bindings/spotygo/internal/service/playerservice'
import {
  type ConnectDevice,
  type JamInfo,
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
      previous: [],
    }),
  )
  const lastNonZeroVolume = ref(50)
  const queueOpen = ref(false)
  const devices = ref<ConnectDevice[]>([])
  const loadingDevices = ref(false)

  const rawContextTracks = ref<Track[]>([])
  const loadedContextUri = ref('')
  const loadingContextQueue = ref(false)

  const jamInfo = ref<JamInfo | null>(null)
  const loadingJam = ref(false)

  let contextQueueSeq = 0
  let jamRequestSeq = 0

  const isPlaying = computed(() => state.value.status === PlaybackStatus.StatusPlaying)
  const isLoading = computed(() => state.value.status === PlaybackStatus.StatusLoading)
  const currentTrack = computed(() => state.value.track ?? null)
  const queue = computed<Track[]>(() => state.value.queue ?? [])
  const previousTracks = computed<Track[]>(() => state.value.previous ?? [])
  const isJam = computed(() => Boolean(state.value.isJam))

  const contextQueue = computed<Track[]>(() => {
    const items = rawContextTracks.value
    if (items.length === 0) return []
    const currentUri = state.value.track?.uri
    if (!currentUri) return items
    const idx = items.findIndex((t) => t.uri === currentUri)
    if (idx === -1) return items
    return items.slice(idx + 1)
  })

  const effectiveQueue = computed<Track[]>(() =>
    queue.value.length > 0 ? queue.value : contextQueue.value,
  )

  async function loadContextQueue(contextUri: string, force = false) {
    if (!contextUri) {
      contextQueueSeq += 1
      rawContextTracks.value = []
      loadedContextUri.value = ''
      loadingContextQueue.value = false
      return
    }
    if (!force && loadedContextUri.value === contextUri) return
    const seq = ++contextQueueSeq
    loadingContextQueue.value = true
    try {
      const page = await LibraryService.GetContextTracks(contextUri, 0, 50)
      if (seq !== contextQueueSeq) return
      rawContextTracks.value = page.items
      loadedContextUri.value = contextUri
    } catch {
      if (seq === contextQueueSeq) {
        rawContextTracks.value = []
      }
    } finally {
      if (seq === contextQueueSeq) {
        loadingContextQueue.value = false
      }
    }
  }

  async function loadJamInfo() {
    const seq = ++jamRequestSeq
    loadingJam.value = true
    try {
      const info = await PlayerService.GetJamInfo()
      if (seq !== jamRequestSeq) return
      jamInfo.value = info
    } catch {
      if (seq === jamRequestSeq) {
        jamInfo.value = null
      }
    } finally {
      if (seq === jamRequestSeq) {
        loadingJam.value = false
      }
    }
  }

  async function setJamControl(allow: boolean) {
    const prev = jamInfo.value
    if (prev) {
      jamInfo.value = { ...prev, allowControl: allow }
    }
    try {
      await PlayerService.SetJamControl(allow)
      toast.success(
        allow ? 'Участники могут переключать треки' : 'Разрешено только добавление в очередь',
      )
    } catch (err) {
      if (prev) jamInfo.value = prev
      toast.error(`Не удалось изменить права в джеме: ${String(err)}`)
    }
  }

  async function endOrLeaveJam() {
    const wasHost = Boolean(jamInfo.value?.isHost)
    try {
      await PlayerService.EndOrLeaveJam()
      jamRequestSeq += 1
      jamInfo.value = null
      toast.success(wasHost ? 'Джем завершён' : 'Вы вышли из джема')
    } catch (err) {
      toast.error(`Не удалось покинуть джем: ${String(err)}`)
    }
  }

  watch(
    [() => queue.value.length, () => state.value.contextUri ?? ''],
    ([queueLen, contextUri]) => {
      if (!contextUri) {
        if (loadedContextUri.value || rawContextTracks.value.length > 0) {
          void loadContextQueue('')
        }
        return
      }
      if (queueLen === 0 && loadedContextUri.value !== contextUri) {
        void loadContextQueue(contextUri)
      }
    },
  )

  watch(isJam, (active) => {
    if (active) {
      void loadJamInfo()
    } else {
      jamRequestSeq += 1
      jamInfo.value = null
    }
  })

  watch(queueOpen, (open) => {
    if (!open) return
    if (isJam.value) {
      void loadJamInfo()
    }
    const ctxUri = state.value.contextUri ?? ''
    if (queue.value.length === 0 && ctxUri && rawContextTracks.value.length === 0) {
      void loadContextQueue(ctxUri, true)
    }
  })

  function toggleQueue() {
    queueOpen.value = !queueOpen.value
  }

  async function init() {
    const wasJam = isJam.value
    const prevQueueLen = queue.value.length
    const prevContextUri = state.value.contextUri ?? ''
    try {
      state.value = await PlayerService.GetState()
      if (state.value.volume > 0) {
        lastNonZeroVolume.value = state.value.volume
      }
      if (isJam.value && wasJam && !jamInfo.value?.supported) {
        void loadJamInfo()
      }
      const nextContextUri = state.value.contextUri ?? ''
      if (
        queue.value.length === 0 &&
        nextContextUri &&
        rawContextTracks.value.length === 0 &&
        prevQueueLen === 0 &&
        prevContextUri === nextContextUri
      ) {
        void loadContextQueue(nextContextUri, true)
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
    previousTracks,
    contextQueue,
    effectiveQueue,
    loadingContextQueue,
    isJam,
    jamInfo,
    loadingJam,
    queueOpen,
    devices,
    loadingDevices,
    toggleQueue,
    loadContextQueue,
    loadJamInfo,
    setJamControl,
    endOrLeaveJam,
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
