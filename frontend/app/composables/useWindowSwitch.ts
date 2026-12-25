import * as WindowService from '~/bindings/spotygo/internal/service/windowservice'
import type { Track } from '~/bindings/spotygo/internal/domain/models'
import type { LibrarySnapshot } from '~/composables/library/useSavedLibrary'
import type { HistorySnapshot } from '~/composables/library/useViewHistory'
import type { RightPanelMode } from '~/composables/player/useRightPanel'

interface WindowView {
  owner: string
  history: HistorySnapshot
  rightPanel: RightPanelMode
  library: LibrarySnapshot
  recentlyPlayed: Track[] | null
}

export function useWindowSwitch() {
  const authStore = useAuthStore()
  const libraryStore = useLibraryStore()
  const playerStore = usePlayerStore()
  const run = useCommand()

  async function openMini() {
    const view: WindowView = {
      owner: authStore.status.username,
      history: libraryStore.saveHistory(),
      rightPanel: playerStore.rightPanel,
      library: libraryStore.saveLibrary(),
      recentlyPlayed: playerStore.saveRecentlyPlayed(),
    }
    await run(() => WindowService.ShowMini(JSON.stringify(view)))
  }

  async function openMain() {
    await run(() => WindowService.ShowMain())
  }

  async function restoreView(): Promise<boolean> {
    const saved = await WindowService.TakeView().catch(() => '')
    if (!saved) return false
    const view: WindowView = JSON.parse(saved)
    if (view.owner !== authStore.status.username) return false
    playerStore.showRightPanel(view.rightPanel)
    playerStore.restoreRecentlyPlayed(view.recentlyPlayed)
    libraryStore.restoreLibrary(view.library)
    libraryStore.restoreHistory(view.history)
    return true
  }

  return { openMini, openMain, restoreView }
}
