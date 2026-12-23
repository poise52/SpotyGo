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
    const load = loader
    loadingMoreTracks.value = true
    try {
      const page = await load(nextOffset.value)
      if (seq === requestSeq) append(page)
    } catch {
      return
    } finally {
      if (seq === requestSeq) loadingMoreTracks.value = false
    }
  }

  function remove(uri: string) {
    const position = tracks.value.findIndex((track) => track.uri === uri)
    if (position === -1) return
    tracks.value = tracks.value.filter((_, index) => index !== position)
    totalTracks.value = Math.max(0, totalTracks.value - 1)
    nextOffset.value = Math.max(0, nextOffset.value - 1)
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
