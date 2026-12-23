<script setup lang="ts">
import '@wailsio/runtime'
import 'vue-sonner/style.css'
import { toast } from 'vue-sonner'
import * as SystemService from '~/bindings/spotygo/internal/service/systemservice'
import type { PingResponse } from '~/bindings/spotygo/internal/service/models'

const result = ref<PingResponse | null>(null)
const loading = ref(false)

async function handlePing() {
  loading.value = true
  try {
    const res = await SystemService.Ping('Egor')
    result.value = res
    toast.success(res.message)
  } catch (err) {
    toast.error(`Ошибка вызова Go: ${String(err)}`)
  } finally {
    loading.value = false
  }
}
</script>

<template>
  <div class="min-h-screen bg-background text-foreground flex flex-col">
    <header
      class="h-[38px] w-full shrink-0 border-b border-border/50 flex items-center justify-center text-xs text-muted-foreground select-none"
      style="--wails-draggable: drag"
    >
      SpotyGo
    </header>

    <main class="flex-1 flex flex-col items-center justify-center gap-4 p-6">
      <h1 class="text-2xl font-semibold tracking-tight">SpotyGo</h1>
      <p class="text-sm text-muted-foreground">
        Wails v3 + Go + Nuxt 4 SPA + shadcn-vue
      </p>

      <Button :disabled="loading" @click="handlePing">
        {{ loading ? 'Calling Go...' : 'Ping Go Backend' }}
      </Button>

      <pre
        v-if="result"
        class="mt-2 rounded-lg border border-border bg-card p-4 text-xs text-card-foreground"
      >
        {{ JSON.stringify(result, null, 2) }}
      </pre>
    </main>
    <Toaster position="bottom-right" />
  </div>
</template>
