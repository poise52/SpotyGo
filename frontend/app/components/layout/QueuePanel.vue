<script setup lang="ts">
import {
  Check,
  Copy,
  History,
  ListOrdered,
  LogOut,
  Music2,
  UserPlus,
  Volume2,
  X,
} from '@lucide/vue'
import { SwitchRoot, SwitchThumb } from 'reka-ui'
import { encode } from 'uqr'
import { toast } from 'vue-sonner'
import TrackContextMenu from '~/components/tracks/TrackContextMenu.vue'
import { ScrollArea } from '~/components/ui/scroll-area'
import { Skeleton } from '~/components/ui/skeleton'
import type { Artist, Track } from '~/bindings/spotygo/internal/domain/models'
import { formatArtists, formatDuration } from '~/utils/format'

type PanelTab = 'queue' | 'recent'

const playerStore = usePlayerStore()
const libraryStore = useLibraryStore()
const { t } = useI18n()

const activeTab = ref<PanelTab>('queue')
const inviteOpen = ref(false)
const copied = ref(false)
let copiedTimer: ReturnType<typeof setTimeout> | null = null

const jamInfo = computed(() => playerStore.jamInfo)
const jamTitle = computed(() => {
  const host = jamInfo.value?.hostName?.trim()
  return host ? t('queue.jamHostedBy', { host }) : t('queue.jam')
})
const jamMembers = computed(() => jamInfo.value?.members ?? [])
const jamJoinUrl = computed(() => jamInfo.value?.joinUrl?.trim() || '')

const qrMatrix = computed(() => {
  if (!jamJoinUrl.value) return null
  const encoded = encode(jamJoinUrl.value, { ecc: 'M', border: 2 })
  let d = ''
  for (let y = 0; y < encoded.data.length; y++) {
    const row = encoded.data[y]
    if (!row) continue
    for (let x = 0; x < row.length; x++) {
      if (row[x]) {
        d += `M${x},${y}h1v1h-1z`
      }
    }
  }
  return { size: encoded.size, path: d }
})

watch(
  () => playerStore.isJam,
  (active) => {
    if (!active) {
      inviteOpen.value = false
    }
  },
)

onUnmounted(() => {
  if (copiedTimer) clearTimeout(copiedTimer)
})

function playQueueTrack(track: Track) {
  void playerStore.play(track.uri, playerStore.state.contextUri || '')
}

function playRecentTrack(track: Track) {
  void playerStore.play(track.uri)
}

function openArtist(artist: Artist) {
  if (!artist.uri) return
  void libraryStore.openArtist(artist)
}

async function copyInviteUrl() {
  if (!jamJoinUrl.value) return
  try {
    await navigator.clipboard.writeText(jamJoinUrl.value)
    copied.value = true
    toast.success(t('queue.linkCopied'))
    if (copiedTimer) clearTimeout(copiedTimer)
    copiedTimer = setTimeout(() => {
      copied.value = false
    }, 1800)
  } catch {
    toast.error(t('queue.linkCopyError'))
  }
}

function onJamControlChange(next: boolean) {
  void playerStore.setJamControl(Boolean(next))
}
</script>

<template>
  <aside class="w-[296px] shrink-0 rounded-lg bg-card flex flex-col overflow-hidden">
    <div class="px-3 flex items-center justify-between gap-2 shrink-0 border-b border-border/60 h-11">
      <div class="flex items-center gap-1 min-w-0 h-full" role="tablist" :aria-label="t('queue.panelAria')">
        <button
          type="button"
          role="tab"
          :aria-selected="activeTab === 'queue'"
          :class="[
            'h-full px-2 text-xs font-semibold border-b-2 transition-colors cursor-pointer whitespace-nowrap',
            activeTab === 'queue'
              ? 'border-primary text-foreground'
              : 'border-transparent text-muted-foreground hover:text-foreground',
          ]"
          @click="activeTab = 'queue'"
        >
          {{ t('queue.tabQueue') }}
        </button>

        <button
          type="button"
          role="tab"
          :aria-selected="activeTab === 'recent'"
          :class="[
            'h-full px-2 text-xs font-semibold border-b-2 transition-colors cursor-pointer whitespace-nowrap',
            activeTab === 'recent'
              ? 'border-primary text-foreground'
              : 'border-transparent text-muted-foreground hover:text-foreground',
          ]"
          @click="activeTab = 'recent'"
        >
          {{ t('queue.tabRecent') }}
        </button>
      </div>

      <button
        type="button"
        :aria-label="t('queue.close')"
        class="size-7 rounded-full flex items-center justify-center text-muted-foreground hover:text-foreground hover:bg-accent transition-colors cursor-pointer shrink-0"
        @click="playerStore.toggleQueue()"
      >
        <X class="size-4" />
      </button>
    </div>

    <ScrollArea class="flex-1 min-h-0 px-2 py-3">
      <div v-if="activeTab === 'queue'" class="flex flex-col gap-4 pr-1">
        <div
          v-if="playerStore.isJam"
          class="mx-1 rounded-lg bg-secondary/60 p-3 flex flex-col gap-3"
        >
          <div class="flex items-center justify-between gap-2">
            <div class="min-w-0 flex-1">
              <p class="text-sm font-semibold text-foreground truncate">
                {{ jamTitle }}
              </p>
              <p class="text-[11px] text-muted-foreground tabular-nums">
                <span v-if="jamMembers.length > 0">{{ t('queue.jamMembers', { count: jamMembers.length }) }}</span>
                <span v-else>{{ t('queue.jamActiveSession') }}</span>
              </p>
            </div>

            <div v-if="jamMembers.length > 0" class="flex items-center -space-x-2 shrink-0">
              <template v-for="(member, idx) in jamMembers.slice(0, 4)" :key="member.id || idx">
                <img
                  v-if="member.imageUrl"
                  :src="member.imageUrl"
                  :alt="member.displayName || member.username"
                  :title="member.displayName || member.username"
                  class="size-6 rounded-full ring-2 ring-card object-cover bg-accent"
                  decoding="async"
                >
                <span
                  v-else
                  :title="member.displayName || member.username"
                  class="size-6 rounded-full ring-2 ring-card bg-accent text-foreground text-[10px] font-semibold flex items-center justify-center"
                >
                  {{ (member.displayName || member.username || '?').slice(0, 1).toUpperCase() }}
                </span>
              </template>
            </div>
          </div>

          <div class="flex items-center gap-2">
            <button
              type="button"
              :class="[
                'flex-1 h-8 rounded-full px-3 text-xs font-medium flex items-center justify-center gap-1.5 transition-colors cursor-pointer',
                inviteOpen
                  ? 'bg-primary text-primary-foreground'
                  : 'bg-accent text-foreground hover:bg-card',
              ]"
              @click="inviteOpen = !inviteOpen"
            >
              <UserPlus class="size-3.5 shrink-0" />
              <span>{{ t('queue.invite') }}</span>
            </button>

            <button
              type="button"
              class="h-8 rounded-full px-3 bg-accent hover:bg-destructive/20 hover:text-destructive text-foreground text-xs font-medium flex items-center justify-center gap-1.5 transition-colors cursor-pointer"
              @click="playerStore.endOrLeaveJam()"
            >
              <LogOut class="size-3.5 shrink-0" />
              <span>{{ jamInfo?.isHost ? t('queue.endJam') : t('queue.leaveJam') }}</span>
            </button>
          </div>

          <div
            v-if="inviteOpen"
            class="rounded-md bg-card p-3 flex flex-col items-center gap-2.5 text-center"
          >
            <p class="text-xs font-semibold text-foreground">
              {{ t('queue.inviteTitle') }}
            </p>

            <template v-if="jamJoinUrl && qrMatrix">
              <div class="bg-white p-2 rounded-md">
                <svg
                  :viewBox="`0 0 ${qrMatrix.size} ${qrMatrix.size}`"
                  class="size-32 block"
                  role="img"
                  :aria-label="t('queue.inviteQrAria')"
                >
                  <path :d="qrMatrix.path" fill="#111111" />
                </svg>
              </div>

              <button
                type="button"
                class="w-full h-8 rounded-full bg-secondary hover:bg-accent text-foreground text-xs font-medium flex items-center justify-center gap-1.5 transition-colors cursor-pointer"
                @click="copyInviteUrl"
              >
                <Check v-if="copied" class="size-3.5 text-primary shrink-0" />
                <Copy v-else class="size-3.5 shrink-0" />
                <span>{{ copied ? t('queue.copied') : t('queue.copyLink') }}</span>
              </button>
            </template>

            <p v-else class="text-[11px] leading-relaxed text-muted-foreground">
              {{ t('queue.inviteUnsupported') }}
            </p>
          </div>

          <div
            v-if="jamInfo?.supported && jamInfo?.isHost"
            class="flex items-center justify-between gap-2 pt-1 border-t border-border/50"
          >
            <span class="text-[11px] text-muted-foreground leading-snug">
              {{ t('queue.allowControl') }}
            </span>
            <SwitchRoot
              :model-value="Boolean(jamInfo.allowControl)"
              :aria-label="t('queue.allowControl')"
              class="w-9 h-5 rounded-full bg-card data-[state=checked]:bg-primary transition-colors relative shrink-0 cursor-pointer"
              @update:model-value="onJamControlChange"
            >
              <SwitchThumb class="block size-3.5 rounded-full bg-foreground translate-x-0.5 data-[state=checked]:translate-x-5 transition-transform" />
            </SwitchRoot>
          </div>
        </div>

        <div class="flex flex-col gap-1.5">
          <p class="px-2 text-xs font-semibold text-muted-foreground uppercase tracking-wider">
            {{ t('queue.nowPlaying') }}
          </p>

          <TrackContextMenu v-if="playerStore.currentTrack" :track="playerStore.currentTrack">
            <div class="flex items-center gap-3 p-2 rounded-md bg-secondary/70 cursor-default">
              <img
                v-if="playerStore.currentTrack.album?.imageUrl"
                :src="playerStore.currentTrack.album.imageUrl"
                :alt="playerStore.currentTrack.name"
                class="size-11 rounded object-cover shrink-0 bg-secondary"
                decoding="async"
              >
              <div
                v-else
                class="size-11 rounded bg-secondary text-muted-foreground flex items-center justify-center shrink-0"
              >
                <Music2 class="size-4" />
              </div>

              <div class="min-w-0 flex-1">
                <p class="text-sm font-medium text-primary truncate">
                  {{ playerStore.currentTrack.name }}
                </p>
                <p class="text-xs text-muted-foreground truncate">
                  <template v-if="playerStore.currentTrack.artists?.length">
                    <template v-for="(artist, idx) in playerStore.currentTrack.artists" :key="artist.uri || idx">
                      <button
                        v-if="artist.uri"
                        type="button"
                        class="hover:text-foreground hover:underline cursor-pointer"
                        @click="openArtist(artist)"
                      >
                        {{ artist.name }}
                      </button>
                      <span v-else>{{ artist.name }}</span>
                      <span v-if="idx < playerStore.currentTrack.artists.length - 1">, </span>
                    </template>
                  </template>
                  <span v-else>{{ formatArtists(playerStore.currentTrack.artists) }}</span>
                </p>
              </div>

              <Volume2
                v-if="playerStore.isPlaying"
                class="size-4 text-primary shrink-0 mr-1"
              />
            </div>
          </TrackContextMenu>

          <p
            v-else
            class="px-2 py-2 text-xs text-muted-foreground"
          >
            {{ t('queue.nothingPlaying') }}
          </p>
        </div>

        <div class="flex flex-col gap-1">
          <div class="px-2 flex items-center justify-between gap-2">
            <p class="text-xs font-semibold text-muted-foreground uppercase tracking-wider">
              {{ t('queue.nextUp') }}
            </p>
            <span
              v-if="playerStore.effectiveQueue.length > 0"
              class="text-[11px] text-muted-foreground tabular-nums"
            >
              {{ playerStore.effectiveQueue.length }}
            </span>
          </div>

          <template v-if="playerStore.loadingContextQueue && playerStore.effectiveQueue.length === 0">
            <div v-for="idx in 5" :key="idx" class="flex items-center gap-2.5 p-2">
              <Skeleton class="size-10 rounded-sm shrink-0" />
              <div class="flex-1 space-y-1.5 min-w-0">
                <Skeleton class="h-3.5 w-3/4" />
                <Skeleton class="h-3 w-1/2" />
              </div>
            </div>
          </template>

          <div
            v-else-if="playerStore.effectiveQueue.length === 0"
            class="px-2 py-8 flex flex-col items-center justify-center gap-2 text-center text-muted-foreground"
          >
            <ListOrdered class="size-8 opacity-50" />
            <p class="text-xs">
              {{ t('queue.empty') }}
            </p>
          </div>

          <TrackContextMenu
            v-for="(track, index) in playerStore.effectiveQueue"
            v-else
            :key="`${track.uri}-${index}`"
            :track="track"
          >
            <button
              type="button"
              class="w-full flex items-center gap-2.5 p-2 rounded-md text-left hover:bg-accent/70 transition-colors cursor-pointer group"
              @click="playQueueTrack(track)"
            >
              <img
                v-if="track.album?.imageUrl"
                :src="track.album.imageUrl"
                :alt="track.name"
                class="size-10 rounded-sm object-cover shrink-0 bg-secondary"
                loading="lazy"
                decoding="async"
              >
              <div
                v-else
                class="size-10 rounded-sm bg-secondary text-muted-foreground flex items-center justify-center shrink-0"
              >
                <Music2 class="size-4" />
              </div>

              <div class="min-w-0 flex-1">
                <p class="text-sm font-medium text-foreground truncate group-hover:text-primary transition-colors">
                  {{ track.name }}
                </p>
                <p class="text-xs text-muted-foreground truncate">
                  {{ formatArtists(track.artists) }}
                </p>
              </div>

              <span
                v-if="track.durationMs > 0"
                class="text-[11px] text-muted-foreground tabular-nums shrink-0"
              >
                {{ formatDuration(track.durationMs) }}
              </span>
            </button>
          </TrackContextMenu>
        </div>
      </div>

      <div v-else class="flex flex-col gap-1 pr-1">
        <div
          v-if="playerStore.previousTracks.length === 0"
          class="px-2 py-12 flex flex-col items-center justify-center gap-2 text-center text-muted-foreground"
        >
          <History class="size-8 opacity-50" />
          <p class="text-xs">
            {{ t('queue.historyEmpty') }}
          </p>
        </div>

        <TrackContextMenu
          v-for="(track, index) in playerStore.previousTracks"
          v-else
          :key="`prev-${track.uri}-${index}`"
          :track="track"
        >
          <button
            type="button"
            class="w-full flex items-center gap-2.5 p-2 rounded-md text-left hover:bg-accent/70 transition-colors cursor-pointer group"
            @click="playRecentTrack(track)"
          >
            <img
              v-if="track.album?.imageUrl"
              :src="track.album.imageUrl"
              :alt="track.name"
              class="size-10 rounded-sm object-cover shrink-0 bg-secondary"
              loading="lazy"
              decoding="async"
            >
            <div
              v-else
              class="size-10 rounded-sm bg-secondary text-muted-foreground flex items-center justify-center shrink-0"
            >
              <Music2 class="size-4" />
            </div>

            <div class="min-w-0 flex-1">
              <p class="text-sm font-medium text-foreground truncate group-hover:text-primary transition-colors">
                {{ track.name }}
              </p>
              <p class="text-xs text-muted-foreground truncate">
                {{ formatArtists(track.artists) }}
              </p>
            </div>

            <span
              v-if="track.durationMs > 0"
              class="text-[11px] text-muted-foreground tabular-nums shrink-0"
            >
              {{ formatDuration(track.durationMs) }}
            </span>
          </button>
        </TrackContextMenu>
      </div>
    </ScrollArea>
  </aside>
</template>
