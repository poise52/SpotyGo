<script setup lang="ts">
import { AlertTriangle, Check, CheckCircle2, Copy, Disc3, ExternalLink, Loader2 } from '@lucide/vue'
import { Button } from '~/components/ui/button'
import { toast } from 'vue-sonner'
import { AppSettings, SoloistStatus } from '~/bindings/spotygo/internal/domain/models'

const SPOTIFY_DASHBOARD_URL = 'https://developer.spotify.com/dashboard'

const authStore = useAuthStore()
const settingsStore = useSettingsStore()
const { locale, t } = useI18n()

const clientId = ref(settingsStore.settings.spotifyClientId || '')
const copied = ref(false)
let copiedTimer: ReturnType<typeof setTimeout> | null = null

watch(
  () => settingsStore.settings.spotifyClientId,
  (next) => {
    if (next && !clientId.value) {
      clientId.value = next
    }
  },
)

onUnmounted(() => {
  if (copiedTimer) clearTimeout(copiedTimer)
})

const canSubmit = computed(() => Boolean(clientId.value.trim()) && !authStore.loading)

const soloistBadge = computed<{ label: string; hint?: string; tone: 'ok' | 'warn' | 'pending' }>(() => {
  switch (settingsStore.soloistInfo.status) {
    case SoloistStatus.SoloistReady:
      return { label: t('auth.soloistReady'), tone: 'ok' }
    case SoloistStatus.SoloistNotFound:
      return { label: t('auth.soloistMissing'), hint: t('auth.soloistMissingHint'), tone: 'warn' }
    case SoloistStatus.SoloistKeyMissing:
      return { label: t('auth.soloistKeyMissing'), hint: t('auth.soloistKeyMissingHint'), tone: 'warn' }
    case SoloistStatus.SoloistFailed:
      return { label: t('auth.soloistFailed'), hint: t('auth.soloistFailedHint'), tone: 'warn' }
    default:
      return { label: t('auth.soloistStarting'), tone: 'pending' }
  }
})

function switchLanguage(next: 'en' | 'ru') {
  if (locale.value === next && settingsStore.settings.language === next) return
  const payload = AppSettings.createFrom({
    audioDevice: settingsStore.settings.audioDevice,
    exclusiveAudio: settingsStore.settings.exclusiveAudio,
    volumeNormalization: settingsStore.settings.volumeNormalization,
    soloistPath: settingsStore.settings.soloistPath,
    imageSize: settingsStore.settings.imageSize,
    language: next,
    spotifyClientId: clientId.value.trim() || settingsStore.settings.spotifyClientId,
    oauthRedirectPort: settingsStore.settings.oauthRedirectPort || 8888,
  })
  settingsStore.settings.language = next
  void settingsStore.save(payload, true)
}

async function copyRedirectUri() {
  try {
    await navigator.clipboard.writeText(settingsStore.redirectUri)
    copied.value = true
    toast.success(t('auth.redirectUriCopied'))
    if (copiedTimer) clearTimeout(copiedTimer)
    copiedTimer = setTimeout(() => {
      copied.value = false
    }, 1800)
  } catch {
    toast.error(t('common.copyFailed'))
  }
}

function submitLogin() {
  if (!canSubmit.value) return
  void authStore.loginPKCE(clientId.value)
}
</script>

<template>
  <div class="h-screen w-screen bg-background text-foreground flex flex-col overflow-hidden">
    <header
      :class="[
        'h-11 w-full shrink-0 flex items-center justify-between pr-3 select-none',
        settingsStore.isMac ? 'pl-[88px]' : 'pl-3',
      ]"
      style="--wails-draggable: drag"
    >
      <span class="text-xs font-medium text-muted-foreground">
        {{ t('common.appName') }}
      </span>

      <div
        class="inline-flex items-center rounded-full bg-card border border-border/80 p-0.5"
        style="--wails-draggable: no-drag"
      >
        <button
          type="button"
          :aria-label="t('settings.languageEn')"
          :class="[
            'h-6 px-2.5 rounded-full text-[11px] font-semibold transition-colors cursor-pointer',
            locale === 'en'
              ? 'bg-secondary text-foreground'
              : 'text-muted-foreground hover:text-foreground',
          ]"
          @click="switchLanguage('en')"
        >
          EN
        </button>
        <button
          type="button"
          :aria-label="t('settings.languageRu')"
          :class="[
            'h-6 px-2.5 rounded-full text-[11px] font-semibold transition-colors cursor-pointer',
            locale === 'ru'
              ? 'bg-secondary text-foreground'
              : 'text-muted-foreground hover:text-foreground',
          ]"
          @click="switchLanguage('ru')"
        >
          RU
        </button>
      </div>
    </header>

    <main class="flex-1 flex items-center justify-center p-6 overflow-y-auto track-scroll">
      <div class="w-full max-w-[420px] rounded-lg bg-card p-8 flex flex-col items-center gap-6">
        <div class="flex flex-col items-center text-center gap-3">
          <div class="size-14 rounded-full bg-primary text-primary-foreground flex items-center justify-center">
            <Disc3 class="size-7" />
          </div>
          <div class="space-y-1">
            <h1 class="font-heading text-2xl font-extrabold tracking-tight text-foreground">
              {{ t('common.appName') }}
            </h1>
            <p class="text-sm text-muted-foreground">
              {{ t('auth.subtitle') }}
            </p>
          </div>
        </div>

        <form class="w-full flex flex-col gap-4" @submit.prevent="submitLogin">
          <div class="flex flex-col gap-1.5">
            <label for="spotify-client-id" class="text-xs font-semibold text-foreground">
              {{ t('auth.clientIdLabel') }}
            </label>
            <input
              id="spotify-client-id"
              v-model="clientId"
              type="text"
              autocomplete="off"
              spellcheck="false"
              :placeholder="t('auth.clientIdPlaceholder')"
              class="w-full h-10 rounded-md bg-secondary border border-input px-3 text-sm text-foreground placeholder:text-muted-foreground outline-none"
            >
          </div>

          <div class="rounded-md bg-secondary/60 p-3 flex flex-col gap-2.5">
            <p class="text-[11px] leading-relaxed text-muted-foreground">
              {{ t('auth.clientIdHint') }}
            </p>

            <div class="flex items-center gap-2 rounded bg-card px-2.5 py-1.5 border border-border/60">
              <div class="min-w-0 flex-1">
                <span class="block text-[10px] font-medium uppercase tracking-wider text-muted-foreground">
                  {{ t('auth.redirectUriLabel') }}
                </span>
                <code class="block text-xs text-foreground truncate select-all">
                  {{ settingsStore.redirectUri }}
                </code>
              </div>

              <button
                type="button"
                :aria-label="t('auth.copyRedirectUri')"
                class="size-7 rounded flex items-center justify-center text-muted-foreground hover:text-foreground hover:bg-secondary transition-colors cursor-pointer shrink-0"
                @click="copyRedirectUri"
              >
                <Check v-if="copied" class="size-3.5 text-primary" />
                <Copy v-else class="size-3.5" />
              </button>
            </div>

            <button
              type="button"
              class="inline-flex items-center gap-1.5 text-xs font-medium text-primary hover:underline w-fit cursor-pointer"
              @click="authStore.openExternal(SPOTIFY_DASHBOARD_URL)"
            >
              <span>{{ t('auth.openDashboard') }}</span>
              <ExternalLink class="size-3" />
            </button>
          </div>

          <Button
            type="submit"
            class="w-full h-11 rounded-full bg-primary text-primary-foreground font-semibold hover:bg-primary/90 active:scale-[0.98] transition-[transform,opacity]"
            :disabled="!canSubmit"
          >
            <Loader2 v-if="authStore.loading" class="size-4 animate-spin" />
            <span>{{ authStore.loading ? t('auth.waitingBrowser') : t('auth.loginSpotify') }}</span>
          </Button>

          <Button
            v-if="authStore.loading"
            type="button"
            variant="ghost"
            class="w-full rounded-full"
            @click="authStore.cancelLogin()"
          >
            {{ t('common.cancel') }}
          </Button>

          <p class="text-[11px] text-center text-muted-foreground">
            {{ t('auth.pkceHint') }}
          </p>
        </form>

        <div class="w-full pt-3 border-t border-border/60 flex flex-col items-center gap-1.5">
          <span
            :class="[
              'inline-flex items-center gap-1.5 rounded-full px-3 py-1 text-[11px] font-medium',
              soloistBadge.tone === 'ok' ? 'bg-primary/15 text-primary' : '',
              soloistBadge.tone === 'warn' ? 'bg-amber-500/15 text-amber-300' : '',
              soloistBadge.tone === 'pending' ? 'bg-muted text-muted-foreground' : '',
            ]"
          >
            <CheckCircle2 v-if="soloistBadge.tone === 'ok'" class="size-3.5 shrink-0" />
            <AlertTriangle v-else-if="soloistBadge.tone === 'warn'" class="size-3.5 shrink-0" />
            <Loader2 v-else class="size-3.5 shrink-0 animate-spin" />
            <span>{{ soloistBadge.label }}</span>
          </span>

          <p
            v-if="soloistBadge.hint"
            class="text-[11px] text-muted-foreground text-center"
          >
            {{ soloistBadge.hint }}
          </p>
        </div>
      </div>
    </main>
  </div>
</template>
