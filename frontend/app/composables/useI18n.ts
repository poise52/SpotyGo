import { en, type MessageKey } from '~/locales/en'
import { ru } from '~/locales/ru'

export type Locale = 'en' | 'ru'
export type LanguageSetting = 'auto' | 'en' | 'ru'

export function resolveLocale(setting?: string): Locale {
  if (setting === 'ru' || setting === 'en') return setting
  if (typeof navigator !== 'undefined' && navigator.language?.toLowerCase().startsWith('ru')) {
    return 'ru'
  }
  return 'en'
}

export function translate(
  locale: Locale,
  key: MessageKey,
  params?: Record<string, string | number>,
): string {
  const dict = locale === 'ru' ? ru : en
  let text: string = dict[key]
  if (params) {
    for (const [k, v] of Object.entries(params)) {
      text = text.replaceAll(`{${k}}`, String(v))
    }
  }
  return text
}

export function formatTrackCountForLocale(locale: Locale, n: number): string {
  if (locale === 'ru') {
    const abs = Math.abs(n) % 100
    const mod10 = abs % 10
    if (abs > 10 && abs < 20) return `${n} треков`
    if (mod10 === 1) return `${n} трек`
    if (mod10 >= 2 && mod10 <= 4) return `${n} трека`
    return `${n} треков`
  }
  return n === 1 ? '1 track' : `${n} tracks`
}

export function useI18n() {
  const settingsStore = useSettingsStore()
  const locale = computed<Locale>(() => resolveLocale(settingsStore.settings.language))

  function t(key: MessageKey, params?: Record<string, string | number>): string {
    return translate(locale.value, key, params)
  }

  function formatTrackCount(n: number): string {
    return formatTrackCountForLocale(locale.value, n)
  }

  return {
    locale,
    t,
    formatTrackCount,
  }
}
