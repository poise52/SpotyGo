import { toast } from 'vue-sonner'
import type { MessageKey } from '~/locales/en'

const JAM_ACTIVE = 'while a jam is active'

export function useCommand() {
  const { t } = useI18n()

  return async function run(action: () => Promise<unknown>, failureKey?: MessageKey): Promise<boolean> {
    try {
      await action()
      return true
    } catch (err) {
      if (String(err).includes(JAM_ACTIVE)) toast.info(t('toast.jamBlocksPlayback'))
      else toast.error(failureKey ? t(failureKey, { err: String(err) }) : String(err))
      return false
    }
  }
}
