import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { effectScope, nextTick, ref } from 'vue'
import { useOptimistic } from '~/composables/useOptimistic'

describe('useOptimistic', () => {
  const scope = effectScope()
  const confirmed = ref(1)

  beforeEach(() => {
    vi.useFakeTimers()
    confirmed.value = 1
  })

  afterEach(() => vi.clearAllTimers())

  function setup() {
    return scope.run(() => useOptimistic(() => confirmed.value, 2000))!
  }

  it('shows the choice until it is confirmed', async () => {
    const { value, hold } = setup()
    hold(5)
    confirmed.value = 3
    await nextTick()
    expect(value.value).toBe(5)

    confirmed.value = 5
    await nextTick()
    confirmed.value = 7
    expect(value.value).toBe(7)
  })

  it('gives up when nobody confirms', () => {
    const { value, hold } = setup()
    hold(5)
    vi.advanceTimersByTime(1500)
    hold(6)
    vi.advanceTimersByTime(1500)
    expect(value.value).toBe(6)
    vi.advanceTimersByTime(500)
    expect(value.value).toBe(1)
  })

  it('returns at once after a refusal', () => {
    const { value, hold, release } = setup()
    hold(5)
    release()
    expect(value.value).toBe(1)
  })

  it('leaves no timer behind', () => {
    const own = effectScope()
    own.run(() => useOptimistic(() => confirmed.value).hold(5))
    own.stop()
    expect(vi.getTimerCount()).toBe(0)
  })
})
