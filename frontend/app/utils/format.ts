import type { Artist } from '~/bindings/spotygo/internal/domain/models'
import { resolveLocale, translate, useI18n } from '~/composables/useI18n'

export function formatDuration(ms: number): string {
  if (!ms || ms < 0) return '0:00'
  const totalSeconds = Math.floor(ms / 1000)
  const minutes = Math.floor(totalSeconds / 60)
  const seconds = totalSeconds % 60
  return `${minutes}:${seconds.toString().padStart(2, '0')}`
}

export function formatArtists(artists?: Artist[], fallback?: string): string {
  if (!artists || artists.length === 0) {
    if (fallback !== undefined) return fallback
    try {
      const { t } = useI18n()
      return t('common.unknownArtist')
    } catch {
      return translate(resolveLocale(), 'common.unknownArtist')
    }
  }
  return artists.map((a) => a.name).filter(Boolean).join(', ')
}
