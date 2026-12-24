import { thumbnailUrl } from '~/utils/cover'

const SAMPLE_SIZE = 16
const FALLBACK_COLOR = 'rgb(56 56 56)'
const NEUTRAL_WEIGHT = 8
const MIN_PEAK = 90
const MAX_PEAK = 165

async function sampleCover(url: string): Promise<string> {
  const image = new Image()
  image.crossOrigin = 'anonymous'
  image.src = url
  await image.decode()

  const canvas = document.createElement('canvas')
  canvas.width = SAMPLE_SIZE
  canvas.height = SAMPLE_SIZE
  const context = canvas.getContext('2d')
  if (!context) return FALLBACK_COLOR
  context.drawImage(image, 0, 0, SAMPLE_SIZE, SAMPLE_SIZE)
  const { data } = context.getImageData(0, 0, SAMPLE_SIZE, SAMPLE_SIZE)

  let [red, green, blue, total] = [0, 0, 0, 0]
  for (let offset = 0; offset < data.length; offset += 4) {
    const [r = 0, g = 0, b = 0] = data.subarray(offset, offset + 3)
    const weight = Math.max(r, g, b) - Math.min(r, g, b) + NEUTRAL_WEIGHT
    red += r * weight
    green += g * weight
    blue += b * weight
    total += weight
  }

  const peak = Math.max(red, green, blue, 1) / total
  const scale = Math.min(MAX_PEAK, Math.max(MIN_PEAK, peak)) / peak / total
  return `rgb(${[red, green, blue].map((channel) => Math.round(channel * scale)).join(' ')})`
}

export function useCoverColor(url: Ref<string>) {
  const color = ref(FALLBACK_COLOR)

  watch(
    url,
    async (next) => {
      const sampled = next ? await sampleCover(thumbnailUrl(next)).catch(() => FALLBACK_COLOR) : FALLBACK_COLOR
      if (url.value === next) color.value = sampled
    },
    { immediate: true },
  )

  return color
}
