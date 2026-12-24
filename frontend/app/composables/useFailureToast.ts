import { toast } from 'vue-sonner'
import type { MessageKey } from '~/locales/en'

const JAM_ACTIVE = 'while a jam is active'
const THROTTLED = 'returned 429'

export function useFailureToast() {
  const { t } = useI18n()

  return function report(err: unknown, failureKey?: MessageKey) {
    const reason = String(err)
    if (reason.includes(JAM_ACTIVE)) toast.info(t('toast.jamBlocksPlayback'))
    else if (reason.includes(THROTTLED)) toast.info(t('toast.throttled'), { id: THROTTLED })
    else toast.error(failureKey ? t(failureKey, { err: reason }) : reason)
  }
}
