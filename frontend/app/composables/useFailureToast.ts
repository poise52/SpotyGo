import { toast } from 'vue-sonner'
import type { MessageKey } from '~/locales/en'

const CANCELLED = 'context canceled'
const JAM_ACTIVE = 'while a jam is active'
const THROTTLED = 'returned 429'
const NOT_LINKED = 'soloist is not linked'

export function useFailureToast() {
  const { t } = useI18n()

  return function report(err: unknown, failureKey?: MessageKey) {
    const reason = String(err)
    if (reason.includes(CANCELLED)) return
    if (reason.includes(JAM_ACTIVE)) toast.info(t('toast.jamBlocksPlayback'))
    else if (reason.includes(THROTTLED)) toast.info(t('toast.throttled'), { id: THROTTLED })
    else if (reason.includes(NOT_LINKED)) toast.info(t('soloist.notLinked'), { id: NOT_LINKED })
    else toast.error(failureKey ? t(failureKey, { err: reason }) : reason)
  }
}
