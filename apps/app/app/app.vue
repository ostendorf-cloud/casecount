<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import { settingsLabels } from '#ui/settings'
import { Boxes, SunMoon } from '@lucide/vue'
const { t, locale } = useI18n()
const theme = useColorMode()
const { $settings } = useNuxtApp()
const switchTo = useSwitchLocalePath()
const path = useLocalePath()
const route = useRoute()
const workspace = computed(() =>
  ['/equipment', '/jobs', '/account', '/settings'].some((page) => route.path.includes(page)),
)
const identity = useState<{ id: string; name: string } | null>('identity')
const labels = computed(() => settingsLabels[locale.value])
const personal = computed(() => /\/(account|settings)$/.test(route.path))
const other = computed(() => (locale.value === 'de-DE' ? 'en-US' : 'de-DE'))
useHead(() => ({ htmlAttrs: { lang: locale.value }, title: 'Casecount' }))
watch(
  locale,
  (l) => {
    try {
      if (route.path !== '/') localStorage.setItem('language', l)
    } catch {
      /* The account page offers a retry. */
    }
  },
  { immediate: true },
)
const failed = ref(false)
</script>
<template>
  <UiTooltipProvider>
    <a class="skip" href="#main">{{ t('skip') }}</a>
    <main v-if="route.path.endsWith('/sign-in')" id="main" tabindex="-1">
      <NuxtPage :page-key="(r) => r.path" />
    </main>
    <div v-else class="shell">
      <aside>
        <strong><Boxes aria-hidden="true" />Casecount</strong>
        <NuxtLink v-if="workspace" :to="path('/equipment')">{{ t('equipment') }}</NuxtLink>
        <NuxtLink v-if="workspace" :to="path('/jobs')">{{ t('jobs') }}</NuxtLink>

        <footer>
          <UiSidebarProvider v-if="workspace && identity" class="min-h-0 w-full">
            <CustomUserMenu
              :name="identity.name"
              :account-id="identity.id"
              :labels="{ ...labels, menu: t('menu'), settings: t('settings'), signOut: t('out') }"
              :account-navigation="{
                accountTo: path('/account'),
                settingsTo: path('/settings'),
                label: t('account'),
                accountDescription: labels.appearance,
                settingsDescription: t('business'),
              }"
              @sign-out="signOut().catch(() => (failed = true))"
            />
          </UiSidebarProvider>
          <UiButton
            v-else-if="workspace && identity === null"
            variant="outline"
            @click="signOut().catch(() => (failed = true))"
            >{{ t('out') }}</UiButton
          >
          <template v-if="!workspace">
            <NuxtLink :to="switchTo(other).split('#')[0]" :lang="other">{{
              other === 'de-DE' ? 'Deutsch' : 'English'
            }}</NuxtLink>
            <UiButton
              variant="outline"
              :aria-label="t('theme')"
              @click="theme.preference = theme.value === 'dark' ? 'light' : 'dark'"
              ><SunMoon aria-hidden="true"
            /></UiButton>
          </template>
          <p v-if="failed" role="alert">{{ t('failed') }}</p>
          <a :href="$settings.imprint_url">{{ t('imprint') }}</a><a :href="$settings.privacy_url">{{
            t('privacy')
          }}</a>
        </footer>
      </aside>
      <main id="main" tabindex="-1">
        <NuxtPage v-if="personal" :page-key="(r) => r.path" />
        <CustomPageFrame v-else kind="full" class="ordinary"
          ><NuxtPage :page-key="(r) => r.path"
        /></CustomPageFrame>
      </main>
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
:where(.ordinary) header,
aside footer,
.row {
  display: flex;
  align-items: center;
  gap: 1rem;
  flex-wrap: wrap;
}
aside strong {
  font-size: 1.25rem;
}
:where(.ordinary) section > header {
  justify-content: space-between;
}
aside footer {
  min-width: 0;
  margin-top: auto;
  font-size: 0.9rem;
}
.shell main {
  padding: clamp(1rem, 2vw, 2rem);
  min-width: 0;
  overflow-wrap: anywhere;
}
:where(.ordinary) section > * + * {
  margin-top: 1.2rem;
}
:where(.ordinary) h1 {
  font-size: 2rem;
  font-weight: 600;
  letter-spacing: -0.03em;
}
:where(.ordinary) h2 {
  font-size: 1.25rem;
  font-weight: 600;
}
:where(.ordinary) a {
  color: var(--primary);
  text-underline-offset: 0.25rem;
}
:where(.ordinary) a:hover {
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
:where(.ordinary) form,
:where(.ordinary) article,
.panel {
  padding: 1.3rem;
  border: 1px solid var(--border);
  border-radius: 0.8rem;
  background: var(--card);
}
:where(.ordinary) form,
.panel {
  display: grid;
  gap: 1rem;
}
:where(.ordinary) label {
  display: grid;
  gap: 0.4rem;
  font-size: 0.9rem;
  font-weight: 500;
  min-width: 0;
}
:where(.ordinary) select,
.business-controls select,
.business-controls input,
:where(.ordinary) input:not([type='checkbox']),
:where(.ordinary) textarea {
  background: var(--background);
  border: 1px solid var(--input);
  border-radius: 0.5rem;
  padding: 0.6rem;
  min-width: 0;
  width: 100%;
  font-size: 1rem;
}
:where(.ordinary) button,
:where(.ordinary) select {
  cursor: pointer;
}
@media screen and (min-width: 64rem) {
  :where(.ordinary) form:not(.filters),
  :where(.ordinary) fieldset.panel {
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
  max-width: 40rem;
}
.item {
  display: grid;
  grid-template-columns: minmax(0, 1fr) repeat(3, 7rem);
  align-items: center;
  gap: 1rem;
  padding: 1rem 0;
  border-bottom: 1px solid var(--border);
}
:where(.ordinary) small {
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
  aside footer {
    gap: 0.65rem;
  }
  :where(.ordinary) button,
  aside footer a {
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

:where(.ordinary) summary {
  cursor: pointer;
  padding-block: 0.65rem;
}
:where(.ordinary) details,
:where(.ordinary) fieldset,
:where(.ordinary) article,
.panel,
.row > * {
  min-width: 0;
  max-width: 100%;
}
:where(.ordinary) details {
  overflow: auto;
}
:where(.ordinary) article > * + * {
  margin-top: 0.7rem;
}
dialog.panel:not([open]) {
  display: none;
}
dialog.panel {
  margin: auto;
  max-width: min(32rem, 94vw);
  color: var(--foreground);
}
dialog.panel::backdrop {
  background: rgb(0 0 0 / 40%);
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
  :where(.ordinary) article {
    break-inside: avoid;
  }
  body,
  main,
  :where(.ordinary) article {
    background: white !important;
    color: black !important;
  }
}
</style>
