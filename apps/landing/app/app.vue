<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import { Boxes } from '@lucide/vue'
const { locale, locales, t, setLocale } = useI18n()
const local = useLocalePath()
const base = useRuntimeConfig().app.baseURL
const language = computed({
  get: () => locale.value,
  set: (value: string) => void setLocale(value as typeof locale.value),
})
const route = useRoute()
const page = computed(() => route.path.split('/')[2] || 'home')
const docs = computed(() => 'https://docs.casecount.de/' + locale.value + '/getting-started/first-item')
const site = useRuntimeConfig().public.siteUrl
const url = (lang: string) => site + '/' + lang + '/' + (page.value === 'home' ? '' : page.value + '/')
useHead(() => ({
  htmlAttrs: { lang: locale.value },
  title: t(page.value) + ' · Casecount',
  meta: [{ name: 'description', content: t(page.value + 'Description') }],
  link: [
    { rel: 'icon', href: base + 'favicon.svg' },
    { rel: 'canonical', href: url(locale.value) },
    ...locales.value.map(({ code }) => ({
      rel: 'alternate' as const,
      type: 'text/html',
      hreflang: code,
      href: url(code),
    })),
  ],
}))
</script>
<template>
  <div class="min-h-dvh flex flex-col">
    <a class="skip" href="#main">{{ t('skip') }}</a>
    <CustomSiteHeader
      v-model="language"
      container-class="frame"
      :home-to="local('/')"
      home-label="Casecount"
      :docs-url="docs"
      :docs-label="t('docs')"
      :nav-label="t('links')"
      :locales="locales.map((l) => ({ code: l.code, name: l.name || l.code }))"
      :language-label="t('language')"
      :theme-label="t('theme')"
      :light-label="t('light')"
      :dark-label="t('dark')"
      :system-label="t('system')"
    >
      <template #logo
        ><span class="flex items-center gap-2 text-xl tracking-tight"
          ><Boxes class="text-primary" aria-hidden="true" />Casecount</span
        ></template
      >
    </CustomSiteHeader>
    <main id="main" class="grow" tabindex="-1">
      <CustomPageFrame kind="full"><NuxtPage /></CustomPageFrame>
    </main>
    <CustomSiteFooter
      container-class="frame"
      copyright="© Casecount"
      repository-url="https://github.com/ostendorf-cloud/casecount"
      repository-label="GitHub"
      :docs-url="docs"
      :docs-label="t('docs')"
      :imprint-url="base + locale + '/imprint/'"
      :privacy-url="base + locale + '/privacy/'"
      :imprint-label="t('imprint')"
      :privacy-label="t('privacy')"
      :links-label="t('links')"
      :legal-label="t('legal')"
    />
  </div>
</template>
<style>
:root {
  --primary: oklch(0.48 0.13 255);
  --primary-foreground: var(--background);
}
:root.dark {
  --primary: oklch(0.72 0.11 255);
}
.frame {
  padding-inline: clamp(1.25rem, 5vw, 9rem);
}
.skip {
  position: absolute;
  left: -100vw;
}
.skip:focus {
  left: 1rem;
  top: 1rem;
  z-index: 60;
  background: var(--background);
  padding: 0.5rem;
}
:focus-visible {
  outline: 3px solid var(--primary) !important;
  outline-offset: 3px;
}
</style>
