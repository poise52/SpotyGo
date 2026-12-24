import { flushPromises, mount } from '@vue/test-utils'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import type { Playlist, TrackPage } from '~/bindings/spotygo/internal/domain/models'
import * as LibraryService from '~/bindings/spotygo/internal/service/libraryservice'
import TrackList from '~/components/tracks/TrackList.vue'
import { useLibraryStore } from '~/stores/library'
import { deferred, track, trackPage } from '~~/tests/backend'

vi.mock('~/bindings/spotygo/internal/service/libraryservice')
vi.mock('~/bindings/spotygo/internal/service/playerservice')

const playlist: Playlist = { id: 'p', uri: 'spotify:playlist:p', name: 'Mix', owner: 'Me', trackCount: 58, canEdit: true }

describe('TrackList header', () => {
  beforeEach(() => {
    vi.mocked(LibraryService.GetLikedStates).mockResolvedValue({})
  })

  it.each([
    ['playlist', () => useLibraryStore().openPlaylist(playlist), LibraryService.GetPlaylistTracks, '58 tracks'],
    ['liked', () => useLibraryStore().openLiked(), LibraryService.GetLikedTracks, ''],
  ] as const)('never says "0 tracks" while the %s list is loading', async (_, open, request, promised) => {
    const slow = deferred<TrackPage>()
    vi.mocked(request).mockReturnValue(slow.promise as never)
    const opening = open()
    const wrapper = mount(TrackList)
    expect(wrapper.text()).not.toContain('0 tracks')
    expect(wrapper.text()).toContain(promised)

    slow.resolve(trackPage([track('a')], 61, 0, 50))
    await opening
    await flushPromises()
    expect(wrapper.text()).toContain('61 tracks')
  })

  it('says how many tracks an empty playlist has', async () => {
    vi.mocked(LibraryService.GetPlaylistTracks).mockResolvedValue(trackPage([], 0, 0, 50))
    await useLibraryStore().openPlaylist({ ...playlist, trackCount: 0 })
    expect(mount(TrackList).text()).toContain('0 tracks')
  })
})
