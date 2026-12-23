import { PlaybackStatus } from '~/bindings/spotygo/internal/domain/models'

export function usePlayerProgress() {
  const playerStore = usePlayerStore()

  const displayMs = ref(0)
  const isDragging = ref(false)
  let rafId: number | null = null

  function computePosition(): number {
    const s = playerStore.state
    if (!s) return 0
    if (s.status !== PlaybackStatus.StatusPlaying || !s.updatedAtMs) {
      return Math.max(0, Math.min(s.positionMs, s.durationMs || s.positionMs))
    }
    const elapsed = Date.now() - s.updatedAtMs
    const pos = s.positionMs + Math.max(0, elapsed)
    return s.durationMs > 0 ? Math.min(pos, s.durationMs) : pos
  }

  function tick() {
    if (!isDragging.value) {
      displayMs.value = computePosition()
    }
    if (playerStore.state.status === PlaybackStatus.StatusPlaying) {
      rafId = requestAnimationFrame(tick)
    } else {
      rafId = null
    }
  }

  function startLoop() {
    if (rafId !== null) return
    rafId = requestAnimationFrame(tick)
  }

  function stopLoop() {
    if (rafId !== null) {
      cancelAnimationFrame(rafId)
      rafId = null
    }
  }

  watch(
    () => [
      playerStore.state.status,
      playerStore.state.positionMs,
      playerStore.state.updatedAtMs,
      playerStore.state.durationMs,
    ],
    () => {
      if (!isDragging.value) {
        displayMs.value = computePosition()
      }
      if (playerStore.state.status === PlaybackStatus.StatusPlaying) {
        startLoop()
      } else {
        stopLoop()
      }
    },
    { immediate: true },
  )

  onUnmounted(() => {
    stopLoop()
  })

  function onDrag(values: number[] | undefined) {
    if (!values || values.length === 0) return
    isDragging.value = true
    displayMs.value = values[0] ?? 0
  }

  async function onCommit(values: number[] | undefined) {
    const target = values?.[0] ?? displayMs.value
    isDragging.value = false
    displayMs.value = target
    await playerStore.seek(Math.round(target))
  }

  return {
    displayMs,
    isDragging,
    onDrag,
    onCommit,
  }
}
