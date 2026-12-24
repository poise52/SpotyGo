import * as WindowService from '~/bindings/spotygo/internal/service/windowservice'
import type { HistorySnapshot } from '~/composables/library/useViewHistory'
import type { RightPanelMode } from '~/composables/player/useRightPanel'

interface WindowView {
  history: HistorySnapshot
  rightPanel: RightPanelMode
}

export function useWindowSwitch() {
  const libraryStore = useLibraryStore()
  const playerStore = usePlayerStore()
  const run = useCommand()

  async function openMini() {
    const view: WindowView = {
      history: libraryStore.saveHistory(),
      rightPanel: playerStore.rightPanel,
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
    playerStore.showRightPanel(view.rightPanel)
    libraryStore.restoreHistory(view.history)
    return true
  }

  return { openMini, openMain, restoreView }
}
