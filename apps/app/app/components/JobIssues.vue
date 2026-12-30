<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import type { Models } from '@casecount/api-client'
const props = defineProps<{
  item: Models['Availability']
  load: (item: Models['Availability'], cursor: string) => Promise<void>
}>()
const busy = ref(false)
const failed = ref(false)
async function more() {
  if (!props.item.next_cursor || busy.value) return
  busy.value = true
  failed.value = false
  try {
    await props.load(props.item, props.item.next_cursor)
  } catch {
    failed.value = true
  } finally {
    busy.value = false
  }
}
watch(
  () => props.item,
  () => (failed.value = false),
)
const { t } = useI18n()
const path = useLocalePath()
</script>
<template>
  <ul v-if="item.issues.length">
    <li v-for="(issue, i) in item.issues" :key="i">
      <strong>{{
        issue.kind === 'shortage'
          ? t('shortage', { n: issue.missing })
          : t('number') + ' ' + issue.number + ' · ' + t(issue.kind === 'out' ? 'checkedOut' : issue.kind)
      }}</strong>
      {{ issue.first_day }} – {{ issue.last_day }}
      <NuxtLink v-for="job in issue.jobs" :key="job.id" :to="path('/jobs/' + job.id)">
        · {{ job.name }} ({{ job.first_day }} – {{ job.last_day }})</NuxtLink
      >
    </li>
    <li v-if="item.next_cursor" class="no-print">
      <span v-if="failed" role="alert">{{ t('error') }}</span>
      <UiButton :disabled="busy" @click="more">{{ t(failed ? 'retry' : 'next') }}</UiButton>
    </li>
  </ul>
</template>
