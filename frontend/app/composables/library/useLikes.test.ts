import * as fc from 'fast-check'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { toast } from 'vue-sonner'
import * as LibraryService from '~/bindings/spotygo/internal/service/libraryservice'
import { useLikes } from '~/composables/library/useLikes'
import { deferred, track } from '~~/tests/backend'

vi.mock('~/bindings/spotygo/internal/service/libraryservice')

const SONG = 'spotify:track:song'

describe('useLikes', () => {
  beforeEach(() => {
    vi.mocked(LibraryService.GetLikedStates).mockResolvedValue({})
    vi.mocked(LibraryService.SetLiked).mockResolvedValue(undefined)
  })

  it('always ends with what Spotify has saved', async () => {
    const actions = fc.array(fc.constantFrom('toggle', 'check'), { minLength: 1, maxLength: 7 })
    await fc.assert(fc.asyncProperty(fc.scheduler(), actions, fc.boolean(), fc.func(fc.boolean()), async (network, steps, initial, refuses) => {
      let liked = initial
      let writes = 0
      vi.mocked(LibraryService.GetLikedStates).mockImplementation((async () => {
        await network.schedule(Promise.resolve(), 'request')
        const answer = { [SONG]: liked }
        await network.schedule(Promise.resolve(), 'answer')
        return answer
      }) as unknown as typeof LibraryService.GetLikedStates)
      vi.mocked(LibraryService.SetLiked).mockImplementation((async (_: string, next: boolean) => {
        await network.schedule(Promise.resolve(), 'request')
        const refused = refuses(++writes)
        if (!refused) liked = next
        await network.schedule(Promise.resolve(), 'answer')
        if (refused) throw new Error('refused')
      }) as unknown as typeof LibraryService.SetLiked)

      const likes = useLikes()
      likes.likedMap.value = { [SONG]: initial }
      const { task } = network.scheduleSequence(steps.map((step) => async () => {
        void (step === 'toggle' ? likes.toggleLike(SONG) : likes.checkLiked([SONG]))
      }))
      await network.waitFor(task)
      await network.waitIdle()
      expect(likes.likedMap.value[SONG]).toBe(liked)
    }), { numRuns: 500 })
  })

  it('answers the click at once', () => {
    const likes = useLikes()
    void likes.toggleLike(SONG)
    expect(likes.likedMap.value[SONG]).toBe(true)
    void likes.toggleLike('')
    expect(LibraryService.SetLiked).toHaveBeenCalledExactlyOnceWith(SONG, true)
  })

  it('does not blink when an old answer arrives while saving', async () => {
    const saving = deferred<void>()
    vi.mocked(LibraryService.SetLiked).mockReturnValue(saving.promise as never)
    vi.mocked(LibraryService.GetLikedStates).mockResolvedValue({ [SONG]: false })
    const likes = useLikes()
    const click = likes.toggleLike(SONG)
    await likes.checkLiked([SONG])
    expect(likes.likedMap.value[SONG]).toBe(true)
    saving.resolve()
    await click
    expect(likes.likedMap.value[SONG]).toBe(true)
  })

  it('takes the click back after a refusal', async () => {
    vi.mocked(LibraryService.SetLiked).mockRejectedValue(new Error('403'))
    const likes = useLikes()
    await likes.toggleLike(SONG)
    expect(likes.likedMap.value[SONG]).toBe(false)
    expect(toast.error).toHaveBeenCalledOnce()
    expect(toast.success).not.toHaveBeenCalled()
  })

  it('asks only about unknown tracks and only once', async () => {
    const likes = useLikes()
    likes.markLiked([track('known')])
    await likes.checkUnknownLikes(['spotify:track:known', '', SONG, SONG])
    expect(LibraryService.GetLikedStates).toHaveBeenCalledExactlyOnceWith([SONG])
    await likes.checkUnknownLikes(['spotify:track:known'])
    expect(LibraryService.GetLikedStates).toHaveBeenCalledOnce()
  })

  it('keeps the known likes when Spotify is silent', async () => {
    vi.mocked(LibraryService.GetLikedStates).mockRejectedValue(new Error('429'))
    const likes = useLikes()
    likes.markLiked([track('known')])
    await likes.checkLiked(['spotify:track:known'])
    expect(likes.likedMap.value).toEqual({ 'spotify:track:known': true })
  })
})
