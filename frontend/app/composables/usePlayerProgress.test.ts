import { mount } from '@vue/test-utils'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { defineComponent, nextTick } from 'vue'
import { PlaybackStatus, PlayerState } from '~/bindings/spotygo/internal/domain/models'
import * as PlayerService from '~/bindings/spotygo/internal/service/playerservice'
import { usePlayerProgress } from '~/composables/usePlayerProgress'
import { usePlayerStore } from '~/stores/player'
import { track } from '~~/tests/backend'

vi.mock('~/bindings/spotygo/internal/service/playerservice')

const START = 1_000_000

describe('usePlayerProgress', () => {
  let revision = 0

  beforeEach(() => {
    vi.useFakeTimers({ now: START })
  })

  function play(state: Partial<PlayerState>) {
    usePlayerStore().applyState(new PlayerState({
      revision: ++revision,
      status: PlaybackStatus.StatusPlaying,
      track: track('a'),
      durationMs: 10_000,
      updatedAtMs: START,
      ...state,
    }))
  }

  function setup() {
    let progress!: ReturnType<typeof usePlayerProgress>
    const wrapper = mount(defineComponent({ setup: () => ((progress = usePlayerProgress()), () => null) }))
    return { progress, wrapper }
  }

  it('moves with the clock and stops at the end', () => {
    play({ positionMs: 2000 })
    const { progress } = setup()
    vi.advanceTimersByTime(3000)
    expect(progress.displayMs.value).toBe(5000)
    vi.advanceTimersByTime(60_000)
    expect(progress.displayMs.value).toBe(10_000)
  })

  it.each([PlaybackStatus.StatusPaused, PlaybackStatus.StatusLoading, PlaybackStatus.StatusStopped])('stands still when %s', (status) => {
    play({ positionMs: 2000, status })
    const { progress } = setup()
    vi.advanceTimersByTime(5000)
    expect(progress.displayMs.value).toBe(2000)
    expect(vi.getTimerCount()).toBe(0)
  })

  it('ignores a clock that is behind', () => {
    play({ positionMs: 2000, updatedAtMs: START + 5000 })
    expect(setup().progress.displayMs.value).toBe(2000)
  })

  it('follows the finger while dragging and seeks once', async () => {
    play({ positionMs: 2000 })
    const { progress } = setup()
    progress.onDragStart()
    progress.onDrag([7000.4])
    vi.advanceTimersByTime(1000)
    expect(progress.displayMs.value).toBe(7000.4)

    await progress.onCommit([7500.6])
    progress.onDragEnd()
    expect(PlayerService.Seek).toHaveBeenCalledExactlyOnceWith(7501)
    expect(progress.isDragging.value).toBe(false)
  })

  it('stays at the chosen place until the player gets there', async () => {
    play({ positionMs: 2000, durationMs: 200_000 })
    const { progress } = setup()
    await progress.onCommit([90_000])
    vi.advanceTimersByTime(500)
    play({ positionMs: 2500, durationMs: 200_000, updatedAtMs: START + 500 })
    await nextTick()
    expect(progress.displayMs.value).toBe(90_500)
    play({ positionMs: 90_000, durationMs: 200_000, updatedAtMs: START + 500 })
    await nextTick()
    vi.advanceTimersByTime(5000)
    expect(progress.displayMs.value).toBe(95_000)
  })

  it.each([PlaybackStatus.StatusPlaying, PlaybackStatus.StatusPaused])('returns to the truth when seeking fails while %s', async (status) => {
    play({ positionMs: 2000, durationMs: 200_000, status })
    const { progress } = setup()
    await progress.onCommit([90_000])
    vi.advanceTimersByTime(3000)
    expect(progress.displayMs.value).toBe(status === PlaybackStatus.StatusPlaying ? 5000 : 2000)
  })

  it('does not carry the chosen place to the next track', async () => {
    play({ positionMs: 2000, durationMs: 200_000 })
    const { progress } = setup()
    await progress.onCommit([90_000])
    play({ positionMs: 0, durationMs: 200_000, track: track('b') })
    await nextTick()
    expect(progress.displayMs.value).toBe(0)
  })

  it('stops the timer together with the window', async () => {
    play({ positionMs: 0 })
    const { wrapper } = setup()
    await nextTick()
    expect(vi.getTimerCount()).toBe(1)
    wrapper.unmount()
    expect(vi.getTimerCount()).toBe(0)
  })
})
