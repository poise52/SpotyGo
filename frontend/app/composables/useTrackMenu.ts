import type { Directive } from 'vue'
import type { Track } from '~/bindings/spotygo/internal/domain/models'

export interface TrackMenuTarget {
  track: Track
  playlistUri?: string
  canRemoveFromPlaylist?: boolean
}

const bindings = new WeakMap<HTMLElement, TrackMenuTarget>()
const hit = shallowRef<TrackMenuTarget | null>(null)
const target = shallowRef<TrackMenuTarget | null>(null)

function selectTarget(event: Event) {
  if (event.currentTarget instanceof HTMLElement) {
    hit.value = bindings.get(event.currentTarget) ?? null
  }
}

export const vTrackMenu: Directive<HTMLElement, TrackMenuTarget> = {
  mounted(element, { value }) {
    bindings.set(element, value)
    element.addEventListener('contextmenu', selectTarget)
  },
  updated(element, { value }) {
    bindings.set(element, value)
  },
}

export function useTrackMenu() {
  function reset() {
    hit.value = null
  }

  function confirm(event: Event) {
    if (hit.value) target.value = hit.value
    else event.stopPropagation()
  }

  return { target: shallowReadonly(target), reset, confirm }
}
