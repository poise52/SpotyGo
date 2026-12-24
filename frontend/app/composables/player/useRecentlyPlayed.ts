import * as LibraryService from '~/bindings/spotygo/internal/service/libraryservice'
import type { PlayerState, Track } from '~/bindings/spotygo/internal/domain/models'

const RECENT_LIMIT = 25

export function useRecentlyPlayed(state: Ref<PlayerState>) {
  const loaded = shallowRef<Track[] | null>(null)

  const recentlyPlayed = computed<Track[]>(() => {
    const unique = new Map<string, Track>()
    for (const track of [...(state.value.previous ?? []), ...(loaded.value ?? [])]) {
      if (track.uri && track.name && !unique.has(track.uri)) unique.set(track.uri, track)
    }
    return [...unique.values()]
  })

  async function loadRecentlyPlayed() {
    loaded.value ??= await LibraryService.GetRecentlyPlayed(RECENT_LIMIT).catch(() => null)
  }

  function saveRecentlyPlayed(): Track[] | null {
    return loaded.value && recentlyPlayed.value
  }

  function restoreRecentlyPlayed(tracks: Track[] | null) {
    loaded.value = tracks
  }

  return { recentlyPlayed, loadRecentlyPlayed, saveRecentlyPlayed, restoreRecentlyPlayed }
}
