import { defineNuxtConfig } from 'nuxt/config'

export default defineNuxtConfig({
 compatibilityDate: '2026-01-01',
 ssr: false,
 pages: false,
 devtools: { enabled: false },
 devServer: { host: '0.0.0.0', port: 5173 },
 app: {
  rootId: 'app',
  head: {
   htmlAttrs: { lang: 'id' },
   title: 'FindingTrail | Workspace Pentest',
   viewport: 'width=device-width, initial-scale=1.0',
   meta: [{ name: 'referrer', content: 'no-referrer' }],
  },
 },
})
