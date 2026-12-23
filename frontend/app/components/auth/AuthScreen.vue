<script setup lang="ts">
import { Disc3, ExternalLink, Loader2 } from '@lucide/vue'
import { Button } from '~/components/ui/button'

const authStore = useAuthStore()
const { t } = useI18n()
</script>

<template>
  <div class="h-screen w-screen bg-background text-foreground flex flex-col overflow-hidden">
    <header
      class="h-11 w-full shrink-0 flex items-center justify-center text-xs font-medium text-muted-foreground select-none"
      style="--wails-draggable: drag"
    >
      {{ t('common.appName') }}
    </header>

    <main class="flex-1 flex items-center justify-center p-6">
      <div class="w-full max-w-[380px] rounded-lg bg-card p-8 flex flex-col items-center text-center gap-6">
        <div class="flex flex-col items-center gap-3">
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

        <div class="w-full flex flex-col gap-2.5">
          <Button
            class="w-full h-11 rounded-full bg-primary text-primary-foreground font-semibold hover:bg-primary/90 active:scale-[0.98] transition-[transform,opacity]"
            :disabled="authStore.loading"
            @click="authStore.loginDeviceAuth()"
          >
            <Loader2 v-if="authStore.loading" class="size-4 animate-spin" />
            <span>{{ t('auth.loginSpotify') }}</span>
          </Button>

          <Button
            variant="secondary"
            class="w-full h-10 rounded-full text-sm font-medium hover:bg-accent active:scale-[0.98] transition-[transform,opacity]"
            :disabled="authStore.loading"
            @click="authStore.loginZeroconf()"
          >
            Spotify Connect (Zeroconf)
          </Button>
        </div>

        <div
          v-if="authStore.authCode"
          class="w-full rounded-md bg-secondary p-4 flex flex-col items-center gap-3"
        >
          <p class="text-xs text-muted-foreground">
            {{ t('auth.pairCodeTitle') }}
          </p>
          <span class="font-mono text-2xl font-bold tracking-[0.2em] text-foreground tabular-nums">
            {{ authStore.authCode.code }}
          </span>
          <Button
            variant="outline"
            size="sm"
            class="rounded-full h-8 px-4 text-xs"
            @click="authStore.openExternal(authStore.authCode.url)"
          >
            <ExternalLink class="size-3.5" />
            <span>{{ t('auth.openPair') }}</span>
          </Button>
        </div>
      </div>
    </main>
  </div>
</template>
