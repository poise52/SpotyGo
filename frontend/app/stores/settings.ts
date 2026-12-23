import { defineStore } from 'pinia'
import { toast } from 'vue-sonner'
import * as SettingsService from '~/bindings/spotygo/internal/service/settingsservice'
import * as SystemService from '~/bindings/spotygo/internal/service/systemservice'
import { AppSettings, SoloistInfo } from '~/bindings/spotygo/internal/domain/models'
import { resolveLocale, translate } from '~/composables/useI18n'

export type Platform = 'darwin' | 'windows' | 'linux'

function normalizePlatform(raw?: string): Platform | null {
  const val = raw?.toLowerCase() ?? ''
  if (val === 'darwin' || val.includes('mac')) return 'darwin'
  if (val === 'windows' || val.includes('win')) return 'windows'
  if (val === 'linux') return 'linux'
  return null
}

function detectFallbackPlatform(): Platform {
  if (typeof navigator !== 'undefined') {
    const detected = normalizePlatform(navigator.platform) ?? normalizePlatform(navigator.userAgent)
    if (detected) return detected
  }
  return 'darwin'
}

export const useSettingsStore = defineStore('settings', () => {
  const settings = ref<AppSettings>(
    new AppSettings({
      audioDevice: '',
      exclusiveAudio: false,
      volumeNormalization: 'auto',
      initialVolume: 50,
      soloistPath: '',
      imageSize: 'medium',
      language: 'auto',
      spotifyClientId: '',
      oauthRedirectPort: 8888,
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
  const platform = ref<Platform>(detectFallbackPlatform())
  const platformLoaded = ref(false)
  const loading = ref(false)
  const saving = ref(false)
  let settingsRead: Promise<void> = Promise.resolve()

  const isMac = computed(() => platform.value === 'darwin')
  const isWindows = computed(() => platform.value === 'windows')
  const redirectUri = computed(
    () => `http://127.0.0.1:${settings.value.oauthRedirectPort || 8888}/callback`,
  )

  const audioDeviceId = computed(() => {
    const saved = settings.value.audioDevice
    const devices = soloistInfo.value.audioDevices ?? []
    if (!saved || devices.some((device) => device.id === saved)) return saved
    return devices.find((device) => device.name === saved)?.id ?? saved
  })

  async function loadPlatform() {
    if (platformLoaded.value) return
    try {
      const raw = await SystemService.GetPlatform()
      const normalized = normalizePlatform(raw)
      if (normalized) {
        platform.value = normalized
      }
      platformLoaded.value = true
    } catch {
      platform.value = detectFallbackPlatform()
    }
  }

  function readSettings(): Promise<void> {
    settingsRead = SettingsService.GetSettings().then((loaded) => {
      settings.value = loaded
    })
    return settingsRead
  }

  function whenRead(): Promise<void> {
    return settingsRead.catch(() => undefined)
  }

  async function load() {
    loading.value = true
    try {
      const [info] = await Promise.all([
        SettingsService.GetSoloistInfo(),
        readSettings(),
        loadPlatform(),
      ])
      soloistInfo.value = info
    } catch (err) {
      toast.error(
        translate(resolveLocale(settings.value.language), 'toast.loadSettingsFailed', {
          err: String(err),
        }),
      )
    } finally {
      loading.value = false
    }
  }

  async function save(next: AppSettings, silent = false): Promise<boolean> {
    saving.value = true
    try {
      const payload = AppSettings.createFrom({
        audioDevice: next.audioDevice,
        exclusiveAudio: next.exclusiveAudio,
        volumeNormalization: next.volumeNormalization,
        initialVolume: next.initialVolume,
        soloistPath: next.soloistPath,
        imageSize: next.imageSize,
        language: next.language || 'auto',
        spotifyClientId: next.spotifyClientId?.trim() ?? '',
        oauthRedirectPort: next.oauthRedirectPort || 8888,
      })
      settings.value = await SettingsService.SaveSettings(payload)
      try {
        soloistInfo.value = await SettingsService.GetSoloistInfo()
      } catch {
        void 0
      }
      if (!silent) {
        toast.success(translate(resolveLocale(settings.value.language), 'toast.settingsSaved'))
      }
      return true
    } catch (err) {
      if (!silent) {
        toast.error(
          translate(resolveLocale(settings.value.language), 'toast.saveSettingsFailed', {
            err: String(err),
          }),
        )
      }
      return false
    } finally {
      saving.value = false
    }
  }

  return {
    settings,
    soloistInfo,
    platform,
    isMac,
    isWindows,
    redirectUri,
    audioDeviceId,
    loading,
    saving,
    loadPlatform,
    whenRead,
    load,
    save,
  }
})
