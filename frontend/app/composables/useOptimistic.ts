export function useOptimistic<T>(confirmed: () => T, holdMs = 2000) {
  const pending = shallowRef<{ value: T } | null>(null)
  let timer: ReturnType<typeof setTimeout> | undefined

  const value = computed<T>(() => (pending.value ? pending.value.value : confirmed()))

  function release() {
    clearTimeout(timer)
    pending.value = null
  }

  function hold(next: T) {
    clearTimeout(timer)
    pending.value = { value: next }
    timer = setTimeout(release, holdMs)
  }

  watch(confirmed, (next) => {
    if (pending.value?.value === next) release()
  })

  onScopeDispose(release)

  return { value, hold, release }
}
