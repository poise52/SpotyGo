import { flushPromises, mount } from '@vue/test-utils'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { type Artist, SearchResult } from '~/bindings/spotygo/internal/domain/models'
import * as LibraryService from '~/bindings/spotygo/internal/service/libraryservice'
import * as PlayerService from '~/bindings/spotygo/internal/service/playerservice'
import SearchView from '~/components/search/SearchView.vue'
import { translate } from '~/composables/useI18n'
import { useLibraryStore } from '~/stores/library'
import { track, trackPage } from '~~/tests/backend'

vi.mock('~/bindings/spotygo/internal/service/libraryservice')
vi.mock('~/bindings/spotygo/internal/service/playerservice')

const queen: Artist = { id: 'q', uri: 'spotify:artist:q', name: 'Queen' }

function found(name: string) {
  return new SearchResult({ tracks: [track(name, { name })], albums: [], artists: [], playlists: [] })
}

beforeEach(() => {
  vi.useFakeTimers()
  vi.mocked(LibraryService.GetLikedStates).mockResolvedValue({})
  vi.mocked(LibraryService.GetArtist).mockResolvedValue(queen)
  vi.mocked(LibraryService.GetArtistAlbums).mockResolvedValue([])
  vi.mocked(LibraryService.GetArtistTracks).mockResolvedValue(trackPage([], 0, 0, 50))
  vi.mocked(LibraryService.Search).mockImplementation((async (query: string) => found(query)) as never)
})

describe('SearchView', () => {
  async function typeAndWait(input: { element: Element; setValue: (value: string) => Promise<void> }, text: string) {
    await input.setValue(text)
    await vi.advanceTimersByTimeAsync(300)
    await flushPromises()
  }

  it('does not eat the space the user has just typed', async () => {
    const wrapper = mount(SearchView)
    const input = wrapper.get('input')
    await typeAndWait(input, 'pink ')
    expect(LibraryService.Search).toHaveBeenCalledOnce()
    expect((input.element as HTMLInputElement).value).toBe('pink ')
  })

  it('returns back to the search that was on the screen', async () => {
    const library = useLibraryStore()
    await library.openSearch('abba')
    const wrapper = mount(SearchView)
    await typeAndWait(wrapper.get('input'), 'queen')
    expect(wrapper.text()).toContain('queen')

    await library.openArtist(queen)
    library.goBack()
    await flushPromises()
    expect(library.activeView).toBe('search')
    expect(library.searchQuery).toBe('queen')
  })

  it('does not start the track when its heart is clicked twice', async () => {
    const library = useLibraryStore()
    await library.openSearch('abba')
    const heart = mount(SearchView).get(`[aria-label="${translate('en', 'tracklist.like')}"]`)
    await heart.trigger('click')
    await heart.trigger('click')
    await heart.trigger('dblclick')
    expect(PlayerService.PlayTracks).not.toHaveBeenCalled()
  })
})
