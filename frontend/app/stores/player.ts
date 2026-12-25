import { defineStore } from 'pinia'
import * as PlayerService from '~/bindings/spotygo/internal/service/playerservice'
import * as LibraryService from '~/bindings/spotygo/internal/service/libraryservice'
import { PlaybackStatus, PlayerState, RepeatMode, type Track } from '~/bindings/spotygo/internal/domain/models'
import { useConnectDevices } from '~/composables/player/useConnectDevices'
import { useCurrentArtist } from '~/composables/player/useCurrentArtist'
import { useJam } from '~/composables/player/useJam'
import { usePlaybackModes } from '~/composables/player/usePlaybackModes'
import { usePlayQueue } from '~/composables/player/usePlayQueue'
import { useRecentlyPlayed } from '~/composables/player/useRecentlyPlayed'
import { useRightPanel } from '~/composables/player/useRightPanel'
import { useVolume } from '~/composables/player/useVolume'
import { LIKED_TRACKS_URI, WAVE_URI } from '~/utils/contextUris'

const LIKED_PAGE_SIZE = 50

export const usePlayerStore = defineStore('player', () => {
  const run = useCommand()

  const confirmed = shallowRef(
    new PlayerState({
      status: PlaybackStatus.StatusStopped,
      volume: 50,
      repeat: RepeatMode.RepeatOff,
      deviceName: 'SpotyGo',
    }),
  )

  const modes = usePlaybackModes(confirmed)
  const volume = useVolume(confirmed)
  const state = computed<PlayerState>(() => ({
    ...confirmed.value,
    volume: volume.volume.value,
    shuffle: modes.shuffle.value,
    repeat: modes.repeat.value,
  }))

  const isPlaying = computed(() => confirmed.value.status === PlaybackStatus.StatusPlaying)
  const isLoading = computed(() => confirmed.value.status === PlaybackStatus.StatusLoading)
  const isJam = computed(() => confirmed.value.isJam)
  const isWave = computed(() => confirmed.value.contextUri === WAVE_URI)
  const currentTrack = computed<Track | null>(() => confirmed.value.track ?? null)

  const panel = useRightPanel()
  const queue = usePlayQueue(confirmed)
  const recent = useRecentlyPlayed(confirmed)
  const jam = useJam(isJam)
  const artist = useCurrentArtist(currentTrack, panel.nowPlayingOpen)
  const devices = useConnectDevices()

  function applyState(next: PlayerState) {
    if (next.revision >= confirmed.value.revision) confirmed.value = next
  }

  async function init() {
    await run(async () => applyState(await PlayerService.GetState()), 'toast.playerStateFailed')
  }

  function isCurrentTrack(uri: string): boolean {
    return Boolean(uri) && currentTrack.value?.uri === uri
  }

  async function playTrack(uri: string) {
    await run(() => PlayerService.PlayTrack(uri), 'toast.playFailed')
  }

  async function playContext(contextUri: string, trackUri = '') {
    await run(() => PlayerService.PlayContext(contextUri, trackUri), 'toast.playFailed')
  }

  async function playTracks(tracks: Track[], startUri = '', sourceUri = '') {
    await run(() => PlayerService.PlayTracks(tracks, startUri, sourceUri), 'toast.playFailed')
  }

  async function playLiked() {
    await run(async () => {
      const { items } = await LibraryService.GetLikedTracks(0, LIKED_PAGE_SIZE)
      if (items.length > 0) await PlayerService.PlayTracks(items, '', LIKED_TRACKS_URI)
    }, 'toast.playFailed')
  }

  async function playWave() {
    if (await run(() => PlayerService.PlayWave(), 'toast.playFailed')) panel.openQueue()
  }

  async function playRadio(seed: Track) {
    if (await run(() => PlayerService.PlayRadio(seed), 'toast.playFailed')) panel.openQueue()
  }

  async function togglePlay() {
    await run(() => PlayerService.TogglePlay())
  }

  async function next() {
    await run(() => PlayerService.Next())
  }

  async function prev() {
    await run(() => PlayerService.Prev())
  }

  async function seek(positionMs: number) {
    await run(() => PlayerService.Seek(positionMs))
  }

  return {
    state,
    isPlaying,
    isLoading,
    isJam,
    isWave,
    currentTrack,
    ...panel,
    ...queue,
    ...recent,
    ...jam,
    ...artist,
    ...devices,
    toggleShuffle: modes.toggleShuffle,
    cycleRepeat: modes.cycleRepeat,
    setVolume: volume.setVolume,
    commitVolume: volume.commitVolume,
    toggleMute: volume.toggleMute,
    applyState,
    init,
    isCurrentTrack,
    playTrack,
    playContext,
    playTracks,
    playLiked,
    playWave,
    playRadio,
    togglePlay,
    next,
    prev,
    seek,
  }
})
