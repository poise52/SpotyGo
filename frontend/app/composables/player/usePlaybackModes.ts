import * as PlayerService from '~/bindings/spotygo/internal/service/playerservice'
import { type PlayerState, RepeatMode } from '~/bindings/spotygo/internal/domain/models'

const REPEAT_ORDER = [RepeatMode.RepeatOff, RepeatMode.RepeatContext, RepeatMode.RepeatTrack]

export function usePlaybackModes(confirmed: Ref<PlayerState>) {
  const run = useCommand()
  const shuffle = useOptimistic(() => confirmed.value.shuffle)
  const repeat = useOptimistic(() => confirmed.value.repeat)

  async function toggleShuffle() {
    const next = !shuffle.value.value
    shuffle.hold(next)
    if (!(await run(() => PlayerService.SetShuffle(next)))) shuffle.release()
  }

  async function cycleRepeat() {
    const position = REPEAT_ORDER.indexOf(repeat.value.value)
    const next = REPEAT_ORDER[(position + 1) % REPEAT_ORDER.length] ?? RepeatMode.RepeatOff
    repeat.hold(next)
    if (!(await run(() => PlayerService.SetRepeat(next)))) repeat.release()
  }

  return { shuffle: shuffle.value, repeat: repeat.value, toggleShuffle, cycleRepeat }
}
