import { flushPromises, mount } from '@vue/test-utils'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { createPinia, setActivePinia } from 'pinia'
import {
  AppSettings, AuthStatus, PlaybackStatus, PlayerState, type Playlist, RepeatMode, SoloistInfo, SoloistStatus, type Track,
} from '~/bindings/spotygo/internal/domain/models'
import * as AuthService from '~/bindings/spotygo/internal/service/authservice'
import * as LibraryService from '~/bindings/spotygo/internal/service/libraryservice'
import * as PlayerService from '~/bindings/spotygo/internal/service/playerservice'
import * as SettingsService from '~/bindings/spotygo/internal/service/settingsservice'
import * as SystemService from '~/bindings/spotygo/internal/service/systemservice'
import * as WindowService from '~/bindings/spotygo/internal/service/windowservice'
import MainWindow from '~/components/layout/MainWindow.vue'
import MiniPlayer from '~/components/mini/MiniPlayer.vue'
import { translate } from '~/composables/useI18n'
import { useWindowSwitch } from '~/composables/useWindowSwitch'
import { useAuthStore } from '~/stores/auth'
import { useLibraryStore } from '~/stores/library'
import { usePlayerStore } from '~/stores/player'
import { deferred, track } from '~~/tests/backend'

vi.mock('~/bindings/spotygo/internal/service/authservice')
vi.mock('~/bindings/spotygo/internal/service/libraryservice')
vi.mock('~/bindings/spotygo/internal/service/playerservice')
vi.mock('~/bindings/spotygo/internal/service/settingsservice')
vi.mock('~/bindings/spotygo/internal/service/systemservice')
vi.mock('~/bindings/spotygo/internal/service/windowservice')

vi.mock('~/components/ui/command', () => {
  const plain = { template: '<div><slot /></div>' }
  return {
    CommandDialog: { props: ['open'], template: '<div v-if="open"><slot /></div>' },
    CommandGroup: plain,
    CommandItem: plain,
    CommandList: plain,
    CommandSeparator: plain,
  }
})
vi.mock('~/components/ui/dialog', () => {
  const plain = { template: '<div><slot /></div>' }
  return {
    Dialog: { props: ['open'], template: '<div v-if="open"><slot /></div>' },
    DialogContent: plain,
    DialogDescription: plain,
    DialogFooter: plain,
    DialogHeader: plain,
    DialogTitle: plain,
  }
})

function playlist(id: string): Playlist {
  return { id, uri: `spotify:playlist:${id}`, name: id, trackCount: 1, canEdit: true }
}

const first = new AuthStatus({ authenticated: true, username: 'first', displayName: 'First' })
const second = new AuthStatus({ authenticated: true, username: 'second', displayName: 'Second' })
const global = { stubs: { Toaster: true } }

function backendOf(name: string) {
  vi.mocked(LibraryService.GetPlaylists).mockResolvedValue([playlist(`${name}-playlist`)])
  vi.mocked(LibraryService.GetRecentlyPlayed).mockResolvedValue([track(`${name}-song`)])
}

beforeEach(() => {
  backendOf('first')
  vi.mocked(LibraryService.GetLibraryAlbums).mockResolvedValue([])
  vi.mocked(LibraryService.GetLibraryArtists).mockResolvedValue([])
  vi.mocked(LibraryService.GetFeaturedPlaylists).mockResolvedValue([])
  vi.mocked(LibraryService.GetLikedStates).mockResolvedValue({})
  vi.mocked(SettingsService.GetSettings).mockResolvedValue(new AppSettings({ language: 'en' }))
  vi.mocked(SettingsService.GetSoloistInfo).mockResolvedValue(new SoloistInfo({ status: SoloistStatus.SoloistReady }))
  vi.mocked(SystemService.GetPlatform).mockResolvedValue('windows')
  vi.mocked(PlayerService.GetState).mockResolvedValue(new PlayerState({
    revision: 1, status: PlaybackStatus.StatusPlaying, repeat: RepeatMode.RepeatOff, track: track('a'), volume: 40,
  }))
  vi.mocked(WindowService.TakeView).mockResolvedValue('')
})

async function openMainWindow(status: AuthStatus) {
  vi.mocked(AuthService.GetStatus).mockResolvedValue(status)
  await useAuthStore().init()
  const wrapper = mount(MainWindow, { global, attachTo: document.body })
  await flushPromises()
  return wrapper
}

function press(details: KeyboardEventInit) {
  document.body.dispatchEvent(new KeyboardEvent('keydown', { bubbles: true, cancelable: true, ...details }))
}

describe('keyboard', () => {
  it('opens the search on a russian keyboard layout', async () => {
    const wrapper = await openMainWindow(first)
    press({ key: 'л', code: 'KeyK', ctrlKey: true })
    await flushPromises()
    expect(wrapper.find(`input[placeholder="${translate('en', 'search.commandPlaceholder')}"]`).exists()).toBe(true)
  })

  it.each([
    ['main window', () => openMainWindow(first)],
    ['mini player', async () => mount(MiniPlayer, { global, attachTo: document.body })],
  ])('toggles the playback once while the space bar is held in the %s', async (_, open) => {
    await open()
    press({ key: ' ', code: 'Space' })
    for (let count = 0; count < 5; count++) press({ key: ' ', code: 'Space', repeat: true })
    expect(PlayerService.TogglePlay).toHaveBeenCalledOnce()
  })
})

it('reads the settings once at the start', async () => {
  await openMainWindow(first)
  expect(SettingsService.GetSettings).toHaveBeenCalledOnce()
  expect(SettingsService.GetSoloistInfo).toHaveBeenCalledOnce()
})

describe('another user', () => {
  it('sees nothing of the user whose session ended in the mini player', async () => {
    const before = await openMainWindow(first)
    await useWindowSwitch().openMini()
    let saved = vi.mocked(WindowService.ShowMini).mock.calls[0]![0]
    vi.mocked(WindowService.TakeView).mockImplementation((async () => {
      const view = saved
      saved = ''
      return view
    }) as never)

    before.unmount()
    setActivePinia(createPinia())
    backendOf('second')
    const wrapper = await openMainWindow(new AuthStatus())
    useAuthStore().setStatus(second)
    await flushPromises()

    expect(useLibraryStore().playlists.map((entry) => entry.id)).toEqual(['second-playlist'])
    expect(usePlayerStore().recentlyPlayed.map((entry) => entry.id)).toEqual(['second-song'])
    expect(wrapper.text()).not.toContain('first-playlist')
  })

  it('sees nothing of an answer that came after the first user signed out', async () => {
    const slow = deferred<Track[]>()
    vi.mocked(LibraryService.GetRecentlyPlayed).mockReturnValueOnce(slow.promise as never)
    await openMainWindow(first)
    await useAuthStore().logout()
    await flushPromises()
    slow.resolve([track('first-song')])
    await flushPromises()

    backendOf('second')
    useAuthStore().setStatus(second)
    await flushPromises()
    expect(usePlayerStore().recentlyPlayed.map((entry) => entry.id)).toEqual(['second-song'])
  })
})

describe('volume button', () => {
  it('returns the loudness that was before the silence after the mini player', async () => {
    vi.mocked(PlayerService.GetState).mockResolvedValue(new PlayerState({ revision: 1, volume: 8, repeat: RepeatMode.RepeatOff }))
    const before = await openMainWindow(first)
    await usePlayerStore().toggleMute()
    expect(PlayerService.SetVolume).toHaveBeenLastCalledWith(0)
    await useWindowSwitch().openMini()
    const saved = vi.mocked(WindowService.ShowMini).mock.calls[0]![0]

    before.unmount()
    setActivePinia(createPinia())
    vi.mocked(WindowService.TakeView).mockResolvedValueOnce(saved)
    vi.mocked(PlayerService.GetState).mockResolvedValue(new PlayerState({ revision: 2, volume: 0, repeat: RepeatMode.RepeatOff }))
    await openMainWindow(first)
    await usePlayerStore().toggleMute()
    expect(PlayerService.SetVolume).toHaveBeenLastCalledWith(8)
  })

  it('returns the loudness that was before the slider was pulled to zero', async () => {
    vi.mocked(PlayerService.GetState).mockResolvedValue(new PlayerState({ revision: 1, volume: 40, repeat: RepeatMode.RepeatOff }))
    await openMainWindow(first)
    const player = usePlayerStore()
    for (const position of [30, 18, 7, 1, 0]) player.setVolume(position)
    await player.commitVolume(0)
    await player.toggleMute()
    expect(PlayerService.SetVolume).toHaveBeenLastCalledWith(40)
  })
})
