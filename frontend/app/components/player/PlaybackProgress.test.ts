import { mount } from '@vue/test-utils'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { nextTick } from 'vue'
import { PlaybackStatus, PlayerState, RepeatMode } from '~/bindings/spotygo/internal/domain/models'
import * as PlayerService from '~/bindings/spotygo/internal/service/playerservice'
import PlaybackProgress from '~/components/player/PlaybackProgress.vue'
import { usePlayerStore } from '~/stores/player'
import { track } from '~~/tests/backend'

vi.mock('~/bindings/spotygo/internal/service/playerservice')

const START = 1_000_000
let revision = 0

function show(state: Partial<PlayerState>) {
  usePlayerStore().applyState(new PlayerState({
    revision: ++revision,
    repeat: RepeatMode.RepeatOff,
    status: PlaybackStatus.StatusPlaying,
    track: track('a'),
    durationMs: 200_000,
    updatedAtMs: Date.now(),
    ...state,
  }))
}

function shownTime(wrapper: ReturnType<typeof mount>) {
  return wrapper.get('[role="timer"]').attributes('aria-label')
}

describe('PlaybackProgress', () => {
  beforeEach(() => {
    vi.useFakeTimers({ now: START })
    HTMLElement.prototype.setPointerCapture = function () { this.dataset.captured = '1' }
    HTMLElement.prototype.hasPointerCapture = function () { return this.dataset.captured === '1' }
    HTMLElement.prototype.releasePointerCapture = function () { delete this.dataset.captured }
    vi.mocked(PlayerService.Seek).mockImplementation((async (positionMs: number) => {
      const { status } = usePlayerStore().state
      show({ status, positionMs })
    }) as never)
  })

  it('keeps moving after a click on the line and an arrow key', async () => {
    show({ positionMs: 60_000 })
    const wrapper = mount(PlaybackProgress, { attachTo: document.body })
    await nextTick()

    const slider = wrapper.get('[data-slot="slider"]')
    slider.element.getBoundingClientRect = () => new DOMRect(0, 0, 200, 10)
    await slider.trigger('pointerdown', { clientX: 100, pointerId: 1, button: 0 })
    await slider.trigger('pointerup', { clientX: 100, pointerId: 1 })
    expect(PlayerService.Seek).toHaveBeenLastCalledWith(100_000)
    vi.advanceTimersByTime(2000)
    await nextTick()
    expect(shownTime(wrapper)).toBe('1:42')

    const thumb = wrapper.get('[data-slot="slider-thumb"]')
    expect(document.activeElement).toBe(thumb.element)
    await thumb.trigger('keydown', { key: 'ArrowRight' })
    expect(PlayerService.Seek).toHaveBeenLastCalledWith(103_000)

    vi.advanceTimersByTime(10_000)
    await nextTick()
    expect(shownTime(wrapper)).toBe('1:53')
  })

  it('keeps moving after the thumb returns to where it was taken', async () => {
    show({ positionMs: 60_000, status: PlaybackStatus.StatusPaused })
    const wrapper = mount(PlaybackProgress, { attachTo: document.body })
    await nextTick()

    const slider = wrapper.get('[data-slot="slider"]')
    const thumb = wrapper.get('[data-slot="slider-thumb"]')
    slider.element.getBoundingClientRect = () => new DOMRect(0, 0, 200, 10)
    thumb.element.getBoundingClientRect = () => new DOMRect(Number(thumb.attributes('aria-valuenow')) / 1000, 0, 0, 10)
    await slider.trigger('pointerdown', { clientX: 60, pointerId: 1, button: 0 })
    await slider.trigger('pointermove', { clientX: 61, pointerId: 1 })
    await slider.trigger('pointermove', { clientX: 91, pointerId: 1 })
    expect(shownTime(wrapper)).toBe('1:30')
    await slider.trigger('pointermove', { clientX: 61, pointerId: 1 })
    expect(shownTime(wrapper)).toBe('1:00')
    await slider.trigger('pointerup', { clientX: 61, pointerId: 1 })

    show({ positionMs: 60_000 })
    await nextTick()
    vi.advanceTimersByTime(10_000)
    await nextTick()
    expect(shownTime(wrapper)).toBe('1:10')
  })
})
