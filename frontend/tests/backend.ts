import { Track, TrackPage } from '~/bindings/spotygo/internal/domain/models'

export function track(id: string, details: Partial<Track> = {}): Track {
  return new Track({ id, uri: `spotify:track:${id}`, name: `Track ${id}`, artists: [], durationMs: 1000, ...details })
}

export function trackPage(items: Track[], total: number, offset: number, limit: number): TrackPage {
  return new TrackPage({ items, total, offset, limit })
}

export function deferred<T>() {
  let resolve!: (value: T) => void
  let reject!: (reason: unknown) => void
  const promise = new Promise<T>((onResolve, onReject) => {
    resolve = onResolve
    reject = onReject
  })
  return { promise, resolve, reject }
}
