export type RightPanelMode = 'none' | 'nowPlaying' | 'queue'

export function useRightPanel() {
  const rightPanel = ref<RightPanelMode>('none')
  const queueOpen = computed(() => rightPanel.value === 'queue')
  const nowPlayingOpen = computed(() => rightPanel.value === 'nowPlaying')

  function show(mode: RightPanelMode) {
    rightPanel.value = mode
  }

  function toggle(mode: RightPanelMode) {
    rightPanel.value = rightPanel.value === mode ? 'none' : mode
  }

  return {
    rightPanel,
    queueOpen,
    nowPlayingOpen,
    showRightPanel: show,
    openQueue: () => show('queue'),
    closeRightPanel: () => show('none'),
    toggleQueue: () => toggle('queue'),
    toggleNowPlaying: () => toggle('nowPlaying'),
  }
}
