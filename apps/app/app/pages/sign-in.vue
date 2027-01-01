<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import { Boxes } from '@lucide/vue'
import { settingsLabels } from '#ui/settings'
const { t, locale, locales } = useI18n()
const labels = computed(() => settingsLabels[locale.value])
const switchTo = useSwitchLocalePath()
const { $settings } = useNuxtApp()
const { data: provider, isLoading } = useSignInProvider()
function signIn() {
  location.assign('/v1/auth/sign-in')
}
onMounted(() => {
  const title = document.querySelector('main h1') as HTMLElement
  title.tabIndex = -1
  title.focus()
})
</script>
<template>
  <div class="mx-auto max-w-[1280px] grid min-h-screen grid-rows-[auto_1fr_auto] p-5">
    <div class="flex justify-end gap-2">
      <CustomLanguageSwitch
        :model-value="locale"
        :locales="locales.map(({ code, name }) => ({ code, name: name || code }))"
        :label="labels.language"
        @update:model-value="navigateTo(switchTo($event as typeof locale))"
      />
      <CustomThemeSwitch
        :label="labels.theme"
        :light-label="labels.light"
        :dark-label="labels.dark"
        :system-label="labels.system"
      />
    </div>
    <div class="grid items-center">
      <CustomSignIn
        primary
        :provider="{ id: 'external' }"
        :heading="t('signIn')"
        :busy="isLoading"
        :button-label="provider ? t('signInWith', { provider }) : t('signIn')"
        @choose="signIn"
      >
        <template #logo
          ><div class="flex items-center gap-2 font-semibold">
            <Boxes aria-hidden="true" />Casecount
          </div></template
        >
      </CustomSignIn>
    </div>
    <div class="flex justify-center gap-4 text-sm">
      <a :href="$settings.imprint_url">{{ t('imprint') }}</a>
      <a :href="$settings.privacy_url">{{ t('privacy') }}</a>
    </div>
  </div>
</template>
