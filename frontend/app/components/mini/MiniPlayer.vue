<script setup lang="ts">
import { GripHorizontal, Music2, Volume2, X } from '@lucide/vue'
import { useEventListener } from '@vueuse/core'
import MarqueeText from '~/components/mini/MarqueeText.vue'
import MiniControls from '~/components/mini/MiniControls.vue'
import LikeButton from '~/components/player/LikeButton.vue'
import { useCoverColor } from '~/composables/player/useCoverColor'
import { largeCoverUrl } from '~/utils/cover'
import { formatArtists } from '~/utils/format'

const authStore = useAuthStore()
const playerStore = usePlayerStore()
const libraryStore = useLibraryStore()
const settingsStore = useSettingsStore()
const { t } = useI18n()
const { openMain } = useWindowSwitch()

const revealed = ref(false)

const track = computed(() => playerStore.currentTrack)
const coverUrl = computed(() => track.value?.album?.imageUrl ?? '')
const coverColor = useCoverColor(coverUrl)
const title = computed(() =>
  track.value ? `${track.value.name} • ${formatArtists(track.value.artists)}` : t('player.nothingPlaying'),
)

watch(
  () => (authStore.isAuthenticated ? track.value?.uri : undefined),
  (uri) => {
    if (uri) void libraryStore.checkUnknownLikes([uri])
  },
  { immediate: true },
)

watch(
  () => authStore.checked && !authStore.isAuthenticated,
  (signedOut) => {
    if (signedOut) void openMain()
  },
  { immediate: true },
)

useWailsEvent<boolean>('window:pointer', (inside) => {
  revealed.value = inside
})

useEventListener('keydown', (event: KeyboardEvent) => {
  if (event.code === 'Tab') revealed.value = true
  if (event.code !== 'Space') return
  event.preventDefault()
  void playerStore.togglePlay()
})

onMounted(() => Promise.all([settingsStore.readSettings().catch(() => undefined), settingsStore.loadPlatform()]))
</script>

<template>
  <div
    class="h-screen w-screen overflow-hidden bg-background text-foreground flex flex-col px-1.5 pb-1"
    style="--wails-draggable: drag"
    @mouseenter="revealed = true"
    @mouseleave="revealed = false"
  >
    <header
      :class="[
        'h-7 shrink-0 flex items-center justify-between px-1',
        settingsStore.isMac ? '' : 'flex-row-reverse',
      ]"
    >
      <button
        type="button"
        :aria-label="t('player.closeMini')"
        :title="t('player.closeMini')"
        :class="[
          'group no-drag rounded-full flex items-center justify-center cursor-pointer transition-colors',
          settingsStore.isMac
            ? 'size-3 bg-[#ff5f57] text-black/70'
            : 'size-6 text-muted-foreground hover:text-foreground hover:bg-card',
        ]"
        @click="openMain"
      >
        <X :class="settingsStore.isMac ? 'size-2.5 stroke-3 opacity-0 group-hover:opacity-100' : 'size-4'" />
      </button>
      <GripHorizontal class="size-4 text-muted-foreground" aria-hidden="true" />
      <span :class="settingsStore.isMac ? 'size-3' : 'size-6'" />
    </header>

    <section
      class="relative flex-1 min-h-0 rounded-lg overflow-hidden flex items-center justify-center p-1.5 transition-[background-color] duration-150 bg-linear-to-b from-transparent to-black/55"
      :style="{ backgroundColor: coverColor }"
    >
      <img
        v-if="coverUrl"
        :src="largeCoverUrl(coverUrl)"
        :alt="track?.name"
        class="h-full aspect-square max-w-full object-contain pointer-events-none"
        decoding="async"
        draggable="false"
      >
      <Music2 v-else class="size-10 text-muted-foreground" />

      <Transition
        enter-active-class="transition-opacity duration-150"
        leave-active-class="transition-opacity duration-150"
        enter-from-class="opacity-0"
        leave-to-class="opacity-0"
      >
        <MiniControls v-if="revealed && track" :track="track" class="absolute inset-0" />
      </Transition>
    </section>

    <footer class="h-14 shrink-0 flex items-center gap-2 pl-1.5">
      <div class="min-w-0 flex-1">
        <MarqueeText :text="title" class="text-base font-semibold" />
        <p class="flex items-center gap-1.5 text-xs text-primary">
          <Volume2 class="size-3.5 shrink-0" aria-hidden="true" />
          <span class="truncate">{{ playerStore.state.deviceName }}</span>
        </p>
      </div>
      <LikeButton v-if="track" :uri="track.uri" class="no-drag" />
    </footer>

    <Toaster position="top-center" theme="dark" :visible-toasts="1" :duration="2000" />
  </div>
</template>
