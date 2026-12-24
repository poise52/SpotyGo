import { describe, expect, it } from 'vitest'
import { largeCoverUrl, thumbnailUrl } from '~/utils/cover'

const COVER = 'https://i.scdn.co/image/ab67616d'
const ARTIST = 'https://i.scdn.co/image/ab676161'

describe('cover sizes', () => {
  it.each([
    [`${COVER}00001e02aa`, `${COVER}00004851aa`],
    [`${COVER}0000b273aa`, `${COVER}00004851aa`],
    [`${ARTIST}00005174aa`, `${ARTIST}0000f178aa`],
    ['https://mosaic.scdn.co/640/aa', 'https://mosaic.scdn.co/60/aa'],
    ['https://example.com/cover.jpg', 'https://example.com/cover.jpg'],
  ])('thumbnail of %s', (url, thumbnail) => {
    expect(thumbnailUrl(url)).toBe(thumbnail)
    expect(thumbnailUrl(thumbnail)).toBe(thumbnail)
  })

  it('returns to the large cover from any size', () => {
    for (const size of ['00001e02', '00004851', '0000b273']) {
      expect(largeCoverUrl(`${COVER}${size}aa`)).toBe(`${COVER}0000b273aa`)
    }
  })
})
