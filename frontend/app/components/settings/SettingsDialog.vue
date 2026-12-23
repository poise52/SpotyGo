<script setup lang="ts">
import { AlertTriangle, Check, CheckCircle2, Copy, Loader2, XCircle } from '@lucide/vue'
import { SwitchRoot, SwitchThumb } from 'reka-ui'
import { toast } from 'vue-sonner'
import { Button } from '~/components/ui/button'
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '~/components/ui/dialog'
import { Slider } from '~/components/ui/slider'
import { AppSettings } from '~/bindings/spotygo/internal/domain/models'

const props = defineProps<{
  open: boolean
}>()

const emit = defineEmits<{
  'update:open': [value: boolean]
}>()

const settingsStore = useSettingsStore()
const { t } = useI18n()

const copied = ref(false)
let copiedTimer: ReturnType<typeof setTimeout> | null = null

const draft = reactive({
  language: 'auto',
  spotifyClientId: '',
  oauthRedirectPort: 8888,
  audioDevice: '',
  exclusiveAudio: false,
  volumeNormalization: 'auto',
  initialVolume: 50,
  soloistPath: '',
  imageSize: 'medium',
})

const languageOptions = computed(() => [
  { value: 'auto', label: t('settings.languageAuto') },
  { value: 'en', label: t('settings.languageEn') },
  { value: 'ru', label: t('settings.languageRu') },
])

const normalizationOptions = computed(() => [
  { value: 'auto', label: t('settings.normAuto') },
  { value: 'off', label: t('settings.normOff') },
  { value: 'quiet', label: t('settings.normQuiet') },
  { value: 'normal', label: t('settings.normNormal') },
  { value: 'loud', label: t('settings.normLoud') },
])

const imageSizeOptions = computed(() => [
  { value: 'small', label: t('settings.coverSmall') },
  { value: 'medium', label: t('settings.coverMedium') },
  { value: 'large', label: t('settings.coverLarge') },
])

const draftRedirectUri = computed(
  () => `http://127.0.0.1:${draft.oauthRedirectPort || 8888}/callback`,
)

const audioDeviceLabel = computed(() =>
  settingsStore.isMac ? t('settings.audioDeviceMac') : t('settings.audioDeviceOther'),
)

const exclusiveAudioDesc = computed(() =>
  settingsStore.isMac ? t('settings.exclusiveAudioMacDesc') : t('settings.exclusiveAudioOtherDesc'),
)

const soloistPathPlaceholder = computed(() =>
  settingsStore.isWindows ? t('settings.soloistPathPlaceholderWin') : t('settings.soloistPathPlaceholderUnix'),
)

function syncDraftFromStore() {
  const s = settingsStore.settings
  draft.language = s.language || 'auto'
  draft.spotifyClientId = s.spotifyClientId || ''
  draft.oauthRedirectPort = s.oauthRedirectPort || 8888
  draft.audioDevice = settingsStore.audioDeviceId
  draft.exclusiveAudio = Boolean(s.exclusiveAudio)
  draft.volumeNormalization = s.volumeNormalization || 'auto'
  draft.initialVolume = typeof s.initialVolume === 'number' ? s.initialVolume : 50
  draft.soloistPath = s.soloistPath || ''
  draft.imageSize = s.imageSize || 'medium'
}

watch(
  () => props.open,
  async (isOpen) => {
    if (!isOpen) return
    await settingsStore.load()
    syncDraftFromStore()
  },
)

onUnmounted(() => {
  if (copiedTimer) clearTimeout(copiedTimer)
})

const availableAudioDevices = computed(() => {
  const list = [...(settingsStore.soloistInfo.audioDevices ?? [])]
  if (draft.audioDevice && !list.some((device) => device.id === draft.audioDevice)) {
    list.unshift({ id: draft.audioDevice, name: draft.audioDevice })
  }
  return list
})

const expiryBadge = computed<{
  label: string
  tone: 'ok' | 'warn' | 'error' | 'muted'
}>(() => {
  const info = settingsStore.soloistInfo
  if (!info.found) {
    return { label: t('settings.soloistNotFound'), tone: 'error' }
  }
  if (info.expiresInDays < 0) {
    return { label: t('settings.soloistFound'), tone: 'ok' }
  }
  if (info.expiresInDays === 0) {
    return { label: t('settings.soloistExpired'), tone: 'error' }
  }
  if (info.expiresInDays <= 14) {
    return { label: t('settings.soloistExpiresIn', { days: info.expiresInDays }), tone: 'warn' }
  }
  return { label: t('settings.soloistActiveDays', { days: info.expiresInDays }), tone: 'ok' }
})

function onInitialVolumeChange(values: number[] | undefined) {
  const next = values?.[0]
  if (next === undefined) return
  draft.initialVolume = Math.max(0, Math.min(100, Math.round(next)))
}

async function copyRedirectUri() {
  try {
    await navigator.clipboard.writeText(draftRedirectUri.value)
    copied.value = true
    toast.success(t('settings.redirectUriCopied'))
    if (copiedTimer) clearTimeout(copiedTimer)
    copiedTimer = setTimeout(() => {
      copied.value = false
    }, 1800)
  } catch {
    toast.error(t('common.copyFailed'))
  }
}

async function handleSave() {
  const port = Number(draft.oauthRedirectPort)
  const normalizedPort = Number.isInteger(port) && port >= 1024 && port <= 65535 ? port : 8888
  const ok = await settingsStore.save(
    new AppSettings({
      language: draft.language || 'auto',
      spotifyClientId: draft.spotifyClientId.trim(),
      oauthRedirectPort: normalizedPort,
      audioDevice: draft.audioDevice,
      exclusiveAudio: draft.exclusiveAudio,
      volumeNormalization: draft.volumeNormalization,
      initialVolume: draft.initialVolume,
      soloistPath: draft.soloistPath.trim(),
      imageSize: draft.imageSize,
    }),
  )
  if (ok) {
    emit('update:open', false)
  }
}
</script>

<template>
  <Dialog :open="open" @update:open="emit('update:open', $event)">
    <DialogContent class="bg-card border-border sm:max-w-[500px] p-0 gap-0 overflow-hidden">
      <DialogHeader class="px-6 pt-5 pb-4 border-b border-border/60">
        <DialogTitle class="font-heading text-lg font-bold text-foreground">
          {{ t('settings.title') }}
        </DialogTitle>
        <DialogDescription class="text-xs text-muted-foreground">
          {{ t('settings.description') }}
        </DialogDescription>
      </DialogHeader>

      <div
        v-if="settingsStore.loading"
        class="px-6 py-14 flex items-center justify-center gap-2 text-sm text-muted-foreground"
      >
        <Loader2 class="size-4 animate-spin" />
        <span>{{ t('settings.loading') }}</span>
      </div>

      <div v-else class="px-6 py-5 flex flex-col gap-5 max-h-[68vh] overflow-y-auto track-scroll">
        <div class="flex flex-col gap-2">
          <span class="text-xs font-semibold text-foreground">
            {{ t('settings.language') }}
          </span>
          <div class="grid grid-cols-3 gap-1.5 rounded-lg bg-secondary p-1">
            <button
              v-for="option in languageOptions"
              :key="option.value"
              type="button"
              :class="[
                'h-8 rounded-md text-xs font-medium transition-colors cursor-pointer',
                draft.language === option.value
                  ? 'bg-card text-foreground'
                  : 'text-muted-foreground hover:text-foreground',
              ]"
              @click="draft.language = option.value"
            >
              {{ option.label }}
            </button>
          </div>
        </div>

        <div class="flex flex-col gap-2.5">
          <span class="text-xs font-semibold text-foreground">
            {{ t('settings.webApiSection') }}
          </span>

          <div class="grid grid-cols-[1fr_112px] gap-2">
            <div class="flex flex-col gap-1">
              <label for="settings-client-id" class="text-[11px] text-muted-foreground">
                {{ t('settings.clientIdLabel') }}
              </label>
              <input
                id="settings-client-id"
                v-model="draft.spotifyClientId"
                type="text"
                autocomplete="off"
                spellcheck="false"
                :placeholder="t('settings.clientIdPlaceholder')"
                class="w-full h-9 rounded-md bg-secondary border border-input px-3 text-sm text-foreground placeholder:text-muted-foreground outline-none"
              >
            </div>

            <div class="flex flex-col gap-1">
              <label for="settings-redirect-port" class="text-[11px] text-muted-foreground">
                {{ t('settings.redirectUriPort') }}
              </label>
              <input
                id="settings-redirect-port"
                v-model.number="draft.oauthRedirectPort"
                type="number"
                min="1024"
                max="65535"
                class="w-full h-9 rounded-md bg-secondary border border-input px-3 text-sm text-foreground tabular-nums outline-none"
              >
            </div>
          </div>

          <div class="flex items-center gap-2 rounded-md bg-secondary/60 px-3 py-2">
            <div class="min-w-0 flex-1">
              <span class="block text-[10px] font-medium uppercase tracking-wider text-muted-foreground">
                {{ t('settings.redirectUriLabel') }}
              </span>
              <code class="block text-xs text-foreground truncate select-all">
                {{ draftRedirectUri }}
              </code>
            </div>
            <button
              type="button"
              :aria-label="t('settings.copyRedirectUri')"
              class="size-7 rounded flex items-center justify-center text-muted-foreground hover:text-foreground hover:bg-accent transition-colors cursor-pointer shrink-0"
              @click="copyRedirectUri"
            >
              <Check v-if="copied" class="size-3.5 text-primary" />
              <Copy v-else class="size-3.5" />
            </button>
          </div>
        </div>

        <div class="rounded-md bg-secondary/60 px-3.5 py-2.5 flex items-center justify-between gap-3">
          <div class="min-w-0 flex-1">
            <p class="text-xs font-medium text-foreground">
              {{ t('settings.soloistStatus') }}
            </p>
            <p class="text-[11px] text-muted-foreground truncate mt-0.5 tabular-nums">
              {{ settingsStore.soloistInfo.version || settingsStore.soloistInfo.path || t('settings.soloistNotDetected') }}
            </p>
          </div>
          <span
            :class="[
              'shrink-0 inline-flex items-center gap-1 rounded-full px-2.5 py-1 text-[11px] font-medium tabular-nums',
              expiryBadge.tone === 'ok' ? 'bg-primary/15 text-primary' : '',
              expiryBadge.tone === 'warn' ? 'bg-amber-500/15 text-amber-300' : '',
              expiryBadge.tone === 'error' ? 'bg-destructive/15 text-destructive' : '',
              expiryBadge.tone === 'muted' ? 'bg-muted text-muted-foreground' : '',
            ]"
          >
            <CheckCircle2 v-if="expiryBadge.tone === 'ok'" class="size-3" />
            <AlertTriangle v-else-if="expiryBadge.tone === 'warn'" class="size-3" />
            <XCircle v-else-if="expiryBadge.tone === 'error'" class="size-3" />
            <span>{{ expiryBadge.label }}</span>
          </span>
        </div>

        <div class="flex flex-col gap-1.5">
          <label for="audio-device-select" class="text-xs font-semibold text-foreground">
            {{ audioDeviceLabel }}
          </label>
          <select
            id="audio-device-select"
            v-model="draft.audioDevice"
            class="w-full h-9 rounded-md bg-secondary border border-input px-3 text-sm text-foreground outline-none cursor-pointer"
          >
            <option value="">
              {{ t('settings.audioDeviceDefault') }}
            </option>
            <option
              v-for="device in availableAudioDevices"
              :key="device.id"
              :value="device.id"
            >
              {{ device.name }}
            </option>
          </select>
        </div>

        <div class="flex items-center justify-between gap-4">
          <div class="min-w-0">
            <p class="text-xs font-semibold text-foreground">
              {{ t('settings.exclusiveAudio') }}
            </p>
            <p class="text-[11px] text-muted-foreground mt-0.5">
              {{ exclusiveAudioDesc }}
            </p>
          </div>
          <SwitchRoot
            v-model="draft.exclusiveAudio"
            :aria-label="t('settings.exclusiveAudio')"
            class="w-10 h-6 rounded-full bg-secondary data-[state=checked]:bg-primary transition-colors relative shrink-0 cursor-pointer"
          >
            <SwitchThumb class="block size-4 rounded-full bg-foreground translate-x-1 data-[state=checked]:translate-x-5 transition-transform" />
          </SwitchRoot>
        </div>

        <div class="flex flex-col gap-2">
          <span class="text-xs font-semibold text-foreground">
            {{ t('settings.volumeNormalization') }}
          </span>
          <div class="grid grid-cols-5 gap-1.5 rounded-lg bg-secondary p-1">
            <button
              v-for="option in normalizationOptions"
              :key="option.value"
              type="button"
              :class="[
                'h-8 rounded-md text-xs font-medium transition-colors cursor-pointer',
                draft.volumeNormalization === option.value
                  ? 'bg-card text-foreground'
                  : 'text-muted-foreground hover:text-foreground',
              ]"
              @click="draft.volumeNormalization = option.value"
            >
              {{ option.label }}
            </button>
          </div>
        </div>

        <div class="flex flex-col gap-2">
          <div class="flex items-center justify-between gap-2">
            <span class="text-xs font-semibold text-foreground">
              {{ t('settings.initialVolume') }}
            </span>
            <span class="text-xs text-muted-foreground tabular-nums">
              {{ draft.initialVolume }}%
            </span>
          </div>
          <Slider
            :model-value="[draft.initialVolume]"
            :max="100"
            :step="1"
            class="cursor-pointer [&_[data-slot=slider-track]]:h-1.5 [&_[data-slot=slider-thumb]]:size-3.5"
            @update:model-value="onInitialVolumeChange"
          />
        </div>

        <div class="flex flex-col gap-2">
          <div class="flex items-center justify-between gap-2">
            <span class="text-xs font-semibold text-foreground">
              {{ t('settings.coverQuality') }}
            </span>
            <span class="text-[11px] text-muted-foreground">
              {{ t('settings.coverQualityDesc') }}
            </span>
          </div>
          <div class="grid grid-cols-3 gap-1.5 rounded-lg bg-secondary p-1">
            <button
              v-for="option in imageSizeOptions"
              :key="option.value"
              type="button"
              :class="[
                'h-8 rounded-md text-xs font-medium transition-colors cursor-pointer',
                draft.imageSize === option.value
                  ? 'bg-card text-foreground'
                  : 'text-muted-foreground hover:text-foreground',
              ]"
              @click="draft.imageSize = option.value"
            >
              {{ option.label }}
            </button>
          </div>
        </div>

        <div class="flex flex-col gap-1.5">
          <label for="soloist-path-input" class="text-xs font-semibold text-foreground">
            {{ t('settings.soloistPath') }}
          </label>
          <input
            id="soloist-path-input"
            v-model="draft.soloistPath"
            type="text"
            :placeholder="soloistPathPlaceholder"
            class="w-full h-9 rounded-md bg-secondary border border-input px-3 text-sm text-foreground placeholder:text-muted-foreground outline-none"
          >
        </div>
      </div>

      <DialogFooter class="px-6 py-4 border-t border-border/60 flex items-center justify-end gap-2">
        <Button
          variant="secondary"
          type="button"
          :disabled="settingsStore.saving"
          @click="emit('update:open', false)"
        >
          {{ t('common.cancel') }}
        </Button>
        <Button
          type="button"
          :disabled="settingsStore.loading || settingsStore.saving"
          @click="handleSave"
        >
          <Loader2 v-if="settingsStore.saving" class="size-4 animate-spin" />
          <span>{{ t('common.save') }}</span>
        </Button>
      </DialogFooter>
    </DialogContent>
  </Dialog>
</template>
