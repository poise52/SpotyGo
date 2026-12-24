import { mount } from '@vue/test-utils'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { nextTick } from 'vue'
import { PlaybackStatus, PlayerState, RepeatMode } from '~/bindings/spotygo/internal/domain/models'
import * as LibraryService from '~/bindings/spotygo/internal/service/libraryservice'
import * as PlayerService from '~/bindings/spotygo/internal/service/playerservice'
import LikeButton from '~/components/player/LikeButton.vue'
import PlaybackProgress from '~/components/player/PlaybackProgress.vue'
import RollingTime from '~/components/player/RollingTime.vue'
import TransportControls from '~/components/player/TransportControls.vue'
import { translate } from '~/composables/useI18n'
import { usePlayerStore } from '~/stores/player'
import { track } from '~~/tests/backend'

vi.mock('~/bindings/spotygo/internal/service/playerservice')
vi.mock('~/bindings/spotygo/internal/service/libraryservice')

let revision = 0

function show(state: Partial<PlayerState>) {
  usePlayerStore().applyState(new PlayerState({ revision: ++revision, repeat: RepeatMode.RepeatOff, ...state }))
}

describe('TransportControls', () => {
  function button(key: 'player.shuffle' | 'player.repeat' | 'player.previous' | 'player.playPause' | 'player.next') {
    return mount(TransportControls).get(`button[aria-label="${translate('en', key)}"]`)
  }

  it.each([
    ['player.previous', PlayerService.Prev],
    ['player.playPause', PlayerService.TogglePlay],
    ['player.next', PlayerService.Next],
  ] as const)('%s sends one command', async (name, command) => {
    await button(name).trigger('click')
    expect(command).toHaveBeenCalledOnce()
  })

  it('locks the modes that Spotify forbids', async () => {
    show({ canShuffle: false, canRepeat: true })
    expect(button('player.shuffle').attributes('disabled')).toBeDefined()
    expect(button('player.repeat').attributes('disabled')).toBeUndefined()
    await button('player.repeat').trigger('click')
    expect(PlayerService.SetRepeat).toHaveBeenCalledExactlyOnceWith(RepeatMode.RepeatContext)
  })

  it('highlights only the enabled modes', () => {
    show({ canShuffle: true, canRepeat: true, shuffle: true })
    expect(button('player.shuffle').attributes('aria-pressed')).toBe('true')
    expect(button('player.repeat').attributes('aria-pressed')).toBe('false')
  })
})

describe('RollingTime', () => {
  it.each([[0, '0:00'], [83_000, '1:23'], [754_000, '12:34'], [6_000_000, '100:00']])('rolls %i ms to %s', (ms, label) => {
    const wrapper = mount(RollingTime, { props: { ms } })
    expect(wrapper.attributes('aria-label')).toBe(label)
    const digits = wrapper.findAll('span.flex-col').map((column) => {
      const shift = Number(/translateY\(-?(\d)rem\)/.exec(column.attributes('style') ?? '')?.[1])
      return column.findAll('span')[shift]?.text()
    })
    expect(digits.join('')).toBe(label.replace(':', ''))
  })
})

describe('PlaybackProgress', () => {
  beforeEach(() => {
    vi.useFakeTimers({ now: 1_000_000 })
  })

  function fill(wrapper: ReturnType<typeof mount>) {
    return wrapper.get('.bg-foreground').attributes('style')
  }

  it('fills the line by the share of the played time', async () => {
    show({ track: track('a'), durationMs: 200_000, positionMs: 50_000, status: PlaybackStatus.StatusPaused })
    const wrapper = mount(PlaybackProgress)
    expect(fill(wrapper)).toContain('translateX(-75%)')
    expect(wrapper.text()).toContain('3:20')

    show({ track: track('b'), durationMs: 0, positionMs: 0, status: PlaybackStatus.StatusLoading })
    await nextTick()
    expect(fill(wrapper)).toContain('translateX(-100%)')
  })

  it('rebuilds nothing while the music plays', async () => {
    show({ track: track('a'), durationMs: 200_000, positionMs: 60_000, updatedAtMs: 1_000_000, status: PlaybackStatus.StatusPlaying })
    const wrapper = mount(PlaybackProgress)
    await nextTick()
    const changes: MutationRecord[] = []
    const observer = new MutationObserver((records) => changes.push(...records))
    observer.observe(wrapper.element, { subtree: true, childList: true, characterData: true })
    for (let second = 0; second < 30; second++) {
      vi.advanceTimersByTime(1000)
      await nextTick()
    }
    changes.push(...observer.takeRecords())
    observer.disconnect()
    expect(wrapper.get('[role="timer"]').attributes('aria-label')).toBe('1:30')
    expect(changes).toEqual([])
  })
})

describe('LikeButton', () => {
  it('answers the click before Spotify does', async () => {
    vi.mocked(LibraryService.SetLiked).mockReturnValue(new Promise(() => undefined) as never)
    const wrapper = mount(LikeButton, { props: { uri: 'spotify:track:a' } })
    const before = wrapper.attributes('aria-label')
    await wrapper.trigger('click')
    expect(LibraryService.SetLiked).toHaveBeenCalledExactlyOnceWith('spotify:track:a', true)
    expect(wrapper.attributes('aria-label')).not.toBe(before)
  })
})
