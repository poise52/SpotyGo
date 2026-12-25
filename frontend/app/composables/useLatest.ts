export function useLatest() {
  let current = 0

  function claim(): () => boolean {
    const mine = ++current
    return () => mine === current
  }

  function cancel() {
    current += 1
  }

  return { claim, cancel }
}
