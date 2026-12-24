import { SoloistStatus } from '~/bindings/spotygo/internal/domain/models'

export interface SoloistSummary {
  label: string
  hint?: string
  tone: 'ok' | 'warn' | 'pending'
}

export function useSoloistStatus() {
  const settingsStore = useSettingsStore()
  const { t } = useI18n()

  return computed<SoloistSummary>(() => {
    const { status, deviceName } = settingsStore.soloistInfo
    switch (status) {
      case SoloistStatus.SoloistReady:
        return { label: t('soloist.ready'), tone: 'ok' }
      case SoloistStatus.SoloistNotLinked:
        return { label: t('soloist.notLinked'), hint: t('soloist.notLinkedHint', { device: deviceName }), tone: 'warn' }
      case SoloistStatus.SoloistNotFound:
        return { label: t('soloist.missing'), hint: t('soloist.missingHint'), tone: 'warn' }
      case SoloistStatus.SoloistKeyMissing:
        return { label: t('soloist.keyMissing'), hint: t('soloist.keyMissingHint'), tone: 'warn' }
      case SoloistStatus.SoloistFailed:
        return { label: t('soloist.failed'), hint: t('soloist.failedHint'), tone: 'warn' }
      default:
        return { label: t('soloist.starting'), tone: 'pending' }
    }
  })
}
