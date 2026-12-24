import { toast } from 'vue-sonner'

export function useCopyText() {
  const { t } = useI18n()

  return async function copyText(text: string, message: string) {
    if (!text) return
    try {
      await navigator.clipboard.writeText(text)
      toast.success(message)
    } catch {
      toast.error(t('common.copyFailed'))
    }
  }
}
