import * as PlayerService from '~/bindings/spotygo/internal/service/playerservice'
import type { PlayerState } from '~/bindings/spotygo/internal/domain/models'

const SEND_INTERVAL_MS = 60
const FALLBACK_VOLUME = 50

function clampVolume(volume: number): number {
  return Math.max(0, Math.min(100, Math.round(volume)))
}

export function useVolume(confirmed: Ref<PlayerState>) {
  const run = useCommand()
  const { value: volume, hold, release } = useOptimistic(() => confirmed.value.volume)
  const lastAudible = ref(FALLBACK_VOLUME)
  let timer: ReturnType<typeof setTimeout> | undefined

  watch(volume, (next) => {
    if (next > 0) lastAudible.value = next
  }, { immediate: true, flush: 'sync' })

  async function send(next: number) {
    if (!(await run(() => PlayerService.SetVolume(next)))) release()
  }

  function setVolume(next: number) {
    hold(clampVolume(next))
    timer ??= setTimeout(() => {
      timer = undefined
      void send(volume.value)
    }, SEND_INTERVAL_MS)
  }

  async function commitVolume(next: number) {
    clearTimeout(timer)
    timer = undefined
    hold(clampVolume(next))
    await send(volume.value)
  }

  async function toggleMute() {
    await commitVolume(volume.value > 0 ? 0 : lastAudible.value)
  }

  onScopeDispose(() => clearTimeout(timer))

  return { volume, setVolume, commitVolume, toggleMute }
}
