import { defineStore } from 'pinia'
import { toast } from 'vue-sonner'
import * as LibraryService from '~/bindings/spotygo/internal/service/libraryservice'
import * as PlayerService from '~/bindings/spotygo/internal/service/playerservice'
import {
  type Artist,
  type ConnectDevice,
  type JamInfo,
  PlaybackStatus,
  PlayerState,
  RepeatMode,
  type Track,
} from '~/bindings/spotygo/internal/domain/models'

export type RightPanelMode = 'none' | 'nowPlaying' | 'queue'

function clampVolume(volume: number): number {
  return Math.max(0, Math.min(100, Math.round(volume)))
}

export const usePlayerStore = defineStore('player', () => {
  const { t } = useI18n()
  const state = ref<PlayerState>(
    new PlayerState({
      status: PlaybackStatus.StatusStopped,
      volume: 50,
      repeat: RepeatMode.RepeatOff,
      deviceName: 'SpotyGo',
      isJam: false,
      smartShuffle: false,
      queue: [],
      previous: [],
    }),
  )
  const lastNonZeroVolume = ref(50)
  const rightPanel = ref<RightPanelMode>('none')
  const devices = ref<ConnectDevice[]>([])
  const loadingDevices = ref(false)

  const apiQueue = ref<Track[]>([])
  const loadingApiQueue = ref(false)
  const clearingQueue = ref(false)

  const rawContextTracks = ref<Track[]>([])
  const loadedContextUri = ref('')
  const loadingContextQueue = ref(false)

  const currentArtist = ref<Artist | null>(null)
  const loadingCurrentArtist = ref(false)
  const artistCache = new Map<string, Artist>()

  const jamInfo = ref<JamInfo | null>(null)
  const loadingJam = ref(false)
  const apiRecentlyPlayed = ref<Track[]>([])
  const loadingRecentlyPlayed = ref(false)

  let apiQueueSeq = 0
  let contextQueueSeq = 0
  let currentArtistSeq = 0
  let jamRequestSeq = 0
  let recentRequestSeq = 0
  let volumeTimer: ReturnType<typeof setTimeout> | null = null
  let pendingVolume: number | null = null
  let trackQueueTimer: ReturnType<typeof setTimeout> | null = null
  let addQueueTimer: ReturnType<typeof setTimeout> | null = null

  const queueOpen = computed({
    get: () => rightPanel.value === 'queue',
    set: (open: boolean) => {
      if (open) {
        rightPanel.value = 'queue'
      } else if (rightPanel.value === 'queue') {
        rightPanel.value = 'none'
      }
    },
  })
  const nowPlayingOpen = computed(() => rightPanel.value === 'nowPlaying')

  const isPlaying = computed(() => state.value.status === PlaybackStatus.StatusPlaying)
  const isLoading = computed(() => state.value.status === PlaybackStatus.StatusLoading)
  const currentTrack = computed(() => state.value.track ?? null)
  const queue = computed<Track[]>(() => state.value.queue ?? [])
  const namedSoloistQueue = computed<Track[]>(() =>
    queue.value.filter((item) => Boolean(item.name?.trim())),
  )
  const previousTracks = computed<Track[]>(() => state.value.previous ?? [])
  const recentlyPlayed = computed<Track[]>(() => {
    const seen = new Set<string>()
    const merged: Track[] = []
    for (const track of [...previousTracks.value, ...apiRecentlyPlayed.value]) {
      const key = track.uri || track.id
      if (!key || seen.has(key)) continue
      seen.add(key)
      merged.push(track)
    }
    return merged
  })
  const isJam = computed(() => Boolean(state.value.isJam))
  const isSmartShuffle = computed(() => Boolean(state.value.smartShuffle))

  const contextQueue = computed<Track[]>(() => {
    const items = rawContextTracks.value
    if (items.length === 0) return []
    const currentUri = state.value.track?.uri
    if (!currentUri) return items
    const idx = items.findIndex((item) => item.uri === currentUri)
    if (idx === -1) return items
    return items.slice(idx + 1)
  })

  const effectiveQueue = computed<Track[]>(() => {
    if (namedSoloistQueue.value.length > 0) return namedSoloistQueue.value
    if (apiQueue.value.length > 0) return apiQueue.value
    return contextQueue.value
  })

  const userQueue = computed<Track[]>(() =>
    isJam.value ? [] : effectiveQueue.value.filter((item) => item.queueSource === 'queue'),
  )

  const contextUpcoming = computed<Track[]>(() =>
    isJam.value
      ? effectiveQueue.value
      : effectiveQueue.value.filter((item) => item.queueSource !== 'queue'),
  )

  function refreshSoloistQueue() {
    void PlayerService.RefreshQueue().catch(() => undefined)
  }

  async function clearUserQueue() {
    if (clearingQueue.value) return
    clearingQueue.value = true
    try {
      await PlayerService.ClearUserQueue()
      refreshSoloistQueue()
      void loadApiQueue()
      toast.success(t('toast.queueCleared'))
    } catch (err) {
      toast.error(t('toast.clearQueueFailed', { err: String(err) }))
    } finally {
      clearingQueue.value = false
    }
  }

  async function loadApiQueue() {
    const seq = ++apiQueueSeq
    loadingApiQueue.value = true
    try {
      const items = await PlayerService.GetQueue()
      if (seq !== apiQueueSeq) return
      apiQueue.value = items
    } catch {
      return
    } finally {
      if (seq === apiQueueSeq) {
        loadingApiQueue.value = false
      }
    }
  }

  async function loadCurrentArtist(artistUri?: string) {
    const targetUri = artistUri ?? currentTrack.value?.artists?.[0]?.uri ?? ''
    if (!targetUri) {
      currentArtistSeq += 1
      currentArtist.value = null
      loadingCurrentArtist.value = false
      return
    }
    const cached = artistCache.get(targetUri)
    if (cached) {
      currentArtistSeq += 1
      currentArtist.value = cached
      loadingCurrentArtist.value = false
      return
    }
    const fallback = currentTrack.value?.artists?.find((item) => item.uri === targetUri) ?? null
    currentArtist.value = fallback
    const seq = ++currentArtistSeq
    loadingCurrentArtist.value = true
    try {
      const full = await LibraryService.GetArtist(targetUri)
      if (seq !== currentArtistSeq) return
      if (full?.uri) {
        artistCache.set(targetUri, full)
        currentArtist.value = full
      }
    } catch {
      return
    } finally {
      if (seq === currentArtistSeq) {
        loadingCurrentArtist.value = false
      }
    }
  }

  async function loadRecentlyPlayed(limit = 25) {
    const seq = ++recentRequestSeq
    loadingRecentlyPlayed.value = true
    try {
      const items = await LibraryService.GetRecentlyPlayed(limit)
      if (seq !== recentRequestSeq) return
      apiRecentlyPlayed.value = items
    } catch {
      return
    } finally {
      if (seq === recentRequestSeq) {
        loadingRecentlyPlayed.value = false
      }
    }
  }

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
      toast.success(allow ? t('toast.jamControlEnabled') : t('toast.jamControlQueueOnly'))
    } catch (err) {
      if (prev) jamInfo.value = prev
      toast.error(t('toast.jamControlFailed', { err: String(err) }))
    }
  }

  async function endOrLeaveJam() {
    const wasHost = Boolean(jamInfo.value?.isHost)
    const supported = Boolean(jamInfo.value?.supported)
    try {
      await PlayerService.EndOrLeaveJam()
      jamRequestSeq += 1
      jamInfo.value = null
      toast.success(
        wasHost
          ? t('toast.jamEnded')
          : supported
            ? t('toast.jamLeft')
            : t('toast.jamDisconnectedLocal'),
      )
    } catch (err) {
      toast.error(t('toast.jamLeaveFailed', { err: String(err) }))
    }
  }

  function scheduleTrackQueueRefresh() {
    if (trackQueueTimer !== null) {
      clearTimeout(trackQueueTimer)
    }
    trackQueueTimer = setTimeout(() => {
      trackQueueTimer = null
      void loadApiQueue()
    }, 300)
  }

  function scheduleAddQueueRefresh() {
    if (addQueueTimer !== null) {
      clearTimeout(addQueueTimer)
    }
    addQueueTimer = setTimeout(() => {
      addQueueTimer = null
      void loadApiQueue()
    }, 400)
  }

  watch(
    [() => namedSoloistQueue.value.length, () => state.value.contextUri ?? ''],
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
      void loadApiQueue()
    } else {
      jamRequestSeq += 1
      jamInfo.value = null
    }
  })

  watch(rightPanel, (mode) => {
    if (mode === 'queue' || mode === 'nowPlaying') {
      refreshSoloistQueue()
      void loadApiQueue()
    }
    if (mode === 'queue') {
      if (isJam.value) {
        void loadJamInfo()
      }
      const ctxUri = state.value.contextUri ?? ''
      if (namedSoloistQueue.value.length === 0 && ctxUri && rawContextTracks.value.length === 0) {
        void loadContextQueue(ctxUri, true)
      }
    }
    if (mode === 'nowPlaying') {
      void loadCurrentArtist()
    }
  })

  watch(
    () => currentTrack.value?.uri ?? '',
    (uri, prevUri) => {
      if (uri && uri !== prevUri) {
        scheduleTrackQueueRefresh()
      }
    },
  )

  watch(
    () => currentTrack.value?.artists?.[0]?.uri ?? '',
    (artistUri) => {
      if (nowPlayingOpen.value) {
        void loadCurrentArtist(artistUri)
      }
    },
  )

  function openQueue() {
    rightPanel.value = 'queue'
  }

  function openNowPlaying() {
    rightPanel.value = 'nowPlaying'
  }

  function closeRightPanel() {
    rightPanel.value = 'none'
  }

  function toggleQueue() {
    rightPanel.value = rightPanel.value === 'queue' ? 'none' : 'queue'
  }

  function toggleNowPlaying() {
    rightPanel.value = rightPanel.value === 'nowPlaying' ? 'none' : 'nowPlaying'
  }

  async function init() {
    const wasJam = isJam.value
    const prevQueueLen = namedSoloistQueue.value.length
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
        namedSoloistQueue.value.length === 0 &&
        nextContextUri &&
        rawContextTracks.value.length === 0 &&
        prevQueueLen === 0 &&
        prevContextUri === nextContextUri
      ) {
        void loadContextQueue(nextContextUri, true)
      }
      refreshSoloistQueue()
      void loadApiQueue()
    } catch (err) {
      toast.error(t('toast.playerStateFailed', { err: String(err) }))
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
      toast.error(t('toast.loadDevicesFailed', { err: String(err) }))
    } finally {
      loadingDevices.value = false
    }
  }

  async function transferDevice(deviceId: string) {
    if (!deviceId) return
    try {
      await PlayerService.TransferPlayback(deviceId)
      toast.success(t('toast.playbackTransferred'))
      await loadDevices()
    } catch (err) {
      toast.error(t('toast.transferFailed', { err: String(err) }))
    }
  }

  async function play(uri: string, contextUri = '') {
    try {
      await PlayerService.Play(uri, contextUri)
    } catch (err) {
      toast.error(t('toast.playFailed', { err: String(err) }))
    }
  }

  async function playTracks(uris: string[], startUri: string) {
    try {
      await PlayerService.PlayTracks(uris, startUri)
    } catch (err) {
      toast.error(t('toast.playFailed', { err: String(err) }))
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

  async function flushVolume(clamped: number) {
    try {
      await PlayerService.SetVolume(clamped)
    } catch (err) {
      toast.error(String(err))
    }
  }

  async function setVolume(volume: number) {
    const clamped = clampVolume(volume)
    state.value.volume = clamped
    if (clamped > 0) {
      lastNonZeroVolume.value = clamped
    }
    pendingVolume = clamped
    if (volumeTimer !== null) return
    volumeTimer = setTimeout(() => {
      volumeTimer = null
      const target = pendingVolume
      pendingVolume = null
      if (target !== null) {
        void flushVolume(target)
      }
    }, 60)
  }

  async function commitVolume(volume: number) {
    const clamped = clampVolume(volume)
    if (volumeTimer !== null) {
      clearTimeout(volumeTimer)
      volumeTimer = null
    }
    pendingVolume = null
    state.value.volume = clamped
    if (clamped > 0) {
      lastNonZeroVolume.value = clamped
    }
    await flushVolume(clamped)
  }

  async function toggleMute() {
    if (state.value.volume > 0) {
      await commitVolume(0)
    } else {
      await commitVolume(lastNonZeroVolume.value || 50)
    }
  }

  async function toggleShuffle() {
    const prev = Boolean(state.value.shuffle)
    const prevSmart = Boolean(state.value.smartShuffle)
    const next = !prev
    state.value.shuffle = next
    if (!next) {
      state.value.smartShuffle = false
    }
    try {
      await PlayerService.SetShuffle(next)
      refreshSoloistQueue()
      void loadApiQueue()
    } catch (err) {
      state.value.shuffle = prev
      state.value.smartShuffle = prevSmart
      toast.error(String(err))
    }
  }

  async function cycleRepeat() {
    const order = [RepeatMode.RepeatOff, RepeatMode.RepeatContext, RepeatMode.RepeatTrack]
    const prevMode = state.value.repeat
    const idx = order.indexOf(prevMode)
    const nextMode = order[(idx + 1) % order.length] ?? RepeatMode.RepeatOff
    state.value.repeat = nextMode
    try {
      await PlayerService.SetRepeat(nextMode)
    } catch (err) {
      state.value.repeat = prevMode
      toast.error(String(err))
    }
  }

  async function addToQueue(trackUri: string) {
    try {
      await PlayerService.AddToQueue(trackUri)
      toast.success(t('toast.addedToQueue'))
      scheduleAddQueueRefresh()
    } catch (err) {
      toast.error(t('toast.addToQueueFailed', { err: String(err) }))
    }
  }

  onScopeDispose(() => {
    if (volumeTimer !== null) clearTimeout(volumeTimer)
    if (trackQueueTimer !== null) clearTimeout(trackQueueTimer)
    if (addQueueTimer !== null) clearTimeout(addQueueTimer)
  })

  return {
    state,
    isPlaying,
    isLoading,
    currentTrack,
    currentArtist,
    loadingCurrentArtist,
    queue,
    apiQueue,
    loadingApiQueue,
    clearingQueue,
    previousTracks,
    recentlyPlayed,
    loadingRecentlyPlayed,
    contextQueue,
    effectiveQueue,
    userQueue,
    contextUpcoming,
    loadingContextQueue,
    isJam,
    isSmartShuffle,
    jamInfo,
    loadingJam,
    rightPanel,
    queueOpen,
    nowPlayingOpen,
    devices,
    loadingDevices,
    openQueue,
    openNowPlaying,
    closeRightPanel,
    toggleQueue,
    toggleNowPlaying,
    loadApiQueue,
    clearUserQueue,
    loadCurrentArtist,
    loadRecentlyPlayed,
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
    playTracks,
    togglePlay,
    next,
    prev,
    seek,
    setVolume,
    commitVolume,
    toggleMute,
    toggleShuffle,
    cycleRepeat,
    addToQueue,
  }
})
