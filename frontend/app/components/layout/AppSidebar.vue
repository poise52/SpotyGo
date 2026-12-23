<script setup lang="ts">
import { Heart, ListMusic, Music2 } from '@lucide/vue'
import { ScrollArea } from '~/components/ui/scroll-area'
import { Separator } from '~/components/ui/separator'
import { Skeleton } from '~/components/ui/skeleton'

const libraryStore = useLibraryStore()
</script>

<template>
  <aside class="w-[264px] shrink-0 rounded-lg bg-card flex flex-col overflow-hidden">
    <div class="px-4 pt-3.5 pb-2.5 flex items-center justify-between gap-2 shrink-0">
      <div class="flex items-center gap-2 text-muted-foreground">
        <ListMusic class="size-4 shrink-0" />
        <h2 class="font-heading text-sm font-semibold">
          Медиатека
        </h2>
      </div>
      <span
        v-if="!libraryStore.loadingPlaylists && libraryStore.playlists.length > 0"
        class="text-xs text-muted-foreground tabular-nums"
      >
        {{ libraryStore.playlists.length }}
      </span>
    </div>

    <ScrollArea class="flex-1 min-h-0 px-2 pb-2">
      <div class="flex flex-col gap-0.5 pr-1">
        <button
          type="button"
          :class="[
            'w-full flex items-center gap-3 p-2 rounded-md text-left transition-colors cursor-pointer',
            libraryStore.activeView === 'liked'
              ? 'bg-accent text-foreground'
              : 'hover:bg-accent/60 text-foreground',
          ]"
          @click="libraryStore.openLiked()"
        >
          <div class="size-11 rounded bg-primary/15 text-primary flex items-center justify-center shrink-0">
            <Heart class="size-5 fill-current" />
          </div>
          <div class="min-w-0 flex-1">
            <p class="text-sm font-medium truncate">
              Любимые треки
            </p>
            <p class="text-xs text-muted-foreground truncate">
              Коллекция
            </p>
          </div>
        </button>

        <Separator class="my-2 opacity-60" />

        <template v-if="libraryStore.loadingPlaylists">
          <div
            v-for="idx in 7"
            :key="idx"
            class="flex items-center gap-3 p-2"
          >
            <Skeleton class="size-11 rounded shrink-0" />
            <div class="flex-1 space-y-2 min-w-0">
              <Skeleton class="h-3.5 w-3/4" />
              <Skeleton class="h-3 w-1/2" />
            </div>
          </div>
        </template>

        <template v-else>
          <button
            v-for="playlist in libraryStore.playlists"
            :key="playlist.id"
            type="button"
            :class="[
              'w-full flex items-center gap-3 p-2 rounded-md text-left transition-colors cursor-pointer',
              libraryStore.activeView === 'playlist' && libraryStore.activePlaylist?.id === playlist.id
                ? 'bg-accent text-foreground'
                : 'hover:bg-accent/60 text-foreground',
            ]"
            @click="libraryStore.openPlaylist(playlist)"
          >
            <img
              v-if="playlist.imageUrl"
              :src="playlist.imageUrl"
              :alt="playlist.name"
              class="size-11 rounded object-cover shrink-0 bg-secondary"
              loading="lazy"
            >
            <div
              v-else
              class="size-11 rounded bg-secondary text-muted-foreground flex items-center justify-center shrink-0"
            >
              <Music2 class="size-5" />
            </div>

            <div class="min-w-0 flex-1">
              <p class="text-sm font-medium truncate">
                {{ playlist.name }}
              </p>
              <p class="text-xs text-muted-foreground truncate tabular-nums">
                Плейлист · {{ playlist.trackCount }} треков
              </p>
            </div>
          </button>

          <p
            v-if="libraryStore.playlists.length === 0"
            class="px-2 py-6 text-center text-xs text-muted-foreground"
          >
            Плейлисты не найдены
          </p>
        </template>
      </div>
    </ScrollArea>
  </aside>
</template>
