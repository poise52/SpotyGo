import * as LibraryService from '~/bindings/spotygo/internal/service/libraryservice'
import type { Artist, Track } from '~/bindings/spotygo/internal/domain/models'

export function useCurrentArtist(track: Ref<Track | null>, enabled: Ref<boolean>) {
  const currentArtist = ref<Artist | null>(null)
  const loadingCurrentArtist = ref(false)
  const cache = new Map<string, Artist>()
  let requestSeq = 0

  async function load(uri: string) {
    const seq = ++requestSeq
    loadingCurrentArtist.value = false
    currentArtist.value = cache.get(uri) ?? track.value?.artists?.[0] ?? null
    if (!uri || cache.has(uri)) return

    loadingCurrentArtist.value = true
    const full = await LibraryService.GetArtist(uri).catch(() => null)
    if (seq !== requestSeq) return
    loadingCurrentArtist.value = false
    if (full?.uri) {
      cache.set(uri, full)
      currentArtist.value = full
    }
  }

  watch([() => track.value?.artists?.[0]?.uri ?? '', enabled], ([uri, active]) => {
    if (active) void load(uri)
  })

  return { currentArtist, loadingCurrentArtist }
}
