import { useLocalStorage } from '@vueuse/core'
import * as PlayerService from '~/bindings/spotygo/internal/service/playerservice'
import type { PlayerState } from '~/bindings/spotygo/internal/domain/models'

const SEND_INTERVAL_MS = 60
const FALLBACK_VOLUME = 50
const LAST_AUDIBLE_KEY = 'spotygo:last-audible-volume'

function clampVolume(volume: number): number {
  return Math.max(0, Math.min(100, Math.round(volume)))
}

export function useVolume(confirmed: Ref<PlayerState>) {
  const run = useCommand()
  const { value: volume, hold, release } = useOptimistic(() => confirmed.value.volume)
  const lastAudible = useLocalStorage(LAST_AUDIBLE_KEY, FALLBACK_VOLUME)
  let beforeDrag: number | null = null
  let timer: ReturnType<typeof setTimeout> | undefined

  async function send(next: number) {
    if (!(await run(() => PlayerService.SetVolume(next)))) release()
  }

  function setVolume(next: number) {
    beforeDrag ??= volume.value
    hold(clampVolume(next))
    timer ??= setTimeout(() => {
      timer = undefined
      void send(volume.value)
    }, SEND_INTERVAL_MS)
  }

  async function commitVolume(next: number) {
    clearTimeout(timer)
    timer = undefined
    const target = clampVolume(next)
    const audible = target || (beforeDrag ?? volume.value)
    if (audible > 0) lastAudible.value = audible
    beforeDrag = null
    hold(target)
    await send(target)
  }

  async function toggleMute() {
    await commitVolume(volume.value > 0 ? 0 : lastAudible.value)
  }

  onScopeDispose(() => clearTimeout(timer))

  return { volume, setVolume, commitVolume, toggleMute }
}
