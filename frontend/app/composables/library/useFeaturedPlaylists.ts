import * as LibraryService from '~/bindings/spotygo/internal/service/libraryservice'
import type { Playlist } from '~/bindings/spotygo/internal/domain/models'

export function useFeaturedPlaylists() {
  const run = useCommand()
  const featuredPlaylists = shallowRef<Playlist[]>([])

  async function loadFeatured() {
    await run(async () => {
      featuredPlaylists.value = await LibraryService.GetFeaturedPlaylists()
    }, 'toast.loadPlaylistsFailed')
  }

  return { featuredPlaylists, loadFeatured }
}
