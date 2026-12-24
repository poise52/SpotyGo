const THUMBNAIL_VARIANTS: ReadonlyArray<readonly [RegExp, string]> = [
  [/^(https:\/\/mosaic\.scdn\.co)\/(?:300|640)\//, '$1/60/'],
  [/\/image\/ab67616d0000(?:1e02|b273)/, '/image/ab67616d00004851'],
  [/\/image\/ab6761610000(?:5174|e5eb)/, '/image/ab6761610000f178'],
]

export function thumbnailUrl(url: string): string {
  const variant = THUMBNAIL_VARIANTS.find(([pattern]) => pattern.test(url))
  return variant ? url.replace(...variant) : url
}

export function largeCoverUrl(url: string): string {
  return url.replace(/\/image\/ab67616d0000(?:4851|1e02)/, '/image/ab67616d0000b273')
}
