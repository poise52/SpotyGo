import * as fc from 'fast-check'
import { describe, expect, it, vi } from 'vitest'
import { useTrackPager } from '~/composables/library/useTrackPager'
import { deferred, track, trackPage } from '~~/tests/backend'
import type { TrackPage } from '~/bindings/spotygo/internal/domain/models'

function playlist(size: number) {
  const items = Array.from({ length: size }, (_, index) => track(String(index)))
  return {
    items,
    load: (limit: number) => async (offset: number) => trackPage(items.slice(offset, offset + limit), items.length, offset, limit),
  }
}

describe('useTrackPager', () => {
  it('collects every track once for any page size', async () => {
    await fc.assert(fc.asyncProperty(fc.nat(60), fc.integer({ min: 1, max: 20 }), async (size, limit) => {
      const { items, load } = playlist(size)
      const seen: string[] = []
      const pager = useTrackPager((page) => seen.push(...page.map((entry) => entry.uri)))
      await pager.open(load(limit))
      for (let page = 0; page < size; page++) await pager.loadMoreTracks()
      const uris = items.map((entry) => entry.uri)
      expect(pager.tracks.value.map((entry) => entry.uri)).toEqual(uris)
      expect(seen).toEqual(uris)
      expect(pager.totalTracks.value).toBe(size)
    }))
  })

  it('skips nothing when tracks are removed between and during the pages', async () => {
    const actions = fc.array(fc.oneof(fc.constant('more' as const), fc.nat(30)), { maxLength: 12 })
    await fc.assert(fc.asyncProperty(fc.scheduler(), actions, async (network, steps) => {
      const { items } = playlist(30)
      const pager = useTrackPager(() => undefined)
      await pager.open(async (offset) => trackPage(items.slice(offset, offset + 5), items.length, offset, 5))
      await pager.open(async (offset) => {
        if (offset > 0) await network.schedule(Promise.resolve())
        const page = trackPage(items.slice(offset, offset + 5), items.length, offset, 5)
        if (offset > 0) await network.schedule(Promise.resolve())
        return page
      })
      const { task } = network.scheduleSequence(steps.map((step) => async () => {
        if (step === 'more') {
          void pager.loadMoreTracks()
          return
        }
        const victim = pager.tracks.value[step % Math.max(1, pager.tracks.value.length)]
        if (!victim) return
        items.splice(items.findIndex((entry) => entry.uri === victim.uri), 1)
        pager.remove(victim.uri)
      }))
      await network.waitFor(task)
      await network.waitIdle()

      const shown = pager.tracks.value.map((entry) => entry.uri)
      expect(shown).toEqual(items.slice(0, shown.length).map((entry) => entry.uri))
      expect(pager.totalTracks.value).toBe(items.length)
    }), { numRuns: 400 })
  })

  it('removes every copy of a track, as Spotify does', async () => {
    const pager = useTrackPager(() => undefined)
    const items = ['a', 'b', 'a', 'c'].map((id) => track(id))
    await pager.open(async (offset) => trackPage(items, 4, offset, 50))
    expect(pager.remove('spotify:track:a')).toBe(2)
    expect(pager.tracks.value.map((entry) => entry.id)).toEqual(['b', 'c'])
    expect(pager.totalTracks.value).toBe(2)
    expect(pager.remove('spotify:track:a')).toBe(0)
  })

  it('forgets a page of the list that was left', async () => {
    const slow = deferred<TrackPage>()
    const pager = useTrackPager(() => undefined)
    const left = pager.open(() => slow.promise)
    await pager.open(async (offset) => trackPage([track('new')], 1, offset, 50))
    slow.resolve(trackPage([track('old')], 1, 0, 50))
    await expect(left).resolves.toBe(false)
    expect(pager.tracks.value.map((entry) => entry.id)).toEqual(['new'])
  })

  it('reports a failed first page and survives a failed next one', async () => {
    const pager = useTrackPager(() => undefined)
    await expect(pager.open(() => Promise.reject(new Error('403')))).rejects.toThrow('403')
    expect(pager.loadingTracks.value).toBe(false)

    const load = vi.fn(async (offset: number) => trackPage([track(String(offset))], 3, offset, 1))
    await pager.open(load)
    load.mockRejectedValueOnce(new Error('offline'))
    await pager.loadMoreTracks()
    expect(pager.loadingMoreTracks.value).toBe(false)
    await pager.loadMoreTracks()
    expect(pager.tracks.value.map((entry) => entry.id)).toEqual(['0', '1'])
  })
})
