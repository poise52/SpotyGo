import { flushPromises, mount } from '@vue/test-utils'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import type { Playlist } from '~/bindings/spotygo/internal/domain/models'
import * as LibraryService from '~/bindings/spotygo/internal/service/libraryservice'
import * as PlayerService from '~/bindings/spotygo/internal/service/playerservice'
import TrackList from '~/components/tracks/TrackList.vue'
import { translate } from '~/composables/useI18n'
import { useLibraryStore } from '~/stores/library'
import { track, trackPage } from '~~/tests/backend'

vi.mock('~/bindings/spotygo/internal/service/libraryservice')
vi.mock('~/bindings/spotygo/internal/service/playerservice')

const playlist: Playlist = { id: 'p', uri: 'spotify:playlist:p', name: 'Mix', trackCount: 60, canEdit: true }

describe('TrackList', () => {
  beforeEach(() => {
    vi.mocked(LibraryService.GetLikedStates).mockResolvedValue({})
    vi.spyOn(Element.prototype, 'clientHeight', 'get').mockReturnValue(560)
    vi.spyOn(Element.prototype, 'clientWidth', 'get').mockReturnValue(800)
  })

  it('does not start a track when its buttons are clicked twice', async () => {
    vi.mocked(LibraryService.GetPlaylistTracks).mockResolvedValue(trackPage([track('a')], 1, 0, 50))
    const wrapper = mount(TrackList, { attachTo: document.body })
    await useLibraryStore().openPlaylist(playlist)
    await flushPromises()
    const add = wrapper.get(`[aria-label="${translate('en', 'tracklist.addToQueue')}"]`)
    await add.trigger('click')
    await add.trigger('click')
    await add.trigger('dblclick')
    expect(PlayerService.AddToQueue).toHaveBeenCalledTimes(2)
    expect(PlayerService.PlayContext).not.toHaveBeenCalled()
  })

  it('shows the songs that follow a page of local files', async () => {
    const songs = Array.from({ length: 10 }, (_, index) => track(String(index)))
    vi.mocked(LibraryService.GetPlaylistTracks).mockImplementation((async (_: string, offset: number, limit: number) =>
      trackPage(offset < 50 ? [] : songs, 60, offset, limit)) as never)
    const wrapper = mount(TrackList, { attachTo: document.body })
    await useLibraryStore().openPlaylist(playlist)
    await flushPromises()
    expect(wrapper.text()).toContain('60 tracks')
    expect(wrapper.text()).not.toContain(translate('en', 'tracklist.empty'))
    expect(wrapper.text()).toContain('Track 0')
  })

  it('shows every liked song after some of them are unliked', async () => {
    let liked = Array.from({ length: 80 }, (_, index) => track(String(index)))
    vi.mocked(LibraryService.GetLikedTracks).mockImplementation((async (offset: number, limit: number) =>
      trackPage(liked.slice(offset, offset + limit), liked.length, offset, limit)) as never)
    vi.mocked(LibraryService.SetLiked).mockImplementation((async (uri: string, next: boolean) => {
      if (!next) liked = liked.filter((entry) => entry.uri !== uri)
    }) as never)
    const library = useLibraryStore()
    await library.openLiked()
    for (const id of ['1', '3', '5']) await library.toggleLike(`spotify:track:${id}`)
    await library.loadMoreTracks()
    const shown = library.tracks.map((entry) => entry.uri)
    expect(liked.map((entry) => entry.uri).filter((uri) => !shown.includes(uri))).toEqual([])
  })
})
