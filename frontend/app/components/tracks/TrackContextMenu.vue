<script setup lang="ts">
import {
  ChevronRight,
  Copy,
  Disc3,
  Heart,
  Link2,
  ListEnd,
  ListPlus,
  Radio,
  Share2,
  Trash2,
  UserRound,
} from '@lucide/vue'
import {
  ContextMenuContent,
  ContextMenuItem,
  ContextMenuPortal,
  ContextMenuRoot,
  ContextMenuSeparator,
  ContextMenuSub,
  ContextMenuSubContent,
  ContextMenuSubTrigger,
  ContextMenuTrigger,
} from 'reka-ui'
import { toast } from 'vue-sonner'
import type { Artist, Track } from '~/bindings/spotygo/internal/domain/models'

const props = defineProps<{
  track: Track
  playlistUri?: string
  canRemoveFromPlaylist?: boolean
}>()

const libraryStore = useLibraryStore()
const playerStore = usePlayerStore()

const isLiked = computed(() => Boolean(props.track.uri && libraryStore.likedMap[props.track.uri]))
const artistsWithUri = computed(() => (props.track.artists ?? []).filter((a): a is Artist => Boolean(a.uri)))
const showRemove = computed(() => Boolean(props.playlistUri && props.canRemoveFromPlaylist))

const trackShareUrl = computed(() => {
  const id = props.track.id || props.track.uri.split(':')[2] || ''
  return id ? `https://open.spotify.com/track/${id}` : ''
})

async function copyText(text: string, message: string) {
  if (!text) return
  try {
    await navigator.clipboard.writeText(text)
    toast.success(message)
  } catch {
    toast.error('Не удалось скопировать в буфер обмена')
  }
}

function removeFromCurrentPlaylist() {
  if (!props.playlistUri) return
  void libraryStore.removeTrackFromPlaylist(props.playlistUri, props.track.uri)
}

function openSingleArtist() {
  const first = artistsWithUri.value[0]
  if (!first) return
  void libraryStore.openArtist(first)
}
</script>

<template>
  <ContextMenuRoot>
    <ContextMenuTrigger as-child>
      <slot />
    </ContextMenuTrigger>

    <ContextMenuPortal>
      <ContextMenuContent
        :side-offset="4"
        class="z-50 min-w-[236px] rounded-md bg-popover border border-border p-1 text-popover-foreground shadow-xl outline-none"
      >
        <ContextMenuSub>
          <ContextMenuSubTrigger class="flex items-center justify-between gap-2 rounded-sm px-2.5 py-2 text-xs font-medium text-foreground outline-none select-none cursor-pointer data-[highlighted]:bg-accent data-[state=open]:bg-accent">
            <span class="flex items-center gap-2.5">
              <ListPlus class="size-4 text-muted-foreground shrink-0" />
              <span>Добавить в плейлист</span>
            </span>
            <ChevronRight class="size-3.5 text-muted-foreground shrink-0" />
          </ContextMenuSubTrigger>

          <ContextMenuPortal>
            <ContextMenuSubContent
              :side-offset="6"
              class="z-50 min-w-[210px] max-h-64 overflow-y-auto track-scroll rounded-md bg-popover border border-border p-1 text-popover-foreground shadow-xl outline-none"
            >
              <div
                v-if="libraryStore.editablePlaylists.length === 0"
                class="px-2.5 py-2 text-xs text-muted-foreground"
              >
                Нет редактируемых плейлистов
              </div>
              <ContextMenuItem
                v-for="playlist in libraryStore.editablePlaylists"
                :key="playlist.uri"
                class="flex items-center gap-2 rounded-sm px-2.5 py-2 text-xs font-medium text-foreground outline-none select-none cursor-pointer data-[highlighted]:bg-accent truncate"
                @select="libraryStore.addTrackToPlaylist(playlist.uri, track.uri)"
              >
                <span class="truncate">{{ playlist.name }}</span>
              </ContextMenuItem>
            </ContextMenuSubContent>
          </ContextMenuPortal>
        </ContextMenuSub>

        <ContextMenuItem
          class="flex items-center gap-2.5 rounded-sm px-2.5 py-2 text-xs font-medium text-foreground outline-none select-none cursor-pointer data-[highlighted]:bg-accent"
          @select="libraryStore.toggleLike(track.uri)"
        >
          <Heart :class="['size-4 shrink-0', isLiked ? 'text-primary fill-current' : 'text-muted-foreground']" />
          <span>{{ isLiked ? 'Удалить из «Любимых треков»' : 'Добавить в «Любимые треки»' }}</span>
        </ContextMenuItem>

        <ContextMenuItem
          class="flex items-center gap-2.5 rounded-sm px-2.5 py-2 text-xs font-medium text-foreground outline-none select-none cursor-pointer data-[highlighted]:bg-accent"
          @select="playerStore.addToQueue(track.uri)"
        >
          <ListEnd class="size-4 text-muted-foreground shrink-0" />
          <span>Добавить в очередь</span>
        </ContextMenuItem>

        <ContextMenuItem
          v-if="showRemove"
          class="flex items-center gap-2.5 rounded-sm px-2.5 py-2 text-xs font-medium text-foreground outline-none select-none cursor-pointer data-[highlighted]:bg-accent"
          @select="removeFromCurrentPlaylist"
        >
          <Trash2 class="size-4 text-muted-foreground shrink-0" />
          <span>Удалить из плейлиста</span>
        </ContextMenuItem>

        <ContextMenuSeparator class="my-1 h-px bg-border" />

        <ContextMenuItem
          class="flex items-center gap-2.5 rounded-sm px-2.5 py-2 text-xs font-medium text-foreground outline-none select-none cursor-pointer data-[highlighted]:bg-accent"
          @select="libraryStore.openTrackRadio(track)"
        >
          <Radio class="size-4 text-muted-foreground shrink-0" />
          <span>К радио по треку</span>
        </ContextMenuItem>

        <ContextMenuItem
          v-if="artistsWithUri.length === 1"
          class="flex items-center gap-2.5 rounded-sm px-2.5 py-2 text-xs font-medium text-foreground outline-none select-none cursor-pointer data-[highlighted]:bg-accent"
          @select="openSingleArtist"
        >
          <UserRound class="size-4 text-muted-foreground shrink-0" />
          <span>К исполнителю</span>
        </ContextMenuItem>

        <ContextMenuSub v-else-if="artistsWithUri.length > 1">
          <ContextMenuSubTrigger class="flex items-center justify-between gap-2 rounded-sm px-2.5 py-2 text-xs font-medium text-foreground outline-none select-none cursor-pointer data-[highlighted]:bg-accent data-[state=open]:bg-accent">
            <span class="flex items-center gap-2.5">
              <UserRound class="size-4 text-muted-foreground shrink-0" />
              <span>К исполнителю</span>
            </span>
            <ChevronRight class="size-3.5 text-muted-foreground shrink-0" />
          </ContextMenuSubTrigger>

          <ContextMenuPortal>
            <ContextMenuSubContent
              :side-offset="6"
              class="z-50 min-w-[190px] rounded-md bg-popover border border-border p-1 text-popover-foreground shadow-xl outline-none"
            >
              <ContextMenuItem
                v-for="artist in artistsWithUri"
                :key="artist.uri"
                class="flex items-center gap-2 rounded-sm px-2.5 py-2 text-xs font-medium text-foreground outline-none select-none cursor-pointer data-[highlighted]:bg-accent"
                @select="libraryStore.openArtist(artist)"
              >
                <span class="truncate">{{ artist.name }}</span>
              </ContextMenuItem>
            </ContextMenuSubContent>
          </ContextMenuPortal>
        </ContextMenuSub>

        <ContextMenuItem
          v-if="track.album?.uri"
          class="flex items-center gap-2.5 rounded-sm px-2.5 py-2 text-xs font-medium text-foreground outline-none select-none cursor-pointer data-[highlighted]:bg-accent"
          @select="libraryStore.openAlbum(track.album)"
        >
          <Disc3 class="size-4 text-muted-foreground shrink-0" />
          <span>К альбому</span>
        </ContextMenuItem>

        <ContextMenuSeparator class="my-1 h-px bg-border" />

        <ContextMenuSub>
          <ContextMenuSubTrigger class="flex items-center justify-between gap-2 rounded-sm px-2.5 py-2 text-xs font-medium text-foreground outline-none select-none cursor-pointer data-[highlighted]:bg-accent data-[state=open]:bg-accent">
            <span class="flex items-center gap-2.5">
              <Share2 class="size-4 text-muted-foreground shrink-0" />
              <span>Поделиться</span>
            </span>
            <ChevronRight class="size-3.5 text-muted-foreground shrink-0" />
          </ContextMenuSubTrigger>

          <ContextMenuPortal>
            <ContextMenuSubContent
              :side-offset="6"
              class="z-50 min-w-[220px] rounded-md bg-popover border border-border p-1 text-popover-foreground shadow-xl outline-none"
            >
              <ContextMenuItem
                v-if="trackShareUrl"
                class="flex items-center gap-2.5 rounded-sm px-2.5 py-2 text-xs font-medium text-foreground outline-none select-none cursor-pointer data-[highlighted]:bg-accent"
                @select="copyText(trackShareUrl, 'Ссылка на трек скопирована')"
              >
                <Copy class="size-4 text-muted-foreground shrink-0" />
                <span>Скопировать ссылку на трек</span>
              </ContextMenuItem>

              <ContextMenuItem
                v-if="track.uri"
                class="flex items-center gap-2.5 rounded-sm px-2.5 py-2 text-xs font-medium text-foreground outline-none select-none cursor-pointer data-[highlighted]:bg-accent"
                @select="copyText(track.uri, 'Spotify URI скопирован')"
              >
                <Link2 class="size-4 text-muted-foreground shrink-0" />
                <span>Скопировать Spotify URI</span>
              </ContextMenuItem>
            </ContextMenuSubContent>
          </ContextMenuPortal>
        </ContextMenuSub>
      </ContextMenuContent>
    </ContextMenuPortal>
  </ContextMenuRoot>
</template>
