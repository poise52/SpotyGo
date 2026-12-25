import { flushPromises } from '@vue/test-utils'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { nextTick, ref, shallowRef } from 'vue'
import { toast } from 'vue-sonner'
import { type JamInfo, PlayerState, RepeatMode, type Track } from '~/bindings/spotygo/internal/domain/models'
import * as LibraryService from '~/bindings/spotygo/internal/service/libraryservice'
import * as PlayerService from '~/bindings/spotygo/internal/service/playerservice'
import { useConnectDevices } from '~/composables/player/useConnectDevices'
import { useJam } from '~/composables/player/useJam'
import { usePlaybackModes } from '~/composables/player/usePlaybackModes'
import { usePlayQueue } from '~/composables/player/usePlayQueue'
import { useRecentlyPlayed } from '~/composables/player/useRecentlyPlayed'
import { useVolume } from '~/composables/player/useVolume'
import { deferred, track } from '~~/tests/backend'

vi.mock('~/bindings/spotygo/internal/service/playerservice')
vi.mock('~/bindings/spotygo/internal/service/libraryservice')

function playerState(state: Partial<PlayerState> = {}) {
  return shallowRef(new PlayerState({ volume: 40, repeat: RepeatMode.RepeatOff, ...state }))
}

describe('useVolume', () => {
  beforeEach(() => {
    vi.useFakeTimers()
    localStorage.clear()
  })

  it('sends only the last position of a quick drag', async () => {
    const { volume, setVolume } = useVolume(playerState())
    for (const position of [41, 45, 52.4]) setVolume(position)
    expect(volume.value).toBe(52)
    expect(PlayerService.SetVolume).not.toHaveBeenCalled()
    await vi.advanceTimersByTimeAsync(60)
    expect(PlayerService.SetVolume).toHaveBeenCalledExactlyOnceWith(52)
  })

  it('sends the final position once', async () => {
    const { setVolume, commitVolume } = useVolume(playerState())
    setVolume(60)
    await commitVolume(150)
    await vi.advanceTimersByTimeAsync(500)
    expect(PlayerService.SetVolume).toHaveBeenCalledExactlyOnceWith(100)
  })

  it('returns from silence to the same loudness', async () => {
    const { volume, toggleMute } = useVolume(playerState())
    await toggleMute()
    expect(volume.value).toBe(0)
    await toggleMute()
    expect(vi.mocked(PlayerService.SetVolume).mock.calls).toEqual([[0], [40]])
  })

  it('shows the real volume after a refusal', async () => {
    vi.mocked(PlayerService.SetVolume).mockRejectedValueOnce(new Error('offline'))
    const { volume, commitVolume } = useVolume(playerState())
    await commitVolume(90)
    expect(volume.value).toBe(40)
  })
})

describe('usePlaybackModes', () => {
  it('goes through every repeat mode', async () => {
    const { repeat, cycleRepeat } = usePlaybackModes(playerState())
    const order: RepeatMode[] = []
    for (let click = 0; click < 3; click++) {
      await cycleRepeat()
      order.push(repeat.value)
    }
    expect(order).toEqual([RepeatMode.RepeatContext, RepeatMode.RepeatTrack, RepeatMode.RepeatOff])
    expect(vi.mocked(PlayerService.SetRepeat).mock.calls.flat()).toEqual(order)
  })

  it('takes a refused shuffle back', async () => {
    vi.mocked(PlayerService.SetShuffle).mockRejectedValueOnce(new Error('403'))
    const { shuffle, toggleShuffle } = usePlaybackModes(playerState())
    const click = toggleShuffle()
    expect(shuffle.value).toBe(true)
    await click
    expect(shuffle.value).toBe(false)
  })
})

describe('usePlayQueue', () => {
  const queue = ['queue', 'context', 'autoplay', ''].map((queueSource, index) => track(String(index), { queueSource, queueId: queueSource && String(index) }))

  it('puts every track into exactly one section', () => {
    const sections = usePlayQueue(playerState({ queue }))
    const all = [...sections.userQueue.value, ...sections.contextQueue.value, ...sections.autoplayQueue.value]
    expect(all).toHaveLength(queue.length)
    expect(new Set(all).size).toBe(queue.length)
    expect(sections.nextTrack.value).toBe(queue[0])
  })

  it('shows a jam as a single list', () => {
    const sections = usePlayQueue(playerState({ queue, isJam: true }))
    expect(sections.contextQueue.value).toEqual(queue)
    expect(sections.userQueue.value).toEqual([])
  })

  it('removes only the tracks it owns', async () => {
    const { removeFromQueue } = usePlayQueue(playerState({ queue }))
    await removeFromQueue(queue[0]!)
    await removeFromQueue(queue[3]!)
    expect(PlayerService.RemoveFromQueue).toHaveBeenCalledExactlyOnceWith('0')
  })
})

describe('useRecentlyPlayed', () => {
  it('drops the answer that came after signing out', async () => {
    const slow = deferred<Track[]>()
    vi.mocked(LibraryService.GetRecentlyPlayed).mockReturnValueOnce(slow.promise as never)
    const recent = useRecentlyPlayed(playerState())
    const loading = recent.loadRecentlyPlayed()
    recent.restoreRecentlyPlayed(null)
    slow.resolve([track('private')])
    await loading
    expect(recent.recentlyPlayed.value).toEqual([])
  })

  it('puts this session first and repeats nothing', async () => {
    vi.mocked(LibraryService.GetRecentlyPlayed).mockResolvedValue([track('b'), track('c')])
    const recent = useRecentlyPlayed(playerState({ previous: [track('a'), track('b'), track('', { uri: '' })] }))
    expect(recent.saveRecentlyPlayed()).toBeNull()
    await recent.loadRecentlyPlayed()
    await recent.loadRecentlyPlayed()
    expect(recent.recentlyPlayed.value.map((entry) => entry.id)).toEqual(['a', 'b', 'c'])
    expect(LibraryService.GetRecentlyPlayed).toHaveBeenCalledOnce()
  })
})

describe('useJam', () => {
  const jam: JamInfo = { active: true, supported: true, members: [], isHost: true, allowControl: false }

  it('forgets the answer about a jam that is over', async () => {
    const slow = deferred<JamInfo>()
    vi.mocked(PlayerService.GetJamInfo).mockReturnValue(slow.promise as ReturnType<typeof PlayerService.GetJamInfo>)
    const isJam = ref(false)
    const { jamInfo } = useJam(isJam)
    isJam.value = true
    await nextTick()
    isJam.value = false
    await nextTick()
    slow.resolve(jam)
    await flushPromises()
    expect(jamInfo.value).toBeNull()
  })

  it('takes a refused permission back', async () => {
    vi.mocked(PlayerService.GetJamInfo).mockResolvedValue(jam)
    vi.mocked(PlayerService.SetJamControl).mockRejectedValue(new Error('403'))
    const { jamInfo, loadJamInfo, setJamControl } = useJam(ref(true))
    await loadJamInfo()
    const click = setJamControl(true)
    expect(jamInfo.value?.allowControl).toBe(true)
    await click
    expect(jamInfo.value?.allowControl).toBe(false)
  })

  it('does not leave a jam it cannot control', async () => {
    vi.mocked(PlayerService.GetJamInfo).mockResolvedValue({ ...jam, supported: false })
    const { loadJamInfo, endOrLeaveJam } = useJam(ref(true))
    await loadJamInfo()
    await endOrLeaveJam()
    expect(PlayerService.EndOrLeaveJam).not.toHaveBeenCalled()
    expect(toast.info).toHaveBeenCalledOnce()
  })
})

describe('useConnectDevices', () => {
  it('refreshes the list only after a successful switch', async () => {
    vi.mocked(PlayerService.GetConnectDevices).mockResolvedValue([])
    vi.mocked(PlayerService.TransferPlayback).mockRejectedValueOnce(new Error('404'))
    const { transferDevice, loadingDevices } = useConnectDevices()
    await transferDevice('')
    await transferDevice('phone')
    expect(PlayerService.GetConnectDevices).not.toHaveBeenCalled()
    await transferDevice('phone')
    expect(PlayerService.GetConnectDevices).toHaveBeenCalledOnce()
    expect(loadingDevices.value).toBe(false)
  })
})
