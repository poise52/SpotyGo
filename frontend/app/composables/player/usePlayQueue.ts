import { toast } from 'vue-sonner'
import * as PlayerService from '~/bindings/spotygo/internal/service/playerservice'
import type { PlayerState, Track } from '~/bindings/spotygo/internal/domain/models'

export function usePlayQueue(state: Ref<PlayerState>) {
  const { t } = useI18n()
  const run = useCommand()

  const upcoming = computed<Track[]>(() => state.value.queue ?? [])
  const nextTrack = computed<Track | null>(() => upcoming.value[0] ?? null)
  const userQueue = computed(() =>
    state.value.isJam ? [] : upcoming.value.filter((track) => track.queueSource === 'queue'),
  )
  const autoplayQueue = computed(() =>
    state.value.isJam ? [] : upcoming.value.filter((track) => track.queueSource === 'autoplay'),
  )
  const contextQueue = computed(() =>
    state.value.isJam
      ? upcoming.value
      : upcoming.value.filter((track) => track.queueSource !== 'queue' && track.queueSource !== 'autoplay'),
  )

  async function addToQueue(track: Track) {
    if (await run(() => PlayerService.AddToQueue(track), 'toast.addToQueueFailed')) {
      toast.success(t('toast.addedToQueue'))
    }
  }

  async function removeFromQueue(track: Track) {
    const { queueId } = track
    if (queueId) await run(() => PlayerService.RemoveFromQueue(queueId))
  }

  async function clearQueue() {
    if (await run(() => PlayerService.ClearQueue(), 'toast.clearQueueFailed')) {
      toast.success(t('toast.queueCleared'))
    }
  }

  async function playQueued(track: Track) {
    await run(() => PlayerService.PlayQueued(track), 'toast.playFailed')
  }

  return {
    upcoming,
    nextTrack,
    userQueue,
    contextQueue,
    autoplayQueue,
    addToQueue,
    removeFromQueue,
    clearQueue,
    playQueued,
  }
}
