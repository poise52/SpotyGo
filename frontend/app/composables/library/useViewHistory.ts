import type { Album, Artist, Playlist, Track } from '~/bindings/spotygo/internal/domain/models'

export type LibraryView = 'home' | 'liked' | 'playlist' | 'album' | 'artist' | 'search' | 'radio'

export interface HistoryEntry {
  view: LibraryView
  playlist?: Playlist
  album?: Album
  artist?: Artist
  track?: Track
  query?: string
}

const MAX_HISTORY_ENTRIES = 50

function entryKey(entry: HistoryEntry): string {
  const target = entry.playlist ?? entry.album ?? entry.artist ?? entry.track
  return `${entry.view}:${target?.uri ?? entry.query ?? ''}`
}

export function useViewHistory(apply: (entry: HistoryEntry) => void) {
  const history = ref<HistoryEntry[]>([])
  const historyIndex = ref(-1)
  const canGoBack = computed(() => historyIndex.value > 0)
  const canGoForward = computed(() => historyIndex.value < history.value.length - 1)

  function pushHistory(entry: HistoryEntry) {
    const current = history.value[historyIndex.value]
    if (current && entryKey(current) === entryKey(entry)) return
    history.value = [...history.value.slice(0, historyIndex.value + 1), entry].slice(-MAX_HISTORY_ENTRIES)
    historyIndex.value = history.value.length - 1
  }

  function moveTo(index: number) {
    const entry = history.value[index]
    if (!entry) return
    historyIndex.value = index
    apply(entry)
  }

  function resetHistory() {
    history.value = []
    historyIndex.value = -1
  }

  return {
    history,
    historyIndex,
    canGoBack,
    canGoForward,
    pushHistory,
    resetHistory,
    goBack: () => moveTo(historyIndex.value - 1),
    goForward: () => moveTo(historyIndex.value + 1),
  }
}
