import * as fc from 'fast-check'
import { describe, expect, it, vi } from 'vitest'
import { formatTrackCountForLocale, resolveLocale, translate } from '~/composables/useI18n'

describe('translate', () => {
  it('shows any value exactly as it is', async () => {
    await fc.assert(fc.property(fc.string(), (name) => {
      expect(translate('en', 'toast.signedIn', { name })).toBe(translate('en', 'toast.signedIn').split('{name}').join(name))
    }))
  })

  it.each(['A$$AP Rocky', '$&', "$'", '$`'])('keeps the dollar signs of %s', (name) => {
    expect(translate('en', 'toast.signedIn', { name })).toContain(name)
  })
})

describe('translate without a value', () => {
  it('leaves the place empty of guesses', () => {
    expect(translate('en', 'toast.signedIn', { other: 'x' })).toBe(translate('en', 'toast.signedIn'))
  })
})

describe('formatTrackCountForLocale', () => {
  it('follows the rules of the language', () => {
    const russian = new Intl.PluralRules('ru')
    const forms: Record<string, string> = { one: 'трек', few: 'трека', many: 'треков' }
    for (let count = 0; count <= 1200; count++) {
      expect(formatTrackCountForLocale('ru', count)).toBe(`${count} ${forms[russian.select(count)]}`)
      expect(formatTrackCountForLocale('en', count)).toBe(count === 1 ? '1 track' : `${count} tracks`)
    }
  })
})

describe('resolveLocale', () => {
  it.each([
    ['ru', 'en-US', 'ru'],
    ['en', 'ru-RU', 'en'],
    ['auto', 'ru-RU', 'ru'],
    ['auto', 'de-DE', 'en'],
    [undefined, 'RU', 'ru'],
  ])('setting %s with system %s gives %s', (setting, system, locale) => {
    vi.stubGlobal('navigator', { language: system })
    expect(resolveLocale(setting)).toBe(locale)
  })
})
