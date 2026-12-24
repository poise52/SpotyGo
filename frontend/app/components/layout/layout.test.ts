import { mount } from '@vue/test-utils'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { nextTick } from 'vue'
import * as LibraryService from '~/bindings/spotygo/internal/service/libraryservice'
import AppSidebar from '~/components/layout/AppSidebar.vue'
import TopBar from '~/components/layout/TopBar.vue'
import { useLibraryStore } from '~/stores/library'

vi.mock('~/bindings/spotygo/internal/service/libraryservice')
vi.mock('~/bindings/spotygo/internal/service/playerservice')
vi.mock('~/bindings/spotygo/internal/service/authservice')
vi.mock('~/bindings/spotygo/internal/service/settingsservice')
vi.mock('~/bindings/spotygo/internal/service/systemservice')

describe('AppSidebar', () => {
  beforeEach(async () => {
    localStorage.clear()
    vi.mocked(LibraryService.GetPlaylists).mockResolvedValue([
      { id: 'p', uri: 'spotify:playlist:p', name: 'Mix', trackCount: 2, canEdit: true, imageUrl: 'https://i.scdn.co/p' },
    ])
    vi.mocked(LibraryService.GetLibraryAlbums).mockResolvedValue([{ id: 'a', uri: 'spotify:album:a', name: 'Album' }])
    vi.mocked(LibraryService.GetLibraryArtists).mockResolvedValue([{ id: 'x', uri: 'spotify:artist:x', name: 'Artist' }])
    vi.mocked(LibraryService.GetPlaylistTracks).mockResolvedValue({ items: [], total: 0, offset: 0, limit: 50 })
    await useLibraryStore().loadLibrary()
  })

  it('keeps every entry reachable when it is collapsed', async () => {
    const wrapper = mount(AppSidebar)
    expect(wrapper.text()).toContain('Playlist · 2 tracks')
    expect(wrapper.findAll('[role="tab"]')).toHaveLength(4)

    await wrapper.get('[aria-label="Collapse Your Library"]').trigger('click')
    expect(wrapper.text()).toBe('')
    expect(wrapper.findAll('[role="tab"]')).toHaveLength(0)
    const names = wrapper.findAll('button').map((button) => button.attributes('aria-label'))
    expect(names).toEqual(['Open Your Library', 'Liked Songs', 'Mix', 'Album', 'Artist'])

    await wrapper.get('[aria-label="Mix"]').trigger('click')
    expect(useLibraryStore().activePlaylist?.id).toBe('p')
    expect(wrapper.get('[aria-label="Mix"]').attributes('aria-current')).toBe('page')
  })

  it('stays collapsed the next time', async () => {
    await mount(AppSidebar).get('[aria-label="Collapse Your Library"]').trigger('click')
    await nextTick()
    const again = mount(AppSidebar)
    await again.get('[aria-label="Open Your Library"]').trigger('click')
    expect(again.text()).toContain('Mix')
  })
})

describe('TopBar', () => {
  it('has separate buttons for search and playlists', async () => {
    const wrapper = mount(TopBar)
    await wrapper.get('[aria-label="Browse playlists"]').trigger('click')
    expect(useLibraryStore().activeView).toBe('browse')
    expect(wrapper.emitted('openSearch')).toBeUndefined()
    expect(wrapper.get('[aria-label="Browse playlists"]').attributes('aria-pressed')).toBe('true')

    await wrapper.get('[aria-label="Open search"]').trigger('click')
    expect(wrapper.emitted('openSearch')).toHaveLength(1)
  })
})
