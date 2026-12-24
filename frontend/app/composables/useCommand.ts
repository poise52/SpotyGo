import type { MessageKey } from '~/locales/en'

export function useCommand() {
  const report = useFailureToast()

  return async function run(action: () => Promise<unknown>, failureKey?: MessageKey): Promise<boolean> {
    try {
      await action()
      return true
    } catch (err) {
      report(err, failureKey)
      return false
    }
  }
}
