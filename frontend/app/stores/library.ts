import { defineStore } from 'pinia'
import { toast } from 'vue-sonner'
import * as LibraryService from '~/bindings/spotygo/internal/service/libraryservice'
import { type Album, type Artist, type Playlist, SearchResult, type TrackPage } from '~/bindings/spotygo/internal/domain/models'
import { useFeaturedPlaylists } from '~/composables/library/useFeaturedPlaylists'
import { useGenrePlaylists } from '~/composables/library/useGenrePlaylists'
import { useLikes } from '~/composables/library/useLikes'
import { useSavedLibrary } from '~/composables/library/useSavedLibrary'
import { useTrackPager } from '~/composables/library/useTrackPager'
import { type HistoryEntry, type LibraryView, useViewHistory } from '~/composables/library/useViewHistory'
import type { MessageKey } from '~/locales/en'
import { LIKED_TRACKS_URI } from '~/utils/contextUris'
import { findGenre } from '~/utils/genres'
import { playlistUriFromLink } from '~/utils/spotifyLink'

export type SidebarFilter = 'all' | 'playlists' | 'albums' | 'artists'

const TRACK_PAGE_SIZE = 50
const RESTRICTED_STATUS = /returned (403|404)\b/

export const useLibraryStore = defineStore('library', () => {
  const { t } = useI18n()
  const run = useCommand()
  const reportFailure = useFailureToast()

  const sidebarFilter = ref<SidebarFilter>('all')
  const activeView = ref<LibraryView>('home')
  const activePlaylist = ref<Playlist | null>(null)
  const activeAlbum = ref<Album | null>(null)
  const activeArtist = ref<Artist | null>(null)
  const activeContextUri = ref('')
  const artistAlbums = ref<Album[]>([])
  const loadingArtistAlbums = ref(false)
  const playlistRestricted = ref(false)

  const searchQuery = ref('')
  const searchResults = ref<SearchResult | null>(null)
  const searching = ref(false)
  const searchFailed = ref(false)
  let viewSeq = 0

  const saved = useSavedLibrary()
  const featured = useFeaturedPlaylists()
  const genres = useGenrePlaylists()
  const likes = useLikes((uri, liked) => {
    if (activeView.value !== 'liked') return
    if (liked) pager.shift(1)
    else if (pager.tracks.value.some((track) => track.uri === uri)) pager.shift(-1)
  })
  const pager = useTrackPager((page) => {
    if (activeView.value === 'liked') likes.markLiked(page)
    else void likes.checkLiked(page.map((track) => track.uri))
  })
  const views = useViewHistory(applyEntry)

  function applyEntry(entry: HistoryEntry) {
    if (entry.playlist) void openPlaylist(entry.playlist, false)
    else if (entry.album) void openAlbum(entry.album, false)
    else if (entry.artist) void openArtist(entry.artist, false)
    else if (entry.view === 'liked') void openLiked(false)
    else if (entry.view === 'search') void openSearch(entry.query ?? '', false)
    else if (entry.view === 'browse') void openBrowse(entry.genre, false)
    else openHome(false)
  }

  function enterView(entry: HistoryEntry, contextUri: string, recordHistory: boolean): number {
    pager.reset()
    activeView.value = entry.view
    activePlaylist.value = entry.playlist ?? null
    activeAlbum.value = entry.album ?? null
    activeArtist.value = entry.artist ?? null
    activeContextUri.value = contextUri
    artistAlbums.value = []
    loadingArtistAlbums.value = false
    playlistRestricted.value = false
    searching.value = false
    searchFailed.value = false
    if (recordHistory) views.pushHistory(entry)
    return ++viewSeq
  }

  async function openTracks(load: (offset: number) => Promise<TrackPage>, failureKey: MessageKey) {
    await run(() => pager.open(load), failureKey)
  }

  function openHome(recordHistory = true) {
    enterView({ view: 'home' }, '', recordHistory)
  }

  async function openBrowse(genreId = '', recordHistory = true) {
    enterView({ view: 'browse', genre: genreId }, '', recordHistory)
    await genres.showGenre(findGenre(genreId) ?? null)
  }

  async function openLiked(recordHistory = true) {
    enterView({ view: 'liked' }, LIKED_TRACKS_URI, recordHistory)
    await openTracks((offset) => LibraryService.GetLikedTracks(offset, TRACK_PAGE_SIZE), 'toast.loadLikedFailed')
  }

  async function openPlaylist(playlist: Playlist, recordHistory = true) {
    enterView({ view: 'playlist', playlist }, playlist.uri, recordHistory)
    try {
      await pager.open((offset) => LibraryService.GetPlaylistTracks(playlist.uri, offset, TRACK_PAGE_SIZE))
    } catch (err) {
      if (!RESTRICTED_STATUS.test(String(err))) {
        reportFailure(err, 'toast.loadPlaylistTracksFailed')
        return
      }
      playlistRestricted.value = true
      pager.totalTracks.value = playlist.trackCount
    }
  }

  async function openAlbum(album: Album, recordHistory = true) {
    enterView({ view: 'album', album }, album.uri, recordHistory)
    await openTracks(
      (offset) => LibraryService.GetAlbumTracks(album.uri, offset, TRACK_PAGE_SIZE),
      'toast.loadAlbumTracksFailed',
    )
  }

  async function openArtist(artist: Artist, recordHistory = true) {
    const seq = enterView({ view: 'artist', artist }, artist.uri, recordHistory)
    await Promise.all([
      openTracks(
        (offset) => LibraryService.GetArtistTracks(artist.uri, offset, TRACK_PAGE_SIZE),
        'toast.loadArtistTracksFailed',
      ),
      loadArtistProfile(artist, seq),
      loadArtistAlbums(artist, seq),
    ])
  }

  async function loadArtistProfile(artist: Artist, seq: number) {
    const full = await LibraryService.GetArtist(artist.uri).catch(() => null)
    if (seq !== viewSeq || !full?.uri) return
    activeArtist.value = {
      ...full,
      name: full.name || artist.name,
      imageUrl: full.imageUrl || artist.imageUrl,
    }
  }

  async function loadArtistAlbums(artist: Artist, seq: number) {
    loadingArtistAlbums.value = true
    const albums = await LibraryService.GetArtistAlbums(artist.uri, 10).catch(() => [])
    if (seq !== viewSeq) return
    artistAlbums.value = albums
    loadingArtistAlbums.value = false
  }

  async function refineSearch(query: string) {
    const trimmed = query.trim()
    if (activeView.value === 'search' && trimmed === searchQuery.value) return
    views.replaceHistory({ view: 'search', query: trimmed })
    await openSearch(trimmed, false)
  }

  async function openSearch(query: string, recordHistory = true) {
    const trimmed = query.trim()
    const seq = enterView({ view: 'search', query: trimmed }, '', recordHistory)
    searchQuery.value = trimmed
    if (!trimmed) {
      searchResults.value = null
      return
    }
    searching.value = true
    try {
      const result = await search(trimmed, 20)
      if (seq !== viewSeq) return
      searchResults.value = result
      void likes.checkLiked(result.tracks.map((track) => track.uri))
    } catch (err) {
      if (seq !== viewSeq) return
      searchResults.value = null
      searchFailed.value = true
      reportFailure(err, 'toast.searchError')
    } finally {
      if (seq === viewSeq) searching.value = false
    }
  }

  async function search(query: string, limit = 8): Promise<SearchResult> {
    const linkedPlaylist = playlistUriFromLink(query)
    if (linkedPlaylist) {
      return new SearchResult({ playlists: [await LibraryService.GetPlaylist(linkedPlaylist)] })
    }
    return LibraryService.Search(query, limit)
  }

  async function addTrackToPlaylist(playlistUri: string, trackUri: string) {
    if (!playlistUri || !trackUri) return
    const added = await run(
      () => LibraryService.AddTrackToPlaylist(playlistUri, trackUri),
      'toast.playlistTrackAddFailed',
    )
    if (!added) return
    saved.changeTrackCount(playlistUri, 1)
    toast.success(t('toast.playlistTrackAdded'))
  }

  async function removeTrackFromPlaylist(playlistUri: string, trackUri: string) {
    if (!playlistUri || !trackUri) return
    const removed = await run(
      () => LibraryService.RemoveTrackFromPlaylist(playlistUri, trackUri),
      'toast.playlistTrackRemoveFailed',
    )
    if (!removed) return
    const copies = activePlaylist.value?.uri === playlistUri ? pager.remove(trackUri) : 1
    saved.changeTrackCount(playlistUri, -Math.max(1, copies))
    toast.success(t('toast.playlistTrackRemoved'))
  }

  function reset() {
    openHome(false)
    saved.resetLibrary()
    views.resetHistory()
    sidebarFilter.value = 'all'
    searchQuery.value = ''
    searchResults.value = null
    likes.forgetLikes()
    featured.forgetFeatured()
    genres.forgetGenres()
  }

  return {
    playlists: saved.playlists,
    albums: saved.albums,
    artists: saved.artists,
    editablePlaylists: saved.editablePlaylists,
    loadingPlaylists: saved.loadingPlaylists,
    loadingAlbums: saved.loadingAlbums,
    loadingArtists: saved.loadingArtists,
    loadingLibrary: saved.loadingLibrary,
    loadLibrary: saved.loadLibrary,
    saveLibrary: saved.saveLibrary,
    restoreLibrary: saved.restoreLibrary,
    featuredPlaylists: featured.featuredPlaylists,
    loadFeatured: featured.loadFeatured,
    activeGenre: genres.activeGenre,
    genrePlaylists: genres.genrePlaylists,
    loadingGenre: genres.loadingGenre,
    history: views.history,
    canGoBack: views.canGoBack,
    canGoForward: views.canGoForward,
    goBack: views.goBack,
    goForward: views.goForward,
    saveHistory: views.saveHistory,
    restoreHistory: views.restoreHistory,
    tracks: pager.tracks,
    totalTracks: pager.totalTracks,
    loadingTracks: pager.loadingTracks,
    loadingMoreTracks: pager.loadingMoreTracks,
    loadMoreTracks: pager.loadMoreTracks,
    likedMap: likes.likedMap,
    checkUnknownLikes: likes.checkUnknownLikes,
    toggleLike: likes.toggleLike,
    sidebarFilter,
    activeView,
    activePlaylist,
    activeAlbum,
    activeArtist,
    activeContextUri,
    artistAlbums,
    loadingArtistAlbums,
    playlistRestricted,
    searchQuery,
    searchResults,
    searching,
    searchFailed,
    addTrackToPlaylist,
    removeTrackFromPlaylist,
    openHome,
    openBrowse,
    openLiked,
    openPlaylist,
    openAlbum,
    openArtist,
    openSearch,
    refineSearch,
    search,
    reset,
  }
})
