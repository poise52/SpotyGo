import { describe, expect, it, vi } from 'vitest'
import { toast } from 'vue-sonner'
import { useCommand } from '~/composables/useCommand'
import { translate } from '~/composables/useI18n'

describe('useCommand', () => {
  it('reports success quietly', async () => {
    await expect(useCommand()(async () => 'done')).resolves.toBe(true)
    expect(toast.error).not.toHaveBeenCalled()
    expect(toast.info).not.toHaveBeenCalled()
  })

  it.each([
    ['playback source cannot be changed while a jam is active', 'toast.jamBlocksPlayback'],
    ['GET /me/tracks returned 429: Too many requests', 'toast.throttled'],
    ['soloist is not linked to a spotify account', 'soloist.notLinked'],
  ] as const)('explains "%s" without an alarm', async (reason, key) => {
    await expect(useCommand()(() => Promise.reject(reason), 'toast.playFailed')).resolves.toBe(false)
    expect(vi.mocked(toast.info).mock.calls[0]?.[0]).toBe(translate('en', key))
    expect(toast.error).not.toHaveBeenCalled()
  })

  it('is silent about a cancelled command', async () => {
    await expect(useCommand()(() => Promise.reject('start playback: context canceled'), 'toast.playFailed')).resolves.toBe(false)
    expect(toast.error).not.toHaveBeenCalled()
  })

  it('shows the reason of any other failure', async () => {
    const run = useCommand()
    await run(() => Promise.reject(new Error('broken')), 'toast.playFailed')
    await run(() => Promise.reject(new Error('broken')))
    expect(toast.error).toHaveBeenNthCalledWith(1, translate('en', 'toast.playFailed', { err: 'Error: broken' }))
    expect(toast.error).toHaveBeenNthCalledWith(2, 'Error: broken')
  })
})
