import { describe, expect, it } from 'vitest'
import { en } from '~/locales/en'
import { ru } from '~/locales/ru'

const sources = import.meta.glob<string>(['../**/*.{ts,vue}', '!../**/*.test.ts', '!../{bindings,locales}/**'], {
  query: '?raw',
  import: 'default',
  eager: true,
})

function placeholders(text: string): string[] {
  return [...text.matchAll(/\{(\w+)\}/g)].map((match) => match[1]!).sort()
}

describe('messages', () => {
  const english: Record<string, string> = en
  const russian: Record<string, string> = ru

  it('exist in both languages', () => {
    expect(Object.keys(russian).sort()).toEqual(Object.keys(english).sort())
    for (const [key, text] of [...Object.entries(english), ...Object.entries(russian)]) {
      expect(text.trim(), key).not.toBe('')
    }
  })

  it('take the same values in both languages', () => {
    for (const [key, text] of Object.entries(english)) {
      expect(placeholders(russian[key]!), key).toEqual(placeholders(text))
    }
  })

  it('are all used', () => {
    const code = Object.values(sources).join('\n')
    expect(code).toContain('<script setup')
    expect(Object.keys(english).filter((key) => !code.includes(`'${key}'`))).toEqual([])
  })
})
