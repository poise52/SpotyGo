export function useLikeLookup(tracks: () => Array<string | undefined>) {
  const libraryStore = useLibraryStore()
  const uris = computed(() => tracks().filter(Boolean).join(' '))

  watch(
    uris,
    (next) => {
      if (next) void libraryStore.checkUnknownLikes(next.split(' '))
    },
    { immediate: true },
  )
}
