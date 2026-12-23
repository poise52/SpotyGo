import { toast } from 'vue-sonner'
import type { MessageKey } from '~/locales/en'

export function useCommand() {
  const { t } = useI18n()

  return async function run(action: () => Promise<unknown>, failureKey?: MessageKey): Promise<boolean> {
    try {
      await action()
      return true
    } catch (err) {
      toast.error(failureKey ? t(failureKey, { err: String(err) }) : String(err))
      return false
    }
  }
}
