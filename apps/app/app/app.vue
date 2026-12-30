<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import { Boxes, SunMoon } from '@lucide/vue'
const { t, locale } = useI18n()
const theme = useColorMode()
const { $settings } = useNuxtApp()
const switchTo = useSwitchLocalePath()
const path = useLocalePath()
const route = useRoute()
const workspace = computed(() =>
  ['/equipment', '/jobs', '/account'].some((page) => route.path.includes(page)),
)
const other = computed(() => (locale.value === 'de-DE' ? 'en-US' : 'de-DE'))
useHead(() => ({ htmlAttrs: { lang: locale.value }, title: 'Casecount' }))
watch(
  locale,
  (l) => {
    if (route.path !== '/') localStorage.setItem('language', l)
  },
  { immediate: true },
)
const failed = ref(false)
</script>
<template>
  <UiTooltipProvider>
    <a class="skip" href="#main">{{ t('skip') }}</a>
    <div class="shell">
      <aside>
        <strong><Boxes aria-hidden="true" />Casecount</strong>
        <NuxtLink v-if="workspace" :to="path('/equipment')">{{ t('equipment') }}</NuxtLink>
        <NuxtLink v-if="workspace" :to="path('/jobs')">{{ t('jobs') }}</NuxtLink>
        <NuxtLink v-if="workspace" :to="path('/account')">{{ t('account') }}</NuxtLink>
        <footer>
          <NuxtLink :to="switchTo(other).split('#')[0]" :lang="other">{{
            other === 'de-DE' ? 'Deutsch' : 'English'
          }}</NuxtLink>
          <UiButton
            variant="outline"
            :aria-label="t('theme')"
            @click="theme.preference = theme.value === 'dark' ? 'light' : 'dark'"
            ><SunMoon aria-hidden="true"
          /></UiButton>
          <UiButton v-if="workspace" variant="outline" @click="signOut().catch(() => (failed = true))">{{
            t('out')
          }}</UiButton>
          <p v-if="failed" role="alert">{{ t('failed') }}</p>
          <a :href="$settings.imprint_url">{{ t('imprint') }}</a><a :href="$settings.privacy_url">{{
            t('privacy')
          }}</a>
        </footer>
      </aside>
      <main id="main" tabindex="-1"><NuxtPage :page-key="(r) => r.path" /></main>
    </div>
  </UiTooltipProvider>
</template>
<style>
.shell {
  display: grid;
  grid-template-columns: 15rem minmax(0, 1fr);
  min-height: 100vh;
}
aside {
  background: var(--sidebar);
  padding: 1.5rem;
  display: flex;
  flex-direction: column;
  gap: 2rem;
  border-right: 1px solid var(--border);
}
aside strong,
header,
footer,
.row {
  display: flex;
  align-items: center;
  gap: 1rem;
  flex-wrap: wrap;
}
aside strong {
  font-size: 1.25rem;
}
header {
  justify-content: space-between;
}
footer {
  margin-top: auto;
  font-size: 0.9rem;
}
main {
  padding: clamp(1rem, 4vw, 4rem);
  overflow-wrap: anywhere;
}
main > * + *,
section > * + * {
  margin-top: 1.2rem;
}
h1 {
  font-size: 2rem;
  font-weight: 650;
  letter-spacing: -0.03em;
}
h2 {
  font-size: 1.25rem;
  font-weight: 600;
}
a {
  color: var(--primary);
  text-underline-offset: 0.25rem;
}
a:hover {
  text-decoration: underline;
}
.skip {
  position: absolute;
  left: -100vw;
}
.skip:focus {
  left: 1rem;
  background: var(--background);
  padding: 1rem;
  z-index: 5;
}
form,
article,
.panel {
  padding: 1.3rem;
  border: 1px solid var(--border);
  border-radius: 0.8rem;
  background: var(--card);
}
form,
.panel {
  display: grid;
  gap: 1rem;
  max-width: 48rem;
}
label {
  display: grid;
  gap: 0.4rem;
  font-size: 0.9rem;
  font-weight: 500;
  min-width: 0;
}
select,
input:not([type='checkbox']),
textarea {
  background: var(--background);
  border: 1px solid var(--input);
  border-radius: 0.5rem;
  padding: 0.6rem;
  min-width: 0;
  width: 100%;
  font-size: 1rem;
}
button,
select {
  cursor: pointer;
}
@media screen and (min-width: 64rem) {
  form:not(.filters),
  fieldset.panel {
    max-width: none;
    grid-template-columns: repeat(2, minmax(0, 1fr));
    align-items: end;
  }
}
.filters {
  display: flex;
  align-items: end;
  flex-wrap: wrap;
  max-width: none;
}
.filters label:first-child {
  flex: 1 1 14rem;
}
.item {
  display: grid;
  grid-template-columns: minmax(0, 1fr) repeat(3, 7rem);
  align-items: center;
  gap: 1rem;
  padding: 1rem 0;
  border-bottom: 1px solid var(--border);
}
small {
  display: block;
  color: var(--muted-foreground);
  font-size: 0.875rem;
}
.total {
  font-size: 1.5rem;
  font-variant-numeric: tabular-nums;
}
[role='alert'] {
  color: var(--destructive);
}
:focus-visible {
  outline: 3px solid var(--primary);
  outline-offset: 3px;
}
@media (max-width: 760px) {
  .shell {
    display: block;
  }
  aside {
    padding: 1rem;
    gap: 0.75rem;
  }
  footer {
    gap: 0.65rem;
  }
  button,
  footer a {
    min-height: 44px;
    display: inline-flex;
    align-items: center;
  }
  .item {
    grid-template-columns: repeat(3, minmax(0, 1fr));
  }
  .item > :first-child {
    grid-column: 1 / -1;
  }
}

summary {
  cursor: pointer;
  padding-block: 0.65rem;
}
details,
fieldset,
article,
.panel,
.row > * {
  min-width: 0;
  max-width: 100%;
}
details {
  overflow: auto;
}
article > * + * {
  margin-top: 0.7rem;
}
.paper {
  display: none;
}
@media print {
  aside,
  .skip,
  .no-print {
    display: none !important;
  }
  .paper {
    display: block;
  }
  .shell {
    display: block;
  }
  article {
    break-inside: avoid;
  }
  body,
  main,
  article {
    background: white !important;
    color: black !important;
  }
}
</style>
