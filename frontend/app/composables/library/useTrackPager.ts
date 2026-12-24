import type { Track, TrackPage } from '~/bindings/spotygo/internal/domain/models'

type PageLoader = (offset: number) => Promise<TrackPage>

export function useTrackPager(onPage: (tracks: Track[]) => void) {
  const tracks = shallowRef<Track[]>([])
  const totalTracks = ref(0)
  const loadingTracks = ref(false)
  const loadingMoreTracks = ref(false)
  const nextOffset = ref(0)
  const hasMoreTracks = computed(() => nextOffset.value < totalTracks.value)
  let loader: PageLoader | null = null
  let requestSeq = 0

  function reset() {
    requestSeq += 1
    loader = null
    tracks.value = []
    totalTracks.value = 0
    nextOffset.value = 0
    loadingTracks.value = false
    loadingMoreTracks.value = false
  }

  function append(page: TrackPage) {
    tracks.value = [...tracks.value, ...page.items]
    totalTracks.value = page.total
    nextOffset.value = page.limit > 0 ? page.offset + page.limit : page.total
    onPage(page.items)
  }

  async function open(load: PageLoader): Promise<boolean> {
    reset()
    const seq = requestSeq
    loadingTracks.value = true
    try {
      const page = await load(0)
      if (seq !== requestSeq) return false
      loader = load
      append(page)
      return true
    } catch (err) {
      if (seq !== requestSeq) return false
      throw err
    } finally {
      if (seq === requestSeq) loadingTracks.value = false
    }
  }

  async function loadMoreTracks() {
    if (!loader || !hasMoreTracks.value || loadingMoreTracks.value) return
    const seq = requestSeq
    loadingMoreTracks.value = true
    try {
      const page = await loadUnshiftedPage(loader)
      if (seq === requestSeq) append(page)
    } catch {
      return
    } finally {
      if (seq === requestSeq) loadingMoreTracks.value = false
    }
  }

  async function loadUnshiftedPage(load: PageLoader): Promise<TrackPage> {
    const seq = requestSeq
    const offset = nextOffset.value
    const page = await load(offset)
    return seq !== requestSeq || offset === nextOffset.value ? page : loadUnshiftedPage(load)
  }

  function remove(uri: string): number {
    const kept = tracks.value.filter((track) => track.uri !== uri)
    const removed = tracks.value.length - kept.length
    if (removed === 0) return 0
    tracks.value = kept
    totalTracks.value = Math.max(0, totalTracks.value - removed)
    nextOffset.value = Math.max(0, nextOffset.value - removed)
    return removed
  }

  return {
    tracks,
    totalTracks,
    loadingTracks,
    loadingMoreTracks,
    open,
    reset,
    remove,
    loadMoreTracks,
  }
}
