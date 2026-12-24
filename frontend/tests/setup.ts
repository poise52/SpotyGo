import { enableAutoUnmount } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import { afterEach, beforeEach, vi } from 'vitest'

vi.mock('@wailsio/runtime', async () => ({
  Call: { ByID: vi.fn() },
  Create: await import('../node_modules/@wailsio/runtime/dist/create.js'),
  Events: { On: vi.fn(() => () => undefined) },
}))

vi.mock('vue-sonner', () => ({
  toast: { success: vi.fn(), error: vi.fn(), info: vi.fn() },
}))

globalThis.ResizeObserver ??= class {
  observe() {}
  unobserve() {}
  disconnect() {}
}

beforeEach(() => {
  setActivePinia(createPinia())
})

afterEach(() => {
  vi.useRealTimers()
  vi.clearAllMocks()
})

enableAutoUnmount(afterEach)
