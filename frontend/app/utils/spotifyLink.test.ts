import * as fc from 'fast-check'
import { describe, expect, it } from 'vitest'
import { playlistUriFromLink, trackShareUrl } from '~/utils/spotifyLink'
import { track } from '~~/tests/backend'

const ALPHABET = [...'ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789']
const spotifyId = fc.array(fc.constantFrom(...ALPHABET), { minLength: 22, maxLength: 22 }).map((chars) => chars.join(''))

describe('playlistUriFromLink', () => {
  it('reads every form of a playlist link', async () => {
    await fc.assert(fc.property(spotifyId, (id) => {
      for (const link of [
        `spotify:playlist:${id}`,
        `https://open.spotify.com/playlist/${id}`,
        `https://open.spotify.com/intl-ru/playlist/${id}?si=abc`,
      ]) {
        expect(playlistUriFromLink(` ${link} `)).toBe(`spotify:playlist:${id}`)
      }
    }))
  })

  it('ignores other links and damaged numbers', async () => {
    await fc.assert(fc.property(spotifyId, (id) => {
      for (const text of [
        id,
        `spotify:album:${id}`,
        `https://open.spotify.com/track/${id}`,
        `spotify:playlist:${id}x`,
        `spotify:playlist:${id.slice(1)}`,
      ]) {
        expect(playlistUriFromLink(text)).toBe('')
      }
    }))
  })
})

describe('trackShareUrl', () => {
  it('works without a separate number', () => {
    expect(trackShareUrl(track('abc'))).toBe('https://open.spotify.com/track/abc')
    expect(trackShareUrl(track('abc', { id: '' }))).toBe('https://open.spotify.com/track/abc')
    expect(trackShareUrl(track('', { uri: '' }))).toBe('')
  })
})
