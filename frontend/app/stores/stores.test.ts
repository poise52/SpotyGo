import { flushPromises } from '@vue/test-utils'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { toast } from 'vue-sonner'
import {
  type Album, AppSettings, type Artist, AuthStatus, PlaybackStatus, PlayerState, type Playlist, SearchResult, SoloistInfo, SoloistStatus, type TrackPage,
} from '~/bindings/spotygo/internal/domain/models'
import * as AuthService from '~/bindings/spotygo/internal/service/authservice'
import * as LibraryService from '~/bindings/spotygo/internal/service/libraryservice'
import * as PlayerService from '~/bindings/spotygo/internal/service/playerservice'
import * as SettingsService from '~/bindings/spotygo/internal/service/settingsservice'
import * as SystemService from '~/bindings/spotygo/internal/service/systemservice'
import * as WindowService from '~/bindings/spotygo/internal/service/windowservice'
import { useWindowSwitch } from '~/composables/useWindowSwitch'
import { useAuthStore } from '~/stores/auth'
import { useLibraryStore } from '~/stores/library'
import { usePlayerStore } from '~/stores/player'
import { useSettingsStore } from '~/stores/settings'
import { deferred, track, trackPage } from '~~/tests/backend'

vi.mock('~/bindings/spotygo/internal/service/authservice')
vi.mock('~/bindings/spotygo/internal/service/libraryservice')
vi.mock('~/bindings/spotygo/internal/service/playerservice')
vi.mock('~/bindings/spotygo/internal/service/settingsservice')
vi.mock('~/bindings/spotygo/internal/service/systemservice')
vi.mock('~/bindings/spotygo/internal/service/windowservice')

const playlist: Playlist = { id: 'p', uri: 'spotify:playlist:p', name: 'Playlist', trackCount: 7, canEdit: true }
const album: Album = { id: 'a', uri: 'spotify:album:a', name: 'Album' }
const artist: Artist = { id: 'x', uri: 'spotify:artist:x', name: 'Artist', imageUrl: 'small' }

type Pending<T> = ReturnType<typeof deferred<T>>

function answerWith<T>(pending: Pending<T>) {
  return pending.promise as never
}

beforeEach(() => {
  vi.mocked(LibraryService.GetLikedStates).mockResolvedValue({})
  vi.mocked(LibraryService.GetPlaylistTracks).mockResolvedValue(trackPage([track('one')], 1, 0, 50))
  vi.mocked(LibraryService.GetAlbumTracks).mockResolvedValue(trackPage([track('two')], 1, 0, 50))
  vi.mocked(LibraryService.GetArtistTracks).mockResolvedValue(trackPage([track('three')], 1, 0, 50))
  vi.mocked(LibraryService.GetLikedTracks).mockResolvedValue(trackPage([track('four')], 1, 0, 50))
  vi.mocked(LibraryService.GetArtist).mockResolvedValue({ ...artist, imageUrl: 'full' })
  vi.mocked(LibraryService.GetArtistAlbums).mockResolvedValue([album])
  vi.mocked(SettingsService.GetSettings).mockResolvedValue(new AppSettings({ language: 'en' }))
  vi.mocked(SettingsService.GetSoloistInfo).mockResolvedValue(new SoloistInfo({ status: SoloistStatus.SoloistReady }))
  vi.mocked(SettingsService.SaveSettings).mockImplementation((async (settings: AppSettings) => settings) as never)
})

describe('player store', () => {
  it('never returns to an older state', () => {
    const player = usePlayerStore()
    const state = (revision: number, id: string) => new PlayerState({ revision, track: track(id), status: PlaybackStatus.StatusPlaying })
    player.applyState(state(5, 'new'))
    player.applyState(state(4, 'old'))
    expect(player.currentTrack?.id).toBe('new')
    player.applyState(state(5, 'same'))
    expect(player.currentTrack?.id).toBe('same')
    expect(player.isCurrentTrack('spotify:track:same')).toBe(true)
    expect(player.isCurrentTrack('')).toBe(false)
  })

  it('keeps the event that came before the first answer', async () => {
    const slow = deferred<PlayerState>()
    vi.mocked(PlayerService.GetState).mockReturnValue(answerWith(slow))
    const player = usePlayerStore()
    const starting = player.init()
    player.applyState(new PlayerState({ revision: 9, track: track('live') }))
    slow.resolve(new PlayerState({ revision: 3, track: track('stale') }))
    await starting
    expect(player.currentTrack?.id).toBe('live')
  })
})

describe('auth store', () => {
  const signedIn = new AuthStatus({ authenticated: true, username: 'me', displayName: 'Me' })

  it('greets once and warns when the session ends by itself', async () => {
    const auth = useAuthStore()
    auth.setStatus(signedIn)
    auth.setStatus(signedIn)
    await flushPromises()
    expect(toast.success).toHaveBeenCalledOnce()
    auth.setStatus(new AuthStatus())
    expect(toast.error).toHaveBeenCalledOnce()
  })

  it('does not take signing out for an expired session', async () => {
    const auth = useAuthStore()
    auth.setStatus(signedIn)
    vi.mocked(AuthService.Logout).mockImplementation((async () => auth.setStatus(new AuthStatus())) as never)
    await auth.logout()
    expect(toast.error).not.toHaveBeenCalled()
    expect(auth.isAuthenticated).toBe(false)
  })

  it('remembers the application number after a successful sign in', async () => {
    vi.mocked(AuthService.LoginPKCE).mockResolvedValue(signedIn)
    const auth = useAuthStore()
    await auth.loginPKCE('  client  ')
    await flushPromises()
    expect(AuthService.LoginPKCE).toHaveBeenCalledExactlyOnceWith('client')
    expect(useSettingsStore().settings.spotifyClientId).toBe('client')
    expect(auth.loading).toBe(false)
  })

  it('is silent about a cancelled sign in', async () => {
    const slow = deferred<AuthStatus>()
    const cancel = vi.fn(() => slow.reject(new Error('cancelled')))
    vi.mocked(AuthService.LoginPKCE).mockReturnValue(Object.assign(slow.promise, { cancel }) as never)
    const auth = useAuthStore()
    const login = auth.loginPKCE('client')
    expect(auth.loading).toBe(true)
    auth.cancelLogin()
    await login
    expect(cancel).toHaveBeenCalledOnce()
    expect(auth.loading).toBe(false)
    expect(toast.error).not.toHaveBeenCalled()
  })

  it.each([
    [{ displayName: ' Me ' }, 'Me'],
    [{ username: 'me' }, 'me'],
    [{ username: '31abcdefghijklmnopqrstuvwxyz' }, 'Spotify'],
    [{}, 'Spotify'],
  ])('names %o as %s', (status, name) => {
    const auth = useAuthStore()
    auth.setStatus(new AuthStatus(status))
    expect(auth.displayName).toBe(name)
  })
})

describe('settings store', () => {
  it.each([
    ['MacIntel', 'darwin'],
    ['Win32', 'windows'],
    ['Linux x86_64', 'linux'],
    ['Linux aarch64', 'linux'],
  ])('recognizes %s before the first answer', (platform, expected) => {
    vi.stubGlobal('navigator', { platform, userAgent: '', language: 'en' })
    expect(useSettingsStore().platform).toBe(expected)
  })

  it('trusts the application more than the browser', async () => {
    vi.stubGlobal('navigator', { platform: 'MacIntel', userAgent: '', language: 'en' })
    vi.mocked(SystemService.GetPlatform).mockResolvedValue('windows')
    const settings = useSettingsStore()
    await settings.load()
    await settings.loadPlatform()
    expect(settings.isWindows).toBe(true)
    expect(SystemService.GetPlatform).toHaveBeenCalledOnce()
  })

  it('keeps the old settings when saving fails', async () => {
    const settings = useSettingsStore()
    await settings.readSettings()
    vi.mocked(SettingsService.SaveSettings).mockRejectedValue(new Error('disk is full'))
    await expect(settings.save({ ...settings.settings, language: 'ru' })).resolves.toBe(false)
    expect(settings.settings.language).toBe('en')
    expect(settings.saving).toBe(false)
    expect(toast.error).toHaveBeenCalledOnce()
  })

  it('finds a device saved by its name', async () => {
    vi.mocked(SettingsService.GetSettings).mockResolvedValue(new AppSettings({ audioDevice: 'Speakers' }))
    vi.mocked(SettingsService.GetSoloistInfo).mockResolvedValue(new SoloistInfo({ audioDevices: [{ id: 'dev-1', name: 'Speakers' }] }))
    const settings = useSettingsStore()
    expect(settings.audioDeviceId).toBe('')
    await settings.load()
    expect(settings.audioDeviceId).toBe('dev-1')
  })
})

describe('library store', () => {
  it('shows only the last opened list', async () => {
    const slow = deferred<TrackPage>()
    vi.mocked(LibraryService.GetPlaylistTracks).mockReturnValue(answerWith(slow))
    const library = useLibraryStore()
    const left = library.openPlaylist(playlist)
    await library.openAlbum(album)
    slow.resolve(trackPage([track('late')], 1, 0, 50))
    await left
    expect(library.activeView).toBe('album')
    expect(library.activePlaylist).toBeNull()
    expect(library.tracks.map((entry) => entry.id)).toEqual(['two'])
  })

  it('is silent about a list that was left', async () => {
    const slow = deferred<TrackPage>()
    vi.mocked(LibraryService.GetPlaylistTracks).mockReturnValue(answerWith(slow))
    const library = useLibraryStore()
    const left = library.openPlaylist(playlist)
    library.openHome()
    slow.reject(new Error('returned 403'))
    await left
    expect(library.playlistRestricted).toBe(false)
    expect(toast.error).not.toHaveBeenCalled()
  })

  it.each([['returned 403: Forbidden', true], ['returned 404: Not found', true], ['returned 500: Oops', false]])(
    'answers "%s" to an opened playlist',
    async (reason, restricted) => {
      vi.mocked(LibraryService.GetPlaylistTracks).mockRejectedValue(new Error(reason))
      const library = useLibraryStore()
      await library.openPlaylist(playlist)
      expect(library.playlistRestricted).toBe(restricted)
      expect(library.totalTracks).toBe(restricted ? 7 : 0)
      expect(toast.error).toHaveBeenCalledTimes(restricted ? 0 : 1)
    },
  )

  it('completes the page of an artist', async () => {
    const library = useLibraryStore()
    await library.openArtist(artist)
    expect(library.activeArtist?.imageUrl).toBe('full')
    expect(library.artistAlbums).toEqual([album])
    expect(library.loadingArtistAlbums).toBe(false)
  })

  it('walks back through the opened pages', async () => {
    const library = useLibraryStore()
    library.openHome()
    await library.openPlaylist(playlist)
    await library.openLiked()
    library.goBack()
    await flushPromises()
    expect([library.activeView, library.activeContextUri]).toEqual(['playlist', playlist.uri])
    library.goBack()
    expect(library.activeView).toBe('home')
    library.goForward()
    await flushPromises()
    expect(library.tracks.map((entry) => entry.id)).toEqual(['one'])
  })

  it('marks the tracks of the liked list as liked', async () => {
    const library = useLibraryStore()
    await library.openLiked()
    expect(library.likedMap).toEqual({ 'spotify:track:four': true })
    expect(LibraryService.GetLikedStates).not.toHaveBeenCalled()
  })

  it('shows the answer to the last search', async () => {
    const slow = deferred<SearchResult>()
    vi.mocked(LibraryService.Search)
      .mockReturnValueOnce(answerWith(slow))
      .mockResolvedValueOnce(new SearchResult({ tracks: [track('second')] }))
    const library = useLibraryStore()
    const first = library.openSearch(' first ')
    await library.openSearch('second')
    slow.resolve(new SearchResult({ tracks: [track('first')] }))
    await first
    expect(library.searchResults?.tracks.map((entry) => entry.id)).toEqual(['second'])
    expect(library.searching).toBe(false)
  })

  it('keeps nothing of the previous search after a failure', async () => {
    vi.mocked(LibraryService.Search)
      .mockResolvedValueOnce(new SearchResult({ tracks: [track('first')] }))
      .mockRejectedValueOnce(new Error('offline'))
    const library = useLibraryStore()
    await library.openSearch('first')
    await library.openSearch('second')
    expect([library.searchResults, library.searchFailed]).toEqual([null, true])
    await library.openSearch('')
    expect(library.searchFailed).toBe(false)
  })

  it('remembers only the last text typed into the search', async () => {
    vi.mocked(LibraryService.Search).mockResolvedValue(new SearchResult())
    const library = useLibraryStore()
    library.openHome()
    for (const text of ['p', 'pink', 'pink ', 'pink floyd']) await library.refineSearch(text)
    expect(library.history.map((entry) => entry.query)).toEqual([undefined, 'pink floyd'])
    expect(vi.mocked(LibraryService.Search).mock.calls.map(([text]) => text)).toEqual(['p', 'pink', 'pink floyd'])
  })

  it('drops the likes asked by the previous user', async () => {
    const slow = deferred<Record<string, boolean>>()
    vi.mocked(LibraryService.GetLikedStates).mockReturnValueOnce(answerWith(slow))
    const library = useLibraryStore()
    const asked = library.checkUnknownLikes(['spotify:track:one'])
    library.reset()
    slow.resolve({ 'spotify:track:one': true })
    await asked
    expect(library.likedMap).toEqual({})
  })

  it('opens a playlist from its link', async () => {
    vi.mocked(LibraryService.GetPlaylist).mockResolvedValue(playlist)
    const found = await useLibraryStore().search('https://open.spotify.com/playlist/37i9dQZF1DXcBWIGoYBM5M?si=1')
    expect(found.playlists).toEqual([playlist])
    expect(LibraryService.Search).not.toHaveBeenCalled()
  })

  it('counts the removed copies of a track', async () => {
    vi.mocked(LibraryService.GetPlaylists).mockResolvedValue([{ ...playlist }])
    vi.mocked(LibraryService.GetLibraryAlbums).mockResolvedValue([])
    vi.mocked(LibraryService.GetLibraryArtists).mockResolvedValue([])
    vi.mocked(LibraryService.GetPlaylistTracks).mockResolvedValue(trackPage([track('one'), track('two'), track('one')], 7, 0, 50))
    const library = useLibraryStore()
    await library.loadLibrary()
    await library.openPlaylist(playlist)
    await library.removeTrackFromPlaylist(playlist.uri, 'spotify:track:one')
    expect(library.playlists[0]?.trackCount).toBe(5)
    expect(library.totalTracks).toBe(5)
    await library.addTrackToPlaylist(playlist.uri, 'spotify:track:one')
    expect(library.playlists[0]?.trackCount).toBe(6)
  })

  it('leaves nothing for the next user', async () => {
    const library = useLibraryStore()
    await library.openLiked()
    library.reset()
    expect(library.activeView).toBe('home')
    expect([library.tracks, library.playlists, library.history]).toEqual([[], [], []])
    expect(library.likedMap).toEqual({})
    expect(library.canGoBack).toBe(false)
  })
})

describe('window switch', () => {
  it('returns to the same page of the main window', async () => {
    const library = useLibraryStore()
    await library.openPlaylist(playlist)
    const { openMini, restoreView } = useWindowSwitch()
    await openMini()
    const saved = vi.mocked(WindowService.ShowMini).mock.calls[0]![0]

    library.reset()
    vi.mocked(WindowService.TakeView).mockResolvedValueOnce(saved).mockResolvedValueOnce('')
    await expect(restoreView()).resolves.toBe(true)
    await flushPromises()
    expect([library.activeView, library.activePlaylist?.uri]).toEqual(['playlist', playlist.uri])
    await expect(restoreView()).resolves.toBe(false)
  })
})
