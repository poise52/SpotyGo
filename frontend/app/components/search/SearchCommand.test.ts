import { flushPromises, mount } from '@vue/test-utils'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { SearchResult } from '~/bindings/spotygo/internal/domain/models'
import * as LibraryService from '~/bindings/spotygo/internal/service/libraryservice'
import SearchCommand from '~/components/search/SearchCommand.vue'
import { translate } from '~/composables/useI18n'
import { deferred, track } from '~~/tests/backend'

vi.mock('~/bindings/spotygo/internal/service/libraryservice')
vi.mock('~/bindings/spotygo/internal/service/playerservice')
vi.mock('~/components/ui/command', () => {
  const plain = { template: '<div><slot /></div>' }
  return {
    CommandDialog: { props: ['open'], template: '<div v-if="open"><slot /></div>' },
    CommandGroup: plain,
    CommandItem: plain,
    CommandList: plain,
    CommandSeparator: plain,
  }
})

const NOTHING = translate('en', 'search.noResults')

function found(...names: string[]) {
  return new SearchResult({ tracks: names.map((name) => track(name, { name })), albums: [], artists: [], playlists: [] })
}

describe('SearchCommand', () => {
  beforeEach(() => {
    vi.useFakeTimers()
    vi.mocked(LibraryService.GetLikedStates).mockResolvedValue({})
    vi.mocked(LibraryService.Search).mockImplementation((async (query: string) => found(`${query} song`)) as never)
  })

  it('never says "nothing found" about a text it has not searched', async () => {
    const wrapper = mount(SearchCommand, { props: { open: true } })
    await wrapper.get('input').setValue('queen')
    await wrapper.get('input').trigger('keydown', { key: 'Enter' })
    expect(wrapper.emitted('update:open')).toEqual([[false]])
    await wrapper.setProps({ open: false })
    await vi.advanceTimersByTimeAsync(5000)

    await wrapper.setProps({ open: true })
    await vi.advanceTimersByTimeAsync(5000)
    await flushPromises()
    expect(wrapper.text()).not.toContain(NOTHING)
  })

  it('never shows the songs of another text', async () => {
    const wrapper = mount(SearchCommand, { props: { open: true } })
    await wrapper.get('input').setValue('abba')
    await vi.advanceTimersByTimeAsync(300)
    expect(wrapper.text()).toContain('abba song')
    await wrapper.get('input').setValue('queen')
    await wrapper.get('input').trigger('keydown', { key: 'Enter' })
    await wrapper.setProps({ open: false })
    await wrapper.setProps({ open: true })
    await vi.advanceTimersByTimeAsync(5000)
    await flushPromises()
    expect(wrapper.text()).not.toContain('abba song')
  })

  it('keeps waiting when the answer to the previous text arrives', async () => {
    const slow = deferred<SearchResult>()
    vi.mocked(LibraryService.Search).mockReturnValueOnce(slow.promise as never)
    const wrapper = mount(SearchCommand, { props: { open: true } })
    await wrapper.get('input').setValue('qx')
    await vi.advanceTimersByTimeAsync(280)
    await wrapper.get('input').setValue('queen')
    slow.resolve(found())
    await flushPromises()
    expect(wrapper.text()).not.toContain(NOTHING)
  })
})
