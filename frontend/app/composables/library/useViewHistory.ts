import type { Album, Artist, Playlist } from '~/bindings/spotygo/internal/domain/models'

export type LibraryView = 'home' | 'liked' | 'playlist' | 'album' | 'artist' | 'search' | 'browse'

export interface HistoryEntry {
  view: LibraryView
  playlist?: Playlist
  album?: Album
  artist?: Artist
  query?: string
  genre?: string
}

export interface HistorySnapshot {
  entries: HistoryEntry[]
  index: number
}

const MAX_HISTORY_ENTRIES = 50

function entryKey(entry: HistoryEntry): string {
  const target = entry.playlist ?? entry.album ?? entry.artist
  return `${entry.view}:${target?.uri ?? entry.query ?? entry.genre ?? ''}`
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

  function replaceHistory(entry: HistoryEntry) {
    const index = historyIndex.value
    if (history.value[index]?.view !== entry.view) return pushHistory(entry)
    history.value = history.value.map((known, place) => (place === index ? entry : known))
  }

  function moveTo(index: number) {
    const entry = history.value[index]
    if (!entry) return
    historyIndex.value = index
    apply(entry)
  }

  function saveHistory(): HistorySnapshot {
    return { entries: history.value, index: historyIndex.value }
  }

  function restoreHistory(snapshot: HistorySnapshot) {
    history.value = snapshot.entries
    moveTo(snapshot.index)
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
    replaceHistory,
    saveHistory,
    restoreHistory,
    resetHistory,
    goBack: () => moveTo(historyIndex.value - 1),
    goForward: () => moveTo(historyIndex.value + 1),
  }
}
