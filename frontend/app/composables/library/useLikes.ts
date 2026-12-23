import { toast } from 'vue-sonner'
import * as LibraryService from '~/bindings/spotygo/internal/service/libraryservice'
import type { Track } from '~/bindings/spotygo/internal/domain/models'

export function useLikes() {
  const { t } = useI18n()
  const run = useCommand()
  const likedMap = ref<Record<string, boolean>>({})

  function setLiked(uris: string[], liked: boolean) {
    likedMap.value = { ...likedMap.value, ...Object.fromEntries(uris.map((uri) => [uri, liked])) }
  }

  function markLiked(tracks: Track[]) {
    setLiked(tracks.map((track) => track.uri), true)
  }

  async function checkLiked(uris: string[]) {
    const unique = [...new Set(uris.filter(Boolean))]
    if (unique.length === 0) return
    const states = await LibraryService.GetLikedStates(unique).catch(() => ({}))
    const known = Object.entries(states).filter((entry): entry is [string, boolean] => typeof entry[1] === 'boolean')
    likedMap.value = { ...likedMap.value, ...Object.fromEntries(known) }
  }

  async function checkUnknownLikes(uris: string[]) {
    await checkLiked(uris.filter((uri) => !(uri in likedMap.value)))
  }

  async function toggleLike(uri: string) {
    if (!uri) return
    const next = !likedMap.value[uri]
    setLiked([uri], next)
    if (await run(() => LibraryService.SetLiked(uri, next), 'toast.likedUpdateFailed')) {
      toast.success(next ? t('toast.likedAdded') : t('toast.likedRemoved'))
    } else {
      setLiked([uri], !next)
    }
  }

  return { likedMap, markLiked, checkLiked, checkUnknownLikes, toggleLike }
}
