<script setup lang="ts">
import PlaylistCard from '~/components/playlists/PlaylistCard.vue'
import { Skeleton } from '~/components/ui/skeleton'
import { GENRES, genreColor } from '~/utils/genres'

const libraryStore = useLibraryStore()
const { t } = useI18n()

const scrollRef = ref<HTMLElement | null>(null)
const genre = computed(() => libraryStore.activeGenre)

watch(genre, () => {
  if (scrollRef.value) scrollRef.value.scrollTop = 0
})
</script>

<template>
  <section class="flex-1 min-w-0 min-h-0 rounded-lg bg-card flex flex-col overflow-hidden">
    <div ref="scrollRef" class="flex-1 min-h-0 overflow-y-auto overflow-x-hidden track-scroll">
      <template v-if="genre">
        <header
          class="px-6 pt-16 pb-6 text-white"
          :style="{ backgroundColor: genreColor(genre) }"
        >
          <h1 class="font-heading text-4xl font-extrabold tracking-tight truncate">
            {{ t(genre.label) }}
          </h1>
        </header>

        <div class="p-6 grid grid-cols-2 sm:grid-cols-3 md:grid-cols-4 xl:grid-cols-5 2xl:grid-cols-6 gap-4">
          <template v-if="libraryStore.loadingGenre">
            <div v-for="idx in 12" :key="idx" class="p-3 flex flex-col gap-3">
              <Skeleton class="aspect-square w-full rounded-md" />
              <Skeleton class="h-3.5 w-3/4" />
            </div>
          </template>
          <template v-else>
            <PlaylistCard
              v-for="playlist in libraryStore.genrePlaylists"
              :key="playlist.uri"
              :playlist="playlist"
            />
          </template>
        </div>

        <p
          v-if="!libraryStore.loadingGenre && libraryStore.genrePlaylists.length === 0"
          class="px-6 pb-10 text-center text-sm text-muted-foreground"
        >
          {{ t('browse.empty') }}
        </p>
      </template>

      <div v-else class="px-6 py-6 flex flex-col gap-8">
        <h1 class="font-heading text-3xl font-extrabold tracking-tight">
          {{ t('browse.title') }}
        </h1>

        <section class="flex flex-col gap-3">
          <h2 class="font-heading text-xl font-bold tracking-tight">
            {{ t('browse.genres') }}
          </h2>

          <div class="grid grid-cols-[repeat(auto-fill,minmax(170px,1fr))] gap-3">
            <button
              v-for="item in GENRES"
              :key="item.id"
              type="button"
              class="relative h-24 rounded-lg p-3.5 flex items-start text-left text-white overflow-hidden hover:brightness-110 transition-[filter] cursor-pointer"
              :style="{ backgroundColor: genreColor(item) }"
              @click="libraryStore.openBrowse(item.id)"
            >
              <span class="relative z-10 font-heading text-base font-bold leading-tight">{{ t(item.label) }}</span>
              <component :is="item.icon" class="absolute -right-2 -bottom-2 size-16 rotate-[20deg] opacity-35" aria-hidden="true" />
            </button>
          </div>
        </section>

        <section v-if="libraryStore.featuredPlaylists.length > 0" class="defer-shelf flex flex-col gap-3">
          <h2 class="font-heading text-xl font-bold tracking-tight">
            {{ t('home.featured') }}
          </h2>

          <div class="grid grid-cols-2 sm:grid-cols-3 md:grid-cols-4 xl:grid-cols-5 2xl:grid-cols-6 gap-4">
            <PlaylistCard v-for="playlist in libraryStore.featuredPlaylists" :key="playlist.uri" :playlist="playlist" />
          </div>
        </section>
      </div>
    </div>
  </section>
</template>
