import { Events } from '@wailsio/runtime'

export function useWailsEvent<T>(eventName: string, handler: (payload: T) => void) {
  let unsubscribe: (() => void) | null = null

  onMounted(() => {
    unsubscribe = Events.On(eventName, (ev: { data: T }) => {
      handler(ev.data)
    })
  })

  onUnmounted(() => {
    unsubscribe?.()
    unsubscribe = null
  })
}
