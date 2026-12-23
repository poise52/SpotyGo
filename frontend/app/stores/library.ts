import { defineStore } from 'pinia'
import { toast } from 'vue-sonner'
import * as LibraryService from '~/bindings/spotygo/internal/service/libraryservice'
import type { Playlist, SearchResult, Track } from '~/bindings/spotygo/internal/domain/models'

export type LibraryView = 'liked' | 'playlist'

export const useLibraryStore = defineStore('library', () => {
  const playlists = ref<Playlist[]>([])
  const activeView = ref<LibraryView>('liked')
  const activePlaylist = ref<Playlist | null>(null)
  const activeContextUri = ref('')

  const tracks = ref<Track[]>([])
  const totalTracks = ref(0)
  const loadingPlaylists = ref(false)
  const loadingTracks = ref(false)

  let trackRequestSeq = 0

  async function loadPlaylists() {
    loadingPlaylists.value = true
    try {
      playlists.value = await LibraryService.GetPlaylists(0, 50)
    } catch (err) {
      toast.error(`Не удалось загрузить плейлисты: ${String(err)}`)
    } finally {
      loadingPlaylists.value = false
    }
  }

  async function openLiked() {
    const seq = ++trackRequestSeq
    activeView.value = 'liked'
    activePlaylist.value = null
    activeContextUri.value = ''
    loadingTracks.value = true
    try {
      const page = await LibraryService.GetLikedTracks(0, 100)
      if (seq !== trackRequestSeq) return
      tracks.value = page.items
      totalTracks.value = page.total
    } catch (err) {
      if (seq === trackRequestSeq) {
        toast.error(`Не удалось загрузить любимые треки: ${String(err)}`)
      }
    } finally {
      if (seq === trackRequestSeq) {
        loadingTracks.value = false
      }
    }
  }

  async function openPlaylist(playlist: Playlist) {
    const seq = ++trackRequestSeq
    activeView.value = 'playlist'
    activePlaylist.value = playlist
    activeContextUri.value = playlist.uri
    loadingTracks.value = true
    try {
      const page = await LibraryService.GetPlaylistTracks(playlist.uri, 0, 100)
      if (seq !== trackRequestSeq) return
      tracks.value = page.items
      totalTracks.value = page.total
    } catch (err) {
      if (seq === trackRequestSeq) {
        toast.error(`Не удалось загрузить треки плейлиста: ${String(err)}`)
      }
    } finally {
      if (seq === trackRequestSeq) {
        loadingTracks.value = false
      }
    }
  }

  async function search(query: string, limit = 8): Promise<SearchResult> {
    return await LibraryService.Search(query, limit)
  }

  function reset() {
    playlists.value = []
    tracks.value = []
    totalTracks.value = 0
    activePlaylist.value = null
    activeView.value = 'liked'
    activeContextUri.value = ''
  }

  return {
    playlists,
    activeView,
    activePlaylist,
    activeContextUri,
    tracks,
    totalTracks,
    loadingPlaylists,
    loadingTracks,
    loadPlaylists,
    openLiked,
    openPlaylist,
    search,
    reset,
  }
})
