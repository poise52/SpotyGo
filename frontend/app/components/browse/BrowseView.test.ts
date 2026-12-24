import { flushPromises, mount } from '@vue/test-utils'
import { describe, expect, it, vi } from 'vitest'
import { toast } from 'vue-sonner'
import type { Playlist } from '~/bindings/spotygo/internal/domain/models'
import * as LibraryService from '~/bindings/spotygo/internal/service/libraryservice'
import BrowseView from '~/components/browse/BrowseView.vue'
import { useLibraryStore } from '~/stores/library'
import { GENRES } from '~/utils/genres'
import { deferred } from '~~/tests/backend'

vi.mock('~/bindings/spotygo/internal/service/libraryservice')
vi.mock('~/bindings/spotygo/internal/service/playerservice')

function playlist(id: string): Playlist {
  return { id, uri: `spotify:playlist:${id}`, name: id, trackCount: 3, canEdit: false }
}

describe('genres', () => {
  it('have their own names, queries and numbers', () => {
    for (const field of ['id', 'label', 'query'] as const) {
      expect(new Set(GENRES.map((genre) => genre[field])).size, field).toBe(GENRES.length)
    }
  })
})

describe('BrowseView', () => {
  it('opens a genre and asks Spotify for it once', async () => {
    vi.mocked(LibraryService.SearchPlaylists).mockResolvedValue([playlist('first'), playlist('second')])
    const library = useLibraryStore()
    await library.openBrowse()
    const wrapper = mount(BrowseView)
    await wrapper.findAll('button').find((button) => button.text() === 'Jazz')!.trigger('click')
    await flushPromises()
    expect(wrapper.get('h1').text()).toBe('Jazz')
    expect(wrapper.text()).toContain('second')

    library.goBack()
    await flushPromises()
    expect(wrapper.get('h1').text()).toBe('Browse')
    library.goForward()
    await flushPromises()
    expect(wrapper.text()).toContain('first')
    expect(LibraryService.SearchPlaylists).toHaveBeenCalledOnce()
  })

  it('never shows the playlists of another genre', async () => {
    const slow = deferred<Playlist[]>()
    vi.mocked(LibraryService.SearchPlaylists)
      .mockReturnValueOnce(slow.promise as never)
      .mockResolvedValueOnce([playlist('rock')])
    const library = useLibraryStore()
    const left = library.openBrowse('jazz')
    await library.openBrowse('rock')
    slow.resolve([playlist('jazz')])
    await left
    expect(library.genrePlaylists.map((entry) => entry.id)).toEqual(['rock'])
    expect(library.loadingGenre).toBe(false)
  })

  it('asks again after a failure', async () => {
    vi.mocked(LibraryService.SearchPlaylists)
      .mockRejectedValueOnce(new Error('offline'))
      .mockResolvedValueOnce([playlist('later')])
    const library = useLibraryStore()
    await library.openBrowse('metal')
    expect(toast.error).toHaveBeenCalledOnce()
    expect(mount(BrowseView).text()).toContain('Spotify found no playlists here')
    await library.openBrowse('metal')
    expect(library.genrePlaylists.map((entry) => entry.id)).toEqual(['later'])
  })

  it('opens the list of genres for an unknown one', async () => {
    const library = useLibraryStore()
    await library.openBrowse('removed')
    expect(library.activeGenre).toBeNull()
    expect(LibraryService.SearchPlaylists).not.toHaveBeenCalled()
  })
})
