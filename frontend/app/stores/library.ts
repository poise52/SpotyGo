import { defineStore } from 'pinia'
import { toast } from 'vue-sonner'
import * as LibraryService from '~/bindings/spotygo/internal/service/libraryservice'
import type { Album, Artist, Playlist, SearchResult, Track } from '~/bindings/spotygo/internal/domain/models'

export type LibraryView = 'home' | 'liked' | 'playlist' | 'album' | 'artist' | 'search' | 'radio'
export type SidebarFilter = 'all' | 'playlists' | 'albums' | 'artists'

export interface HistoryEntry {
  view: LibraryView
  playlist?: Playlist
  album?: Album
  artist?: Artist
  track?: Track
  query?: string
}

const MAX_HISTORY_ENTRIES = 50

function isSameEntry(a: HistoryEntry, b: HistoryEntry): boolean {
  if (a.view !== b.view) return false
  if (a.view === 'home' || a.view === 'liked') return true
  if (a.view === 'playlist') return a.playlist?.uri === b.playlist?.uri
  if (a.view === 'album') return a.album?.uri === b.album?.uri
  if (a.view === 'artist') return a.artist?.uri === b.artist?.uri
  if (a.view === 'radio') return a.track?.uri === b.track?.uri
  return (a.query ?? '') === (b.query ?? '')
}

function trackRadioContextUri(track: Track): string {
  const id = track.id || track.uri.split(':')[2] || ''
  return id ? `spotify:station:track:${id}` : ''
}

export const useLibraryStore = defineStore('library', () => {
  const { t } = useI18n()
  const playlists = ref<Playlist[]>([])
  const albums = ref<Album[]>([])
  const artists = ref<Artist[]>([])
  const sidebarFilter = ref<SidebarFilter>('all')

  const history = ref<HistoryEntry[]>([])
  const historyIndex = ref(-1)

  const activeView = ref<LibraryView>('home')
  const activePlaylist = ref<Playlist | null>(null)
  const activeAlbum = ref<Album | null>(null)
  const activeArtist = ref<Artist | null>(null)
  const radioSeedTrack = ref<Track | null>(null)
  const activeContextUri = ref('')

  const tracks = ref<Track[]>([])
  const totalTracks = ref(0)
  const artistAlbums = ref<Album[]>([])
  const playlistRestricted = ref(false)

  const loadingPlaylists = ref(false)
  const loadingAlbums = ref(false)
  const loadingArtists = ref(false)
  const loadingTracks = ref(false)
  const loadingArtistAlbums = ref(false)

  const searchQuery = ref('')
  const searchResults = ref<SearchResult | null>(null)
  const searching = ref(false)

  const likedMap = ref<Record<string, boolean>>({})

  let trackRequestSeq = 0
  let searchRequestSeq = 0

  const loadingLibrary = computed(
    () => loadingPlaylists.value || loadingAlbums.value || loadingArtists.value,
  )
  const editablePlaylists = computed(() => playlists.value.filter((p) => p.canEdit))
  const canGoBack = computed(() => historyIndex.value > 0)
  const canGoForward = computed(
    () => historyIndex.value >= 0 && historyIndex.value < history.value.length - 1,
  )

  function pushHistory(entry: HistoryEntry) {
    const current = historyIndex.value >= 0 ? history.value[historyIndex.value] : undefined
    if (current && isSameEntry(current, entry)) return
    const next = history.value.slice(0, historyIndex.value + 1)
    next.push(entry)
    if (next.length > MAX_HISTORY_ENTRIES) {
      history.value = next.slice(next.length - MAX_HISTORY_ENTRIES)
      historyIndex.value = history.value.length - 1
      return
    }
    history.value = next
    historyIndex.value = next.length - 1
  }

  function applyEntry(entry: HistoryEntry) {
    if (entry.view === 'home') {
      openHome(false)
      return
    }
    if (entry.view === 'liked') {
      void openLiked(false)
      return
    }
    if (entry.view === 'playlist' && entry.playlist) {
      void openPlaylist(entry.playlist, false)
      return
    }
    if (entry.view === 'album' && entry.album) {
      void openAlbum(entry.album, false)
      return
    }
    if (entry.view === 'artist' && entry.artist) {
      void openArtist(entry.artist, false)
      return
    }
    if (entry.view === 'radio' && entry.track) {
      void openTrackRadio(entry.track, false)
      return
    }
    if (entry.view === 'search') {
      void openSearch(entry.query ?? '', false)
    }
  }

  function goBack() {
    if (!canGoBack.value) return
    historyIndex.value -= 1
    const entry = history.value[historyIndex.value]
    if (entry) applyEntry(entry)
  }

  function goForward() {
    if (!canGoForward.value) return
    historyIndex.value += 1
    const entry = history.value[historyIndex.value]
    if (entry) applyEntry(entry)
  }

  async function loadPlaylists() {
    loadingPlaylists.value = true
    try {
      playlists.value = await LibraryService.GetPlaylists(0, 50)
    } catch (err) {
      toast.error(t('toast.loadPlaylistsFailed', { err: String(err) }))
    } finally {
      loadingPlaylists.value = false
    }
  }

  async function loadAlbums() {
    loadingAlbums.value = true
    try {
      albums.value = await LibraryService.GetLibraryAlbums(0, 50)
    } catch (err) {
      toast.error(t('toast.loadAlbumsFailed', { err: String(err) }))
    } finally {
      loadingAlbums.value = false
    }
  }

  async function loadArtists() {
    loadingArtists.value = true
    try {
      artists.value = await LibraryService.GetLibraryArtists(0, 50)
    } catch (err) {
      toast.error(t('toast.loadArtistsFailed', { err: String(err) }))
    } finally {
      loadingArtists.value = false
    }
  }

  async function loadLibrary() {
    await Promise.all([loadPlaylists(), loadAlbums(), loadArtists()])
  }

  async function checkLiked(uris: string[]) {
    const unique = Array.from(new Set(uris.filter((u) => Boolean(u))))
    if (unique.length === 0) return
    try {
      const states = await LibraryService.GetLikedStates(unique)
      const merged: Record<string, boolean> = { ...likedMap.value }
      for (const [uri, liked] of Object.entries(states)) {
        if (typeof liked === 'boolean') {
          merged[uri] = liked
        }
      }
      likedMap.value = merged
    } catch {
      return
    }
  }

  async function toggleLike(uri: string) {
    if (!uri) return
    const prev = Boolean(likedMap.value[uri])
    const next = !prev
    likedMap.value = { ...likedMap.value, [uri]: next }
    try {
      await LibraryService.SetLiked(uri, next)
      toast.success(next ? t('toast.likedAdded') : t('toast.likedRemoved'))
    } catch (err) {
      likedMap.value = { ...likedMap.value, [uri]: prev }
      toast.error(t('toast.likedUpdateFailed', { err: String(err) }))
    }
  }

  function updatePlaylistTrackCount(playlistUri: string, delta: number) {
    const idx = playlists.value.findIndex((p) => p.uri === playlistUri)
    if (idx === -1) return
    const target = playlists.value[idx]
    if (!target) return
    target.trackCount = Math.max(0, target.trackCount + delta)
  }

  async function addTrackToPlaylist(playlistUri: string, trackUri: string) {
    if (!playlistUri || !trackUri) return
    try {
      await LibraryService.AddTrackToPlaylist(playlistUri, trackUri)
      updatePlaylistTrackCount(playlistUri, 1)
      toast.success(t('toast.playlistTrackAdded'))
    } catch (err) {
      toast.error(t('toast.playlistTrackAddFailed', { err: String(err) }))
    }
  }

  async function removeTrackFromPlaylist(playlistUri: string, trackUri: string) {
    if (!playlistUri || !trackUri) return
    try {
      await LibraryService.RemoveTrackFromPlaylist(playlistUri, trackUri)
      updatePlaylistTrackCount(playlistUri, -1)
      if (activeView.value === 'playlist' && activePlaylist.value?.uri === playlistUri) {
        const idx = tracks.value.findIndex((t) => t.uri === trackUri)
        if (idx !== -1) {
          tracks.value = tracks.value.filter((_, i) => i !== idx)
          totalTracks.value = Math.max(0, totalTracks.value - 1)
        }
      }
      toast.success(t('toast.playlistTrackRemoved'))
    } catch (err) {
      toast.error(t('toast.playlistTrackRemoveFailed', { err: String(err) }))
    }
  }

  function clearActiveEntities() {
    activePlaylist.value = null
    activeAlbum.value = null
    activeArtist.value = null
    artistAlbums.value = []
    loadingArtistAlbums.value = false
    playlistRestricted.value = false
    radioSeedTrack.value = null
    activeContextUri.value = ''
  }

  function openHome(recordHistory = true) {
    trackRequestSeq += 1
    searchRequestSeq += 1
    loadingTracks.value = false
    searching.value = false
    activeView.value = 'home'
    clearActiveEntities()
    if (recordHistory) pushHistory({ view: 'home' })
  }

  async function openLiked(recordHistory = true) {
    const seq = ++trackRequestSeq
    searchRequestSeq += 1
    searching.value = false
    activeView.value = 'liked'
    clearActiveEntities()
    if (recordHistory) pushHistory({ view: 'liked' })
    loadingTracks.value = true
    try {
      const page = await LibraryService.GetLikedTracks(0, 100)
      if (seq !== trackRequestSeq) return
      tracks.value = page.items
      totalTracks.value = page.total
      const merged: Record<string, boolean> = { ...likedMap.value }
      for (const track of page.items) {
        if (track.uri) merged[track.uri] = true
      }
      likedMap.value = merged
    } catch (err) {
      if (seq === trackRequestSeq) {
        toast.error(t('toast.loadLikedFailed', { err: String(err) }))
      }
    } finally {
      if (seq === trackRequestSeq) {
        loadingTracks.value = false
      }
    }
  }

  async function openPlaylist(playlist: Playlist, recordHistory = true) {
    const seq = ++trackRequestSeq
    searchRequestSeq += 1
    searching.value = false
    activeView.value = 'playlist'
    clearActiveEntities()
    activePlaylist.value = playlist
    activeContextUri.value = playlist.uri
    playlistRestricted.value = false
    if (recordHistory) pushHistory({ view: 'playlist', playlist })
    loadingTracks.value = true
    try {
      const page = await LibraryService.GetPlaylistTracks(playlist.uri, 0, 100)
      if (seq !== trackRequestSeq) return
      tracks.value = page.items
      totalTracks.value = page.total
      void checkLiked(page.items.map((t) => t.uri))
    } catch (err) {
      if (seq === trackRequestSeq) {
        if (String(err).includes('403')) {
          playlistRestricted.value = true
          tracks.value = []
          totalTracks.value = playlist.trackCount
          toast.info(t('toast.playlistRestricted'))
        } else {
          toast.error(t('toast.loadPlaylistTracksFailed', { err: String(err) }))
        }
      }
    } finally {
      if (seq === trackRequestSeq) {
        loadingTracks.value = false
      }
    }
  }

  async function openAlbum(album: Album, recordHistory = true) {
    const seq = ++trackRequestSeq
    searchRequestSeq += 1
    searching.value = false
    activeView.value = 'album'
    clearActiveEntities()
    activeAlbum.value = album
    activeContextUri.value = album.uri
    if (recordHistory) pushHistory({ view: 'album', album })
    loadingTracks.value = true
    try {
      const page = await LibraryService.GetAlbumTracks(album.uri, 0, 100)
      if (seq !== trackRequestSeq) return
      tracks.value = page.items
      totalTracks.value = page.total
      void checkLiked(page.items.map((t) => t.uri))
    } catch (err) {
      if (seq === trackRequestSeq) {
        toast.error(t('toast.loadAlbumTracksFailed', { err: String(err) }))
      }
    } finally {
      if (seq === trackRequestSeq) {
        loadingTracks.value = false
      }
    }
  }

  async function openArtist(artist: Artist, recordHistory = true) {
    const seq = ++trackRequestSeq
    searchRequestSeq += 1
    searching.value = false
    activeView.value = 'artist'
    clearActiveEntities()
    activeArtist.value = artist
    activeContextUri.value = artist.uri
    if (recordHistory) pushHistory({ view: 'artist', artist })
    loadingTracks.value = true
    loadingArtistAlbums.value = true
    try {
      const [artistResult, tracksResult, albumsResult] = await Promise.allSettled([
        LibraryService.GetArtist(artist.uri),
        LibraryService.GetArtistTracks(artist.uri, 0, 50),
        LibraryService.GetArtistAlbums(artist.uri, 10),
      ])
      if (seq !== trackRequestSeq) return
      if (artistResult.status === 'fulfilled' && artistResult.value?.uri) {
        const full = artistResult.value
        activeArtist.value = {
          ...artist,
          ...full,
          name: full.name || artist.name,
          imageUrl: full.imageUrl || artist.imageUrl,
        }
      }
      if (albumsResult.status === 'fulfilled') {
        artistAlbums.value = albumsResult.value
      } else {
        artistAlbums.value = []
      }
      if (tracksResult.status === 'fulfilled') {
        tracks.value = tracksResult.value.items
        totalTracks.value = tracksResult.value.total
        void checkLiked(tracksResult.value.items.map((t) => t.uri))
      } else {
        toast.error(t('toast.loadArtistTracksFailed', { err: String(tracksResult.reason) }))
      }
    } finally {
      if (seq === trackRequestSeq) {
        loadingTracks.value = false
        loadingArtistAlbums.value = false
      }
    }
  }

  async function openTrackRadio(track: Track, recordHistory = true) {
    const seq = ++trackRequestSeq
    searchRequestSeq += 1
    searching.value = false
    activeView.value = 'radio'
    clearActiveEntities()
    radioSeedTrack.value = track
    activeContextUri.value = trackRadioContextUri(track)
    if (recordHistory) pushHistory({ view: 'radio', track })
    loadingTracks.value = true
    try {
      const page = await LibraryService.GetTrackRadio(track.uri, 0, 50)
      if (seq !== trackRequestSeq) return
      tracks.value = page.items
      totalTracks.value = page.total
      void checkLiked(page.items.map((t) => t.uri))
    } catch (err) {
      if (seq === trackRequestSeq) {
        toast.error(t('toast.loadRadioFailed', { err: String(err) }))
      }
    } finally {
      if (seq === trackRequestSeq) {
        loadingTracks.value = false
      }
    }
  }

  async function openSearch(query: string, recordHistory = true) {
    const trimmed = query.trim()
    trackRequestSeq += 1
    loadingTracks.value = false
    const seq = ++searchRequestSeq
    activeView.value = 'search'
    clearActiveEntities()
    searchQuery.value = trimmed
    if (recordHistory) pushHistory({ view: 'search', query: trimmed })
    if (!trimmed) {
      searchResults.value = null
      searching.value = false
      return
    }
    searching.value = true
    try {
      const result = await LibraryService.Search(trimmed, 20)
      if (seq !== searchRequestSeq) return
      searchResults.value = result
      void checkLiked(result.tracks.map((t) => t.uri))
    } catch (err) {
      if (seq === searchRequestSeq) {
        toast.error(t('toast.searchError', { err: String(err) }))
      }
    } finally {
      if (seq === searchRequestSeq) {
        searching.value = false
      }
    }
  }

  async function search(query: string, limit = 8): Promise<SearchResult> {
    return await LibraryService.Search(query, limit)
  }

  function reset() {
    trackRequestSeq += 1
    searchRequestSeq += 1
    playlists.value = []
    albums.value = []
    artists.value = []
    sidebarFilter.value = 'all'
    history.value = []
    historyIndex.value = -1
    tracks.value = []
    totalTracks.value = 0
    clearActiveEntities()
    activeView.value = 'home'
    loadingPlaylists.value = false
    loadingAlbums.value = false
    loadingArtists.value = false
    loadingTracks.value = false
    searchQuery.value = ''
    searchResults.value = null
    searching.value = false
    likedMap.value = {}
  }

  return {
    playlists,
    albums,
    artists,
    editablePlaylists,
    sidebarFilter,
    history,
    historyIndex,
    canGoBack,
    canGoForward,
    goBack,
    goForward,
    activeView,
    activePlaylist,
    activeAlbum,
    activeArtist,
    radioSeedTrack,
    activeContextUri,
    tracks,
    totalTracks,
    artistAlbums,
    playlistRestricted,
    loadingPlaylists,
    loadingAlbums,
    loadingArtists,
    loadingLibrary,
    loadingTracks,
    loadingArtistAlbums,
    searchQuery,
    searchResults,
    searching,
    likedMap,
    loadPlaylists,
    loadAlbums,
    loadArtists,
    loadLibrary,
    checkLiked,
    toggleLike,
    addTrackToPlaylist,
    removeTrackFromPlaylist,
    openHome,
    openLiked,
    openPlaylist,
    openAlbum,
    openArtist,
    openTrackRadio,
    openSearch,
    search,
    reset,
  }
})
