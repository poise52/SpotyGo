import { beforeEach, describe, expect, it, vi } from 'vitest'
import * as LibraryService from '~/bindings/spotygo/internal/service/libraryservice'
import type { Playlist } from '~/bindings/spotygo/internal/domain/models'
import { useSavedLibrary } from '~/composables/library/useSavedLibrary'
import { deferred } from '~~/tests/backend'

vi.mock('~/bindings/spotygo/internal/service/libraryservice')

function playlists(count: number, from = 0): Playlist[] {
  return Array.from({ length: count }, (_, index) => {
    const id = String(from + index)
    return { id, uri: `spotify:playlist:${id}`, name: id, trackCount: 3, canEdit: index % 2 === 0 }
  })
}

function answerPlaylists(all: Playlist[]) {
  vi.mocked(LibraryService.GetPlaylists).mockImplementation((async (offset: number, limit: number) =>
    all.slice(offset, offset + limit)) as unknown as typeof LibraryService.GetPlaylists)
}

describe('useSavedLibrary', () => {
  beforeEach(() => {
    vi.mocked(LibraryService.GetLibraryAlbums).mockResolvedValue([])
    vi.mocked(LibraryService.GetLibraryArtists).mockResolvedValue([])
  })

  it.each([0, 1, 49, 50, 51, 100, 120])('loads all %i playlists once', async (count) => {
    const all = playlists(count)
    answerPlaylists(all)
    const library = useSavedLibrary()
    await library.loadLibrary()
    expect(library.playlists.value).toEqual(all)
    expect(library.loadingLibrary.value).toBe(false)

    const requests = vi.mocked(LibraryService.GetPlaylists).mock.calls.length
    expect(requests).toBe(Math.floor(count / 50) + 1)
    await library.loadLibrary()
    expect(LibraryService.GetPlaylists).toHaveBeenCalledTimes(requests)
  })

  it('drops the answer that arrives after signing out', async () => {
    const slow = deferred<Playlist[]>()
    vi.mocked(LibraryService.GetPlaylists).mockReturnValue(slow.promise as ReturnType<typeof LibraryService.GetPlaylists>)
    const library = useSavedLibrary()
    const loading = library.loadLibrary()
    library.resetLibrary()
    slow.resolve(playlists(3))
    await loading
    expect(library.playlists.value).toEqual([])
    expect(library.loadingLibrary.value).toBe(false)
  })

  it('can be loaded again after a failure', async () => {
    vi.mocked(LibraryService.GetPlaylists).mockRejectedValueOnce(new Error('offline'))
    const library = useSavedLibrary()
    await library.loadLibrary()
    expect(library.saveLibrary().playlists).toBeNull()

    answerPlaylists(playlists(2))
    await library.loadLibrary()
    expect(library.playlists.value).toHaveLength(2)
  })

  it('moves to another window without new requests', async () => {
    answerPlaylists(playlists(2))
    const source = useSavedLibrary()
    await source.loadLibrary()
    const snapshot = JSON.parse(JSON.stringify(source.saveLibrary()))
    vi.mocked(LibraryService.GetPlaylists).mockClear()

    const target = useSavedLibrary()
    target.restoreLibrary(snapshot)
    await target.loadLibrary()
    expect(target.playlists.value).toEqual(source.playlists.value)
    expect(target.editablePlaylists.value.map((playlist) => playlist.id)).toEqual(['0'])
    expect(LibraryService.GetPlaylists).not.toHaveBeenCalled()
  })

  it('never shows a negative number of tracks', async () => {
    answerPlaylists(playlists(1))
    const library = useSavedLibrary()
    await library.loadLibrary()
    library.changeTrackCount('spotify:playlist:0', 2)
    expect(library.playlists.value[0]?.trackCount).toBe(5)
    library.changeTrackCount('spotify:playlist:0', -9)
    library.changeTrackCount('spotify:playlist:missing', 1)
    expect(library.playlists.value[0]?.trackCount).toBe(0)
  })
})
