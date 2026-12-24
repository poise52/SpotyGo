import * as LibraryService from '~/bindings/spotygo/internal/service/libraryservice'
import type { Album, Artist, Playlist } from '~/bindings/spotygo/internal/domain/models'
import type { MessageKey } from '~/locales/en'

export interface LibrarySnapshot {
  playlists: Playlist[] | null
  albums: Album[] | null
  artists: Artist[] | null
}

const PAGE_SIZE = 50

function usePagedList<T>(fetchPage: (offset: number, limit: number) => Promise<T[]>, failureKey: MessageKey) {
  const run = useCommand()
  const items = ref<T[]>([]) as Ref<T[]>
  const loading = ref(false)
  let complete = false
  let requestSeq = 0

  function reset() {
    requestSeq += 1
    items.value = []
    loading.value = false
    complete = false
  }

  function save(): T[] | null {
    return complete ? items.value : null
  }

  function restore(saved: T[] | null) {
    if (!saved) return
    items.value = saved
    complete = true
  }

  async function load() {
    if (complete) return
    const seq = ++requestSeq
    loading.value = true
    await run(async () => {
      let loaded: T[] = []
      let page: T[]
      do {
        page = await fetchPage(loaded.length, PAGE_SIZE)
        if (seq !== requestSeq) return
        loaded = [...loaded, ...page]
        if (loaded.length > items.value.length || page.length < PAGE_SIZE) items.value = loaded
      } while (page.length >= PAGE_SIZE)
      complete = true
    }, failureKey)
    if (seq === requestSeq) loading.value = false
  }

  return { items, loading, load, save, restore, reset }
}

export function useSavedLibrary() {
  const playlists = usePagedList<Playlist>(LibraryService.GetPlaylists, 'toast.loadPlaylistsFailed')
  const albums = usePagedList<Album>(LibraryService.GetLibraryAlbums, 'toast.loadAlbumsFailed')
  const artists = usePagedList<Artist>(LibraryService.GetLibraryArtists, 'toast.loadArtistsFailed')
  const lists = [playlists, albums, artists]

  const loadingLibrary = computed(() => lists.some((list) => list.loading.value))
  const editablePlaylists = computed(() => playlists.items.value.filter((playlist) => playlist.canEdit))

  async function loadLibrary() {
    await Promise.all(lists.map((list) => list.load()))
  }

  function saveLibrary(): LibrarySnapshot {
    return { playlists: playlists.save(), albums: albums.save(), artists: artists.save() }
  }

  function restoreLibrary(snapshot: LibrarySnapshot) {
    playlists.restore(snapshot.playlists)
    albums.restore(snapshot.albums)
    artists.restore(snapshot.artists)
  }

  function resetLibrary() {
    lists.forEach((list) => list.reset())
  }

  function changeTrackCount(playlistUri: string, delta: number) {
    const target = playlists.items.value.find((playlist) => playlist.uri === playlistUri)
    if (target) target.trackCount = Math.max(0, target.trackCount + delta)
  }

  return {
    playlists: playlists.items,
    albums: albums.items,
    artists: artists.items,
    loadingPlaylists: playlists.loading,
    loadingAlbums: albums.loading,
    loadingArtists: artists.loading,
    loadingLibrary,
    editablePlaylists,
    loadLibrary,
    saveLibrary,
    restoreLibrary,
    resetLibrary,
    changeTrackCount,
  }
}
