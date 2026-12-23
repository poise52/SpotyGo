import { defineStore } from 'pinia'
import { toast } from 'vue-sonner'
import * as AuthService from '~/bindings/spotygo/internal/service/authservice'
import { AuthStatus } from '~/bindings/spotygo/internal/domain/models'
import type { DeviceAuthInfo } from '~/types/events'

export const useAuthStore = defineStore('auth', () => {
  const { t } = useI18n()
  const status = ref<AuthStatus>(new AuthStatus())
  const authCode = ref<DeviceAuthInfo | null>(null)
  const loading = ref(false)

  const isAuthenticated = computed(() => status.value.authenticated)
  const displayName = computed(() => {
    const raw = status.value.displayName?.trim() || status.value.username?.trim() || ''
    if (!raw) return 'Spotify'
    if (/^[a-z0-9]{22,}$/i.test(raw) && !/\s/.test(raw)) return 'Spotify'
    return raw
  })

  async function init() {
    try {
      status.value = await AuthService.GetStatus()
    } catch (err) {
      toast.error(t('toast.sessionCheckFailed', { err: String(err) }))
    }
  }

  function setStatus(next: AuthStatus) {
    const wasAuth = status.value.authenticated
    status.value = next
    if (next.authenticated) {
      authCode.value = null
      if (!wasAuth) {
        toast.success(t('toast.signedIn', { name: displayName.value }))
      }
    }
  }

  function setAuthCode(info: DeviceAuthInfo | null) {
    authCode.value = info
    if (info?.url) {
      openExternal(info.url)
    }
  }

  async function loginDeviceAuth() {
    loading.value = true
    try {
      await AuthService.StartDeviceAuth()
    } catch (err) {
      toast.error(t('toast.authError', { err: String(err) }))
    } finally {
      loading.value = false
    }
  }

  async function loginZeroconf() {
    loading.value = true
    try {
      await AuthService.StartZeroconf()
      toast.info(t('toast.zeroconfWaiting'))
    } catch (err) {
      toast.error(t('toast.zeroconfError', { err: String(err) }))
    } finally {
      loading.value = false
    }
  }

  async function openExternal(url: string) {
    try {
      await AuthService.OpenExternalURL(url)
    } catch (err) {
      toast.error(t('toast.openBrowserFailed', { err: String(err) }))
    }
  }

  async function logout() {
    try {
      await AuthService.Logout()
      status.value = new AuthStatus()
      authCode.value = null
      toast.info(t('toast.signedOut'))
    } catch (err) {
      toast.error(t('toast.logoutError', { err: String(err) }))
    }
  }

  return {
    status,
    authCode,
    loading,
    isAuthenticated,
    displayName,
    init,
    setStatus,
    setAuthCode,
    loginDeviceAuth,
    loginZeroconf,
    openExternal,
    logout,
  }
})
