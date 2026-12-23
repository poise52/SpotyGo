import tailwindcss from '@tailwindcss/vite'

export default defineNuxtConfig({
  compatibilityDate: '2025-07-15',
  devtools: { enabled: false },

  ssr: false,

  modules: [
    '@pinia/nuxt',
    'shadcn-nuxt',
  ],

  css: ['~/assets/css/tailwind.css'],

  vite: {
    plugins: [tailwindcss()],
  },

  app: {
    baseURL: '/',
    head: {
      title: 'SpotyGo',
      htmlAttrs: { class: 'dark' },
    },
  },

  nitro: {
    output: {
      dir: '.output',
      publicDir: 'dist',
    },
  },

  experimental: {
    appManifest: false,
    payloadExtraction: false,
  },

  router: {
    options: {
      hashMode: false,
    },
  },

  shadcn: {
    prefix: '',
    componentDir: './app/components/ui',
  },
})
