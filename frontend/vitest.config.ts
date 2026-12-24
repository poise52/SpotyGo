import { fileURLToPath } from 'node:url'
import vue from '@vitejs/plugin-vue'
import Unimport from 'unimport/unplugin'
import { defineConfig } from 'vitest/config'

const root = fileURLToPath(new URL('.', import.meta.url))
const app = `${root}app`

export default defineConfig({
  plugins: [
    vue(),
    Unimport.vite({
      presets: ['vue', 'pinia'],
      dirs: [`${app}/composables`, `${app}/stores`, `${app}/utils`],
      dirsScanOptions: { fileFilter: (file) => !file.includes('.test.') },
      addons: { vueTemplate: true },
    }),
  ],
  resolve: { alias: { '~~': root, '~': app } },
  test: {
    environment: 'jsdom',
    include: ['app/**/*.test.ts'],
    setupFiles: ['./tests/setup.ts'],
    restoreMocks: true,
    unstubGlobals: true,
  },
})
