import * as LibraryService from '~/bindings/spotygo/internal/service/libraryservice'
import type { Playlist } from '~/bindings/spotygo/internal/domain/models'
import type { Genre } from '~/utils/genres'

const GENRE_PLAYLISTS = 30

export function useGenrePlaylists() {
  const run = useCommand()
  const activeGenre = shallowRef<Genre | null>(null)
  const genrePlaylists = shallowRef<Playlist[]>([])
  const loadingGenre = ref(false)
  const loaded = new Map<string, Playlist[]>()

  async function showGenre(genre: Genre | null) {
    const known = genre && loaded.get(genre.id)
    activeGenre.value = genre
    genrePlaylists.value = known ?? []
    loadingGenre.value = Boolean(genre && !known)
    if (!genre || known) return
    await run(async () => {
      const playlists = await LibraryService.SearchPlaylists(genre.query, GENRE_PLAYLISTS)
      loaded.set(genre.id, playlists)
      if (activeGenre.value === genre) genrePlaylists.value = playlists
    }, 'toast.loadPlaylistsFailed')
    if (activeGenre.value === genre) loadingGenre.value = false
  }

  function forgetGenres() {
    loaded.clear()
    void showGenre(null)
  }

  return { activeGenre, genrePlaylists, loadingGenre, showGenre, forgetGenres }
}
