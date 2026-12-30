// SPDX-License-Identifier: Elastic-2.0

export default defineNuxtConfig({
  compatibilityDate: '2026-12-01',
  devtools: { enabled: false },
  telemetry: false,

  extends: ['@ostendorf-cloud/ui'],

  modules: ['@nuxt/eslint', '@nuxtjs/i18n'],

  typescript: {
    strict: true,
    typeCheck: false,
  },

  devServer: { host: '127.0.0.1', port: 3200 },
  runtimeConfig: { public: { siteUrl: process.env.LANDING_SITE_URL || 'http://127.0.0.1:3200' } },
  nitro: {
    compressPublicAssets: true,
    prerender: {
      failOnError: true,
      routes: [
        '/index.html',
        ...['de-DE', 'en-US'].flatMap((l) => ['', 'imprint', 'privacy'].map((p) => '/' + l + '/' + p)),
      ],
    },
  },
  i18n: {
    strategy: 'prefix',
    defaultLocale: 'en-US',
    locales: [
      { code: 'en-US', language: 'en-US', name: 'English', file: 'en-US.json' },
      { code: 'de-DE', language: 'de-DE', name: 'Deutsch', file: 'de-DE.json' },
    ],
    detectBrowserLanguage: false,
  },
})
