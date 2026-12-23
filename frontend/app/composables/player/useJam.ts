import { toast } from 'vue-sonner'
import * as PlayerService from '~/bindings/spotygo/internal/service/playerservice'
import type { JamInfo } from '~/bindings/spotygo/internal/domain/models'

export function useJam(isJam: Ref<boolean>) {
  const { t } = useI18n()
  const run = useCommand()
  const jamInfo = ref<JamInfo | null>(null)
  let requestSeq = 0

  function resetJam() {
    requestSeq += 1
    jamInfo.value = null
  }

  async function loadJamInfo() {
    const seq = ++requestSeq
    const info = await PlayerService.GetJamInfo().catch(() => null)
    if (seq === requestSeq) jamInfo.value = info
  }

  async function setJamControl(allow: boolean) {
    const previous = jamInfo.value
    if (previous) jamInfo.value = { ...previous, allowControl: allow }
    if (await run(() => PlayerService.SetJamControl(allow), 'toast.jamControlFailed')) {
      toast.success(allow ? t('toast.jamControlEnabled') : t('toast.jamControlQueueOnly'))
    } else if (previous) {
      jamInfo.value = previous
    }
  }

  async function endOrLeaveJam() {
    const { isHost, supported } = jamInfo.value ?? {}
    if (supported === false) {
      toast.info(t('toast.jamLeaveInSpotify'))
      return
    }
    if (!(await run(() => PlayerService.EndOrLeaveJam(), 'toast.jamLeaveFailed'))) return
    resetJam()
    toast.success(isHost ? t('toast.jamEnded') : t('toast.jamLeft'))
  }

  function blocksPlayback(): boolean {
    if (isJam.value) toast.info(t('toast.jamBlocksPlayback'))
    return isJam.value
  }

  watch(isJam, (active) => {
    if (active) void loadJamInfo()
    else resetJam()
  })

  return { jamInfo, loadJamInfo, setJamControl, endOrLeaveJam, blocksPlayback }
}
