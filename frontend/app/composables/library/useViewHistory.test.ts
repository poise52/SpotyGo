import * as fc from 'fast-check'
import { describe, expect, it, vi } from 'vitest'
import { type HistoryEntry, useViewHistory } from '~/composables/library/useViewHistory'

const LIMIT = 50

const entry = fc.oneof(
  fc.constantFrom<HistoryEntry>({ view: 'home' }, { view: 'liked' }),
  fc.nat(5).map((id): HistoryEntry => ({ view: 'search', query: String(id) })),
)

describe('useViewHistory', () => {
  it('behaves like the history of a browser', async () => {
    const step = fc.oneof(entry, fc.constantFrom('back' as const, 'forward' as const))
    await fc.assert(fc.property(fc.array(step, { maxLength: 150 }), (steps) => {
      const apply = vi.fn()
      const views = useViewHistory(apply)
      let expected: HistoryEntry[] = []
      let position = -1
      for (const action of steps) {
        if (action === 'back' || action === 'forward') {
          const target = position + (action === 'back' ? -1 : 1)
          apply.mockClear()
          if (action === 'back') views.goBack()
          else views.goForward()
          if (expected[target]) {
            position = target
            expect(apply).toHaveBeenCalledExactlyOnceWith(expected[position])
          } else {
            expect(apply).not.toHaveBeenCalled()
          }
        } else {
          views.pushHistory(action)
          if (JSON.stringify(expected[position]) !== JSON.stringify(action)) {
            expected = [...expected.slice(0, position + 1), action].slice(-LIMIT)
            position = expected.length - 1
          }
        }
        expect(views.history.value).toEqual(expected)
        expect(views.canGoBack.value).toBe(position > 0)
        expect(views.canGoForward.value).toBe(position < expected.length - 1)
      }
    }))
  })

  it('remembers a limited number of pages', () => {
    const views = useViewHistory(() => undefined)
    for (let page = 0; page < LIMIT + 10; page++) views.pushHistory({ view: 'search', query: String(page) })
    expect(views.history.value).toHaveLength(LIMIT)
    expect(views.history.value.at(-1)?.query).toBe(String(LIMIT + 9))
    expect(views.canGoForward.value).toBe(false)
  })

  it('returns to the same place in another window', () => {
    const source = useViewHistory(() => undefined)
    source.pushHistory({ view: 'home' })
    source.pushHistory({ view: 'liked' })
    source.goBack()

    const apply = vi.fn()
    const target = useViewHistory(apply)
    target.restoreHistory(JSON.parse(JSON.stringify(source.saveHistory())))
    expect(apply).toHaveBeenCalledExactlyOnceWith({ view: 'home' })
    expect(target.canGoForward.value).toBe(true)
  })
})
