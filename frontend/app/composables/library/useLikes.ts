import { toast } from 'vue-sonner'
import * as LibraryService from '~/bindings/spotygo/internal/service/libraryservice'
import type { Track } from '~/bindings/spotygo/internal/domain/models'

export function useLikes(onSaved?: (uri: string, liked: boolean) => void) {
  const { t } = useI18n()
  const run = useCommand()
  const likedMap = ref<Record<string, boolean>>({})
  const wanted = new Map<string, boolean>()
  const savedAt = new Map<string, number>()
  let clock = 0
  let forgottenAt = 0

  function setLiked(uris: string[], liked: boolean) {
    likedMap.value = { ...likedMap.value, ...Object.fromEntries(uris.map((uri) => [uri, liked])) }
  }

  function markLiked(tracks: Track[]) {
    setLiked(tracks.map((track) => track.uri), true)
  }

  async function checkLiked(uris: string[]) {
    const unique = [...new Set(uris.filter(Boolean))]
    if (unique.length === 0) return
    const askedAt = ++clock
    const states = await LibraryService.GetLikedStates(unique).catch(() => ({}))
    if (askedAt < forgottenAt) return
    const known = Object.entries(states).filter((entry): entry is [string, boolean] =>
      typeof entry[1] === 'boolean' && !wanted.has(entry[0]) && (savedAt.get(entry[0]) ?? 0) < askedAt,
    )
    likedMap.value = { ...likedMap.value, ...Object.fromEntries(known) }
  }

  async function checkUnknownLikes(uris: string[]) {
    await checkLiked(uris.filter((uri) => !(uri in likedMap.value)))
  }

  async function toggleLike(uri: string) {
    if (!uri) return
    const before = Boolean(likedMap.value[uri])
    const saving = wanted.has(uri)
    wanted.set(uri, !before)
    setLiked([uri], !before)
    if (saving) return

    const saved = await saveWanted(uri, before)
    wanted.delete(uri)
    savedAt.set(uri, ++clock)
    setLiked([uri], saved)
    if (saved === before) return
    onSaved?.(uri, saved)
    toast.success(saved ? t('toast.likedAdded') : t('toast.likedRemoved'))
  }

  async function saveWanted(uri: string, saved: boolean): Promise<boolean> {
    const next = wanted.get(uri) ?? saved
    if (next === saved) return saved
    if (!(await run(() => LibraryService.SetLiked(uri, next), 'toast.likedUpdateFailed'))) return saved
    return saveWanted(uri, next)
  }

  function forgetLikes() {
    forgottenAt = ++clock
    likedMap.value = {}
  }

  return { likedMap, markLiked, checkLiked, checkUnknownLikes, toggleLike, forgetLikes }
}
