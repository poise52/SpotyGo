import { toast } from 'vue-sonner'
import * as PlayerService from '~/bindings/spotygo/internal/service/playerservice'
import type { ConnectDevice } from '~/bindings/spotygo/internal/domain/models'

export function useConnectDevices() {
  const { t } = useI18n()
  const run = useCommand()
  const devices = ref<ConnectDevice[]>([])
  const loadingDevices = ref(false)

  async function loadDevices() {
    loadingDevices.value = true
    await run(async () => {
      devices.value = await PlayerService.GetConnectDevices()
    }, 'toast.loadDevicesFailed')
    loadingDevices.value = false
  }

  async function transferDevice(deviceId: string) {
    if (!deviceId) return
    if (await run(() => PlayerService.TransferPlayback(deviceId), 'toast.transferFailed')) {
      toast.success(t('toast.playbackTransferred'))
      await loadDevices()
    }
  }

  return { devices, loadingDevices, loadDevices, transferDevice }
}
