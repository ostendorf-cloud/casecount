<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
usePageHeading()
const { t } = useI18n()
const { $api, $hasInvitation, $takeInvitation } = useNuxtApp()
const route = useRoute()
const path = useLocalePath()
const confirm = route.query.confirm === '1'
const pending = $hasInvitation()
onBeforeRouteLeave((to) => {
  if (!to.path.endsWith('/join')) $takeInvitation()
})
if (pending) {
  history.replaceState({ ...history.state, current: location.pathname }, '', location.pathname)
  void useRouter().replace({ path: route.path, hash: '' })
}
const failed = ref(!pending && !confirm)
const busy = ref(false)
async function accept() {
  busy.value = true
  try {
    if (confirm) {
      unwrap(await $api.POST('/v1/invitation/accept', { body: { confirm: true } }))
      location.replace(path('/equipment'))
    } else {
      const result = await $api.POST('/v1/invitation/start', { body: { proof: $takeInvitation() } })
      location.assign(unwrap(result).url)
    }
  } catch {
    failed.value = true
  } finally {
    busy.value = false
  }
}
</script>
<template>
  <section class="panel">
    <h1 ref="heading" tabindex="-1">{{ t('accept') }}</h1>
    <p v-if="failed" role="alert">{{ t('expired') }}</p>
    <template v-else>
      <p v-if="!confirm">{{ t('joinHelp') }}</p>
      <UiButton :disabled="busy" @click="accept">{{ t('accept') }}</UiButton>
    </template>
  </section>
</template>
