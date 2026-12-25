import { flushPromises, mount } from '@vue/test-utils'
import { expect, it, vi } from 'vitest'
import * as LibraryService from '~/bindings/spotygo/internal/service/libraryservice'
import * as PlayerService from '~/bindings/spotygo/internal/service/playerservice'
import HomeView from '~/components/home/HomeView.vue'
import { translate } from '~/composables/useI18n'
import { track, trackPage } from '~~/tests/backend'

vi.mock('~/bindings/spotygo/internal/service/libraryservice')
vi.mock('~/bindings/spotygo/internal/service/playerservice')

it('plays the liked songs from their tile', async () => {
  vi.mocked(LibraryService.GetLikedStates).mockResolvedValue({})
  vi.mocked(LibraryService.GetLikedTracks).mockResolvedValue(trackPage([track('a')], 1, 0, 50))
  const wrapper = mount(HomeView)
  await wrapper.get(`button[aria-label="${translate('en', 'common.play')}"]`).trigger('click')
  await flushPromises()
  expect(PlayerService.PlayTracks).toHaveBeenCalledExactlyOnceWith([track('a')], '', 'spotify:collection:tracks')
})
