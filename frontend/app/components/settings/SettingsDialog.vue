<script setup lang="ts">
import { AlertTriangle, CheckCircle2, Loader2, XCircle } from '@lucide/vue'
import { SwitchRoot, SwitchThumb } from 'reka-ui'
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

const draft = reactive({
  audioDevice: '',
  exclusiveAudio: false,
  volumeNormalization: 'auto',
  initialVolume: 50,
  soloistPath: '',
  imageSize: 'medium',
  audioBackend: 'soloist',
})

const normalizationOptions = [
  { value: 'auto', label: 'Авто' },
  { value: 'off', label: 'Выкл' },
  { value: 'quiet', label: 'Тихо' },
  { value: 'normal', label: 'Норм' },
  { value: 'loud', label: 'Громко' },
]

const imageSizeOptions = [
  { value: 'small', label: 'Small' },
  { value: 'medium', label: 'Medium' },
  { value: 'large', label: 'Large' },
]

function syncDraftFromStore() {
  const s = settingsStore.settings
  draft.audioDevice = s.audioDevice || ''
  draft.exclusiveAudio = Boolean(s.exclusiveAudio)
  draft.volumeNormalization = s.volumeNormalization || 'auto'
  draft.initialVolume = typeof s.initialVolume === 'number' ? s.initialVolume : 50
  draft.soloistPath = s.soloistPath || ''
  draft.imageSize = s.imageSize || 'medium'
  draft.audioBackend = s.audioBackend || 'soloist'
}

watch(
  () => props.open,
  async (isOpen) => {
    if (!isOpen) return
    await settingsStore.load()
    syncDraftFromStore()
  },
)

const availableAudioDevices = computed(() => {
  const list = [...(settingsStore.soloistInfo.audioDevices ?? [])]
  if (draft.audioDevice && !list.includes(draft.audioDevice)) {
    list.unshift(draft.audioDevice)
  }
  return list
})

const expiryBadge = computed<{
  label: string
  tone: 'ok' | 'warn' | 'error' | 'muted'
}>(() => {
  const info = settingsStore.soloistInfo
  if (!info.found) {
    return { label: 'Не найден', tone: 'error' }
  }
  if (info.expiresInDays < 0) {
    return { label: 'Найден', tone: 'ok' }
  }
  if (info.expiresInDays === 0) {
    return { label: 'Срок истёк', tone: 'error' }
  }
  if (info.expiresInDays <= 14) {
    return { label: `Истекает через ${info.expiresInDays} дн.`, tone: 'warn' }
  }
  return { label: `Активен · ${info.expiresInDays} дн.`, tone: 'ok' }
})

function onInitialVolumeChange(values: number[] | undefined) {
  const next = values?.[0]
  if (next === undefined) return
  draft.initialVolume = Math.max(0, Math.min(100, Math.round(next)))
}

async function handleSave() {
  const ok = await settingsStore.save(
    new AppSettings({
      audioDevice: draft.audioDevice,
      exclusiveAudio: draft.exclusiveAudio,
      volumeNormalization: draft.volumeNormalization,
      initialVolume: draft.initialVolume,
      soloistPath: draft.soloistPath.trim(),
      imageSize: draft.imageSize,
      audioBackend: draft.audioBackend,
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
          Настройки
        </DialogTitle>
        <DialogDescription class="text-xs text-muted-foreground">
          Аудиовывод, движок воспроизведения и расход памяти
        </DialogDescription>
      </DialogHeader>

      <div
        v-if="settingsStore.loading"
        class="px-6 py-14 flex items-center justify-center gap-2 text-sm text-muted-foreground"
      >
        <Loader2 class="size-4 animate-spin" />
        <span>Загрузка настроек...</span>
      </div>

      <div v-else class="px-6 py-5 flex flex-col gap-5 max-h-[68vh] overflow-y-auto track-scroll">
        <div class="flex flex-col gap-2">
          <span class="text-xs font-semibold text-foreground">
            Аудиобэкенд
          </span>
          <div class="grid grid-cols-2 gap-1.5 rounded-lg bg-secondary p-1">
            <button
              type="button"
              :class="[
                'h-8 rounded-md text-xs font-medium transition-colors cursor-pointer',
                draft.audioBackend === 'soloist'
                  ? 'bg-card text-foreground'
                  : 'text-muted-foreground hover:text-foreground',
              ]"
              @click="draft.audioBackend = 'soloist'"
            >
              Soloist
            </button>
            <button
              type="button"
              :class="[
                'h-8 rounded-md text-xs font-medium transition-colors cursor-pointer',
                draft.audioBackend === 'go-librespot'
                  ? 'bg-card text-foreground'
                  : 'text-muted-foreground hover:text-foreground',
              ]"
              @click="draft.audioBackend = 'go-librespot'"
            >
              go-librespot
            </button>
          </div>
        </div>

        <div class="rounded-md bg-secondary/60 px-3.5 py-2.5 flex items-center justify-between gap-3">
          <div class="min-w-0 flex-1">
            <p class="text-xs font-medium text-foreground">
              Статус Soloist
            </p>
            <p class="text-[11px] text-muted-foreground truncate mt-0.5 tabular-nums">
              {{ settingsStore.soloistInfo.version || settingsStore.soloistInfo.path || 'Бинарник не обнаружен' }}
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
            Устройство вывода (macOS)
          </label>
          <select
            id="audio-device-select"
            v-model="draft.audioDevice"
            class="w-full h-9 rounded-md bg-secondary border border-input px-3 text-sm text-foreground outline-none cursor-pointer"
          >
            <option value="">
              Системное по умолчанию
            </option>
            <option
              v-for="device in availableAudioDevices"
              :key="device"
              :value="device"
            >
              {{ device }}
            </option>
          </select>
        </div>

        <div class="flex items-center justify-between gap-4">
          <div class="min-w-0">
            <p class="text-xs font-semibold text-foreground">
              Эксклюзивный режим аудио
            </p>
            <p class="text-[11px] text-muted-foreground mt-0.5">
              Прямой вывод CoreAudio без системного микшера
            </p>
          </div>
          <SwitchRoot
            v-model="draft.exclusiveAudio"
            aria-label="Эксклюзивный режим аудио"
            class="w-10 h-6 rounded-full bg-secondary data-[state=checked]:bg-primary transition-colors relative shrink-0 cursor-pointer"
          >
            <SwitchThumb class="block size-4 rounded-full bg-foreground translate-x-1 data-[state=checked]:translate-x-5 transition-transform" />
          </SwitchRoot>
        </div>

        <div class="flex flex-col gap-2">
          <span class="text-xs font-semibold text-foreground">
            Нормализация громкости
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
              Начальная громкость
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
              Качество обложек
            </span>
            <span class="text-[11px] text-muted-foreground">
              Экономит RAM и текстурную память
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
            Путь к Soloist
          </label>
          <input
            id="soloist-path-input"
            v-model="draft.soloistPath"
            type="text"
            placeholder="Автопоиск в PATH"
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
          Отмена
        </Button>
        <Button
          type="button"
          :disabled="settingsStore.loading || settingsStore.saving"
          @click="handleSave"
        >
          <Loader2 v-if="settingsStore.saving" class="size-4 animate-spin" />
          <span>Сохранить</span>
        </Button>
      </DialogFooter>
    </DialogContent>
  </Dialog>
</template>
