import { PlaybackStatus } from '~/bindings/spotygo/internal/domain/models'

const REFRESH_INTERVAL_MS = 250
const SEEK_HOLD_MS = 2000
const SEEK_TOLERANCE_MS = 1000

interface PendingSeek {
  trackUri: string
  positionMs: number
  startedAt: number
}

export function usePlayerProgress() {
  const playerStore = usePlayerStore()

  const displayMs = ref(0)
  const isDragging = ref(false)
  let pendingSeek: PendingSeek | null = null
  let timer: ReturnType<typeof setInterval> | null = null
  let seekTimer: ReturnType<typeof setTimeout> | undefined

  function positionSince(positionMs: number, startedAt: number): number {
    const { status, durationMs } = playerStore.state
    const elapsed = status === PlaybackStatus.StatusPlaying && startedAt ? Math.max(0, Date.now() - startedAt) : 0
    const position = Math.max(0, positionMs + elapsed)
    return durationMs > 0 ? Math.min(position, durationMs) : position
  }

  function computePosition(): number {
    const { positionMs, updatedAtMs } = playerStore.state
    const actual = positionSince(positionMs, updatedAtMs)
    if (!pendingSeek) return actual
    const expected = positionSince(pendingSeek.positionMs, pendingSeek.startedAt)
    const confirmed = Math.abs(actual - expected) < SEEK_TOLERANCE_MS
    if (!confirmed && playerStore.isCurrentTrack(pendingSeek.trackUri)) return expected
    forgetSeek()
    return actual
  }

  function refresh() {
    if (!isDragging.value) displayMs.value = computePosition()
  }

  function forgetSeek() {
    clearTimeout(seekTimer)
    pendingSeek = null
  }

  function stopTimer() {
    if (timer !== null) clearInterval(timer)
    timer = null
  }

  watch(
    () => [
      playerStore.state.status,
      playerStore.state.positionMs,
      playerStore.state.updatedAtMs,
      playerStore.state.durationMs,
    ],
    () => {
      stopTimer()
      refresh()
      if (playerStore.state.status === PlaybackStatus.StatusPlaying) {
        timer = setInterval(refresh, REFRESH_INTERVAL_MS)
      }
    },
    { immediate: true },
  )

  onUnmounted(() => {
    stopTimer()
    forgetSeek()
  })

  function onDragStart() {
    isDragging.value = true
  }

  function onDrag(values: number[] | undefined) {
    if (isDragging.value && values?.[0] !== undefined) displayMs.value = values[0]
  }

  function onDragEnd() {
    isDragging.value = false
    refresh()
  }

  async function onCommit(values: number[] | undefined) {
    const positionMs = Math.round(values?.[0] ?? displayMs.value)
    forgetSeek()
    pendingSeek = { trackUri: playerStore.currentTrack?.uri ?? '', positionMs, startedAt: Date.now() }
    seekTimer = setTimeout(() => {
      forgetSeek()
      refresh()
    }, SEEK_HOLD_MS)
    refresh()
    await playerStore.seek(positionMs)
  }

  return {
    displayMs,
    isDragging,
    onDragStart,
    onDrag,
    onDragEnd,
    onCommit,
  }
}
