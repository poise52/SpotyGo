import { defineStore } from 'pinia'
import { toast } from 'vue-sonner'
import * as SettingsService from '~/bindings/spotygo/internal/service/settingsservice'
import { AppSettings, SoloistInfo } from '~/bindings/spotygo/internal/domain/models'

export const useSettingsStore = defineStore('settings', () => {
  const settings = ref<AppSettings>(
    new AppSettings({
      audioDevice: '',
      exclusiveAudio: false,
      volumeNormalization: 'auto',
      initialVolume: 50,
      soloistPath: '',
      imageSize: 'medium',
      audioBackend: 'soloist',
    }),
  )
  const soloistInfo = ref<SoloistInfo>(
    new SoloistInfo({
      found: false,
      path: '',
      version: '',
      expiresInDays: -1,
      audioDevices: [],
    }),
  )
  const loading = ref(false)
  const saving = ref(false)

  async function load() {
    loading.value = true
    try {
      const [loadedSettings, info] = await Promise.all([
        SettingsService.GetSettings(),
        SettingsService.GetSoloistInfo(),
      ])
      settings.value = loadedSettings
      soloistInfo.value = info
    } catch (err) {
      toast.error(`Не удалось загрузить настройки: ${String(err)}`)
    } finally {
      loading.value = false
    }
  }

  async function save(next: AppSettings): Promise<boolean> {
    saving.value = true
    try {
      const payload = AppSettings.createFrom({
        audioDevice: next.audioDevice,
        exclusiveAudio: next.exclusiveAudio,
        volumeNormalization: next.volumeNormalization,
        initialVolume: next.initialVolume,
        soloistPath: next.soloistPath,
        imageSize: next.imageSize,
        audioBackend: next.audioBackend,
      })
      settings.value = await SettingsService.SaveSettings(payload)
      try {
        soloistInfo.value = await SettingsService.GetSoloistInfo()
      } catch {
        void 0
      }
      toast.success('Настройки сохранены')
      return true
    } catch (err) {
      toast.error(`Не удалось сохранить настройки: ${String(err)}`)
      return false
    } finally {
      saving.value = false
    }
  }

  return {
    settings,
    soloistInfo,
    loading,
    saving,
    load,
    save,
  }
})
