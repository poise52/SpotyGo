import { defineStore } from 'pinia'
import { toast } from 'vue-sonner'
import * as LibraryService from '~/bindings/spotygo/internal/service/libraryservice'
import type { Album, Artist, Playlist, SearchResult, Track, TrackPage } from '~/bindings/spotygo/internal/domain/models'
import { useLikes } from '~/composables/library/useLikes'
import { useSavedLibrary } from '~/composables/library/useSavedLibrary'
import { useTrackPager } from '~/composables/library/useTrackPager'
import { type HistoryEntry, type LibraryView, useViewHistory } from '~/composables/library/useViewHistory'
import type { MessageKey } from '~/locales/en'

export type SidebarFilter = 'all' | 'playlists' | 'albums' | 'artists'

const LIKED_TRACKS_URI = 'spotify:collection:tracks'
const TRACK_PAGE_SIZE = 50
const RESTRICTED_STATUS = /returned (403|404)\b/

export const useLibraryStore = defineStore('library', () => {
  const { t } = useI18n()
  const run = useCommand()

  const sidebarFilter = ref<SidebarFilter>('all')
  const activeView = ref<LibraryView>('home')
  const activePlaylist = ref<Playlist | null>(null)
  const activeAlbum = ref<Album | null>(null)
  const activeArtist = ref<Artist | null>(null)
  const radioSeedTrack = ref<Track | null>(null)
  const activeContextUri = ref('')
  const artistAlbums = ref<Album[]>([])
  const loadingArtistAlbums = ref(false)
  const playlistRestricted = ref(false)

  const searchQuery = ref('')
  const searchResults = ref<SearchResult | null>(null)
  const searching = ref(false)
  let viewSeq = 0

  const saved = useSavedLibrary()
  const likes = useLikes()
  const pager = useTrackPager((page) => {
    if (activeView.value === 'liked') likes.markLiked(page)
    else void likes.checkLiked(page.map((track) => track.uri))
  })
  const views = useViewHistory(applyEntry)

  function applyEntry(entry: HistoryEntry) {
    if (entry.playlist) void openPlaylist(entry.playlist, false)
    else if (entry.album) void openAlbum(entry.album, false)
    else if (entry.artist) void openArtist(entry.artist, false)
    else if (entry.track) void openTrackRadio(entry.track, false)
    else if (entry.view === 'liked') void openLiked(false)
    else if (entry.view === 'search') void openSearch(entry.query ?? '', false)
    else openHome(false)
  }

  function enterView(entry: HistoryEntry, contextUri: string, recordHistory: boolean): number {
    pager.reset()
    activeView.value = entry.view
    activePlaylist.value = entry.playlist ?? null
    activeAlbum.value = entry.album ?? null
    activeArtist.value = entry.artist ?? null
    radioSeedTrack.value = entry.track ?? null
    activeContextUri.value = contextUri
    artistAlbums.value = []
    loadingArtistAlbums.value = false
    playlistRestricted.value = false
    searching.value = false
    if (recordHistory) views.pushHistory(entry)
    return ++viewSeq
  }

  async function openTracks(load: (offset: number) => Promise<TrackPage>, failureKey: MessageKey) {
    await run(() => pager.open(load), failureKey)
  }

  function openHome(recordHistory = true) {
    enterView({ view: 'home' }, '', recordHistory)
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
        toast.error(t('toast.loadPlaylistTracksFailed', { err: String(err) }))
        return
      }
      playlistRestricted.value = true
      pager.totalTracks.value = playlist.trackCount
      toast.info(t('toast.playlistRestricted'))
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

  async function openTrackRadio(track: Track, recordHistory = true) {
    enterView({ view: 'radio', track }, `spotify:station:track:${track.id}`, recordHistory)
    await openTracks(
      (offset) => LibraryService.GetTrackRadio(track.uri, offset, TRACK_PAGE_SIZE),
      'toast.loadRadioFailed',
    )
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
      if (seq === viewSeq) toast.error(t('toast.searchError', { err: String(err) }))
    } finally {
      if (seq === viewSeq) searching.value = false
    }
  }

  function search(query: string, limit = 8): Promise<SearchResult> {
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
    saved.changeTrackCount(playlistUri, -1)
    if (activePlaylist.value?.uri === playlistUri) pager.remove(trackUri)
    toast.success(t('toast.playlistTrackRemoved'))
  }

  function reset() {
    openHome(false)
    saved.resetLibrary()
    views.resetHistory()
    sidebarFilter.value = 'all'
    searchQuery.value = ''
    searchResults.value = null
    likes.likedMap.value = {}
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
    history: views.history,
    canGoBack: views.canGoBack,
    canGoForward: views.canGoForward,
    goBack: views.goBack,
    goForward: views.goForward,
    tracks: pager.tracks,
    totalTracks: pager.totalTracks,
    loadingTracks: pager.loadingTracks,
    loadingMoreTracks: pager.loadingMoreTracks,
    loadMoreTracks: pager.loadMoreTracks,
    likedMap: likes.likedMap,
    checkLiked: likes.checkLiked,
    toggleLike: likes.toggleLike,
    sidebarFilter,
    activeView,
    activePlaylist,
    activeAlbum,
    activeArtist,
    radioSeedTrack,
    activeContextUri,
    artistAlbums,
    loadingArtistAlbums,
    playlistRestricted,
    searchQuery,
    searchResults,
    searching,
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
