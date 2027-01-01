<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import { colorModeKey } from '#ui/color-mode'
import { settingsLabels } from '#ui/settings'
import { useQuery } from '@pinia/colada'
const { t, locale, locales } = useI18n()
const { $api } = useNuxtApp()
const route = useRoute()
const router = useRouter()
const path = useLocalePath()
const switchTo = useSwitchLocalePath()
const theme = useColorMode()
const currentUser = useCurrentUser()
const { data, error, refetch } = useQuery({ key: ['profile'], gcTime: 0, query: currentUser })
const preference = useState<string>('preference', () => '')
function persist() {
  try {
    localStorage.setItem('language', locale.value)
    if (theme.preference === 'system') localStorage.removeItem(colorModeKey)
    else localStorage.setItem(colorModeKey, theme.preference)
    preference.value = 'saved'
  } catch {
    preference.value = 'storageFailed'
  }
}
watch(() => theme.preference, persist)
async function language(code: string) {
  await navigateTo(switchTo(code as typeof locale.value))
  persist()
}
onBeforeRouteLeave((to) => {
  if (!to.path.endsWith('/account')) preference.value = ''
})
const labels = computed(() => settingsLabels[locale.value])
onMounted(() => document.querySelector<HTMLElement>('main h1')?.focus())

const busy = ref(false)
const message = ref('')
const dialog = ref<HTMLDialogElement>()
watchEffect(() => {
  if (data.value && route.query.confirm === '1') dialog.value?.showModal()
})
async function run(fn: () => Promise<void>) {
  if (busy.value) return
  busy.value = true
  message.value = ''
  try {
    await fn()
  } catch (e) {
    message.value = e instanceof Error && e.message === 'last_owner' ? 'last_owner' : 'failed'
  } finally {
    busy.value = false
  }
}
async function cancel() {
  dialog.value?.close()
  await router.replace({ query: { ...route.query, confirm: undefined } })
}
async function start() {
  location.assign(unwrap(await $api.POST('/v1/account/deletion/start')).url)
}
async function erase() {
  try {
    unwrap(await $api.POST('/v1/account/deletion/confirm', { body: { confirm: true } }))
  } catch (error) {
    await cancel()
    throw error
  }
  location.replace(path('/sign-in'))
}
</script>

<template>
  <div>
    <CustomAccountPage
      :labels="{
        ...labels,
        title: t('account'),
        description: t('accountDescription'),
        signIn: t('signIn'),
        devices: '',
        close: t('cancel'),
      }"
      :panels="{ delete: { label: t('deleteAccount') } }"
      :profile="
        data && {
          id: data.id,
          name: data.name,
          email: data.email,
          detail: data.businesses.length ? undefined : t('noAccess'),
        }
      "
      :loading="!data && !error"
      :error="error ? t('loadFailed') : undefined"
      @retry="refetch()"
    >
      <template #appearance>
        <CustomSettingsRow
          >{{ labels.language
          }}<template #control
            ><CustomLanguageSwitch
              show-name
              :model-value="locale"
              :locales="locales.map(({ code, name }) => ({ code, name: name || code }))"
              :label="labels.language"
              @update:model-value="language" /></template
        ></CustomSettingsRow>
        <CustomSettingsRow
          >{{ labels.theme
          }}<template #control
            ><CustomThemeSwitch
              inline
              :label="labels.theme"
              :light-label="labels.light"
              :dark-label="labels.dark"
              :system-label="labels.system" /></template
        ></CustomSettingsRow>
        <p v-if="preference" role="status">
          {{ t(preference) }}
          <UiButton v-if="preference === 'storageFailed'" @click="persist">{{ t('retry') }}</UiButton>
        </p>
      </template>
      <template #delete>
        <p>{{ t('erase') }}</p>
        <UiButton :disabled="busy" class="h-auto whitespace-normal" @click="run(start)">{{
          t('reauth')
        }}</UiButton>
        <p v-if="message" role="alert">{{ t(message) }}</p>
      </template>
    </CustomAccountPage>
    <p v-if="message && !route.query.panel" role="alert">{{ t(message) }}</p>
    <dialog ref="dialog" class="panel" aria-labelledby="delete-title" @cancel.prevent="cancel">
      <h2 id="delete-title">{{ t('deleteAccount') }}</h2>
      <p>{{ t('erase') }}</p>
      <div class="row">
        <UiButton variant="outline" :disabled="busy" @click="cancel">{{ t('cancel') }}</UiButton>
        <UiButton :disabled="busy" @click="run(erase)">{{ t('apply') }}</UiButton>
      </div>
    </dialog>
  </div>
</template>
