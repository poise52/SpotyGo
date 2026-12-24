import { defineStore } from 'pinia'
import { toast } from 'vue-sonner'
import * as AuthService from '~/bindings/spotygo/internal/service/authservice'
import { AuthStatus } from '~/bindings/spotygo/internal/domain/models'

export const useAuthStore = defineStore('auth', () => {
  const { t } = useI18n()
  const status = ref<AuthStatus>(new AuthStatus())
  const checked = ref(false)
  const loading = ref(false)
  let signingOut = false
  let loginRequest: ReturnType<typeof AuthService.LoginPKCE> | null = null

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
    } finally {
      checked.value = true
    }
  }

  async function announceSignIn() {
    await useSettingsStore().whenRead()
    toast.success(t('toast.signedIn', { name: displayName.value }))
  }

  function setStatus(next: AuthStatus) {
    const wasAuth = status.value.authenticated
    status.value = next
    if (next.authenticated && !wasAuth) {
      void announceSignIn()
    } else if (!next.authenticated && wasAuth && !signingOut) {
      toast.error(t('toast.sessionExpired'))
    }
  }

  async function loginPKCE(clientId: string) {
    const trimmed = clientId.trim()
    if (!trimmed) {
      toast.error(t('toast.clientIdRequired'))
      return
    }
    const request = AuthService.LoginPKCE(trimmed)
    loginRequest = request
    loading.value = true
    try {
      const next = await request
      setStatus(next)
      if (next.authenticated) {
        const settingsStore = useSettingsStore()
        if (settingsStore.settings.spotifyClientId !== trimmed) {
          void settingsStore.save(
            { ...settingsStore.settings, spotifyClientId: trimmed },
            true,
          )
        }
      }
    } catch (err) {
      if (loginRequest === request) toast.error(t('toast.authError', { err: String(err) }))
    } finally {
      if (loginRequest === request) {
        loginRequest = null
        loading.value = false
      }
    }
  }

  function cancelLogin() {
    const request = loginRequest
    loginRequest = null
    loading.value = false
    void request?.cancel()
  }

  async function openExternal(url: string) {
    try {
      await AuthService.OpenExternalURL(url)
    } catch (err) {
      toast.error(t('toast.openBrowserFailed', { err: String(err) }))
    }
  }

  async function logout() {
    signingOut = true
    try {
      await AuthService.Logout()
      status.value = new AuthStatus()
      toast.info(t('toast.signedOut'))
    } catch (err) {
      toast.error(t('toast.logoutError', { err: String(err) }))
    } finally {
      signingOut = false
    }
  }

  return {
    status,
    checked,
    loading,
    isAuthenticated,
    displayName,
    init,
    setStatus,
    loginPKCE,
    cancelLogin,
    openExternal,
    logout,
  }
})
