import * as LibraryService from '~/bindings/spotygo/internal/service/libraryservice'
import type { Playlist } from '~/bindings/spotygo/internal/domain/models'

export function useFeaturedPlaylists() {
  const run = useCommand()
  const latest = useLatest()
  const featuredPlaylists = shallowRef<Playlist[]>([])

  async function loadFeatured() {
    const isLatest = latest.claim()
    await run(async () => {
      const playlists = await LibraryService.GetFeaturedPlaylists()
      if (isLatest()) featuredPlaylists.value = playlists
    }, 'toast.loadPlaylistsFailed')
  }

  function forgetFeatured() {
    latest.cancel()
    featuredPlaylists.value = []
  }

  return { featuredPlaylists, loadFeatured, forgetFeatured }
}
