import * as fc from 'fast-check'
import { describe, expect, it } from 'vitest'
import { formatArtists, formatDuration } from '~/utils/format'

describe('formatDuration', () => {
  it('can be read back to the same second', async () => {
    await fc.assert(fc.property(fc.integer({ min: 0, max: 86_400_000 }), (ms) => {
      const text = formatDuration(ms)
      expect(text).toMatch(/^\d+:[0-5]\d$/)
      const [minutes, seconds] = text.split(':').map(Number)
      expect(minutes! * 60 + seconds!).toBe(Math.floor(ms / 1000))
    }))
  })

  it.each([-1, 0, Number.NaN])('shows zero for %s', (ms) => {
    expect(formatDuration(ms)).toBe('0:00')
  })
})

describe('formatArtists', () => {
  it('joins the known names', () => {
    const artists = ['A', '', 'B'].map((name) => ({ id: name, uri: name, name }))
    expect(formatArtists(artists)).toBe('A, B')
  })

  it('names a missing artist', () => {
    expect(formatArtists([])).toBe('Unknown artist')
    expect(formatArtists(undefined, '')).toBe('')
  })
})
