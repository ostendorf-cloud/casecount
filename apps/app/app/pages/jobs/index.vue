<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import type { Models } from '@casecount/api-client'
const { t } = useI18n()
const path = useLocalePath()
const route = useRoute()
usePageHeading()
const { data, error, refetch } = usePlanning()
const { $api } = useNuxtApp()
const plan = reactive<Models['Plan']>({
  name: '',
  first_day: today(),
  last_day: today(),
  state: 'draft',
  lines: [],
})
const failed = ref(false),
  busy = ref(false)
async function create() {
  if (!data.value || busy.value) return
  busy.value = true
  try {
    const job = unwrap(
      await $api.POST('/v1/businesses/{business_id}/jobs', { params: { path: data.value.path }, body: plan }),
    )
    await navigateTo(path('/jobs/' + job.id))
  } catch {
    failed.value = true
  } finally {
    busy.value = false
  }
}
</script>
<template>
  <section>
    <h1 ref="heading" tabindex="-1">{{ t('jobs') }}</h1>
    <div v-if="error" role="alert">
      {{ t('jobError') }} <UiButton @click="refetch()">{{ t('retry') }}</UiButton>
    </div>
    <p v-else-if="!data?.page" role="status">{{ t('loading') }}</p>
    <template v-else>
      <form v-if="canPlan(data.role)" @submit.prevent="create">
        <label>{{ t('name') }}<input v-model="plan.name" required maxlength="120" /></label>
        <JobDays v-model:first="plan.first_day" v-model:last="plan.last_day" />
        <UiButton :disabled="busy || !validDays(plan.first_day, plan.last_day)" type="submit">{{
          t('newJob')
        }}</UiButton>
        <p v-if="failed" role="alert">{{ t('failed') }}</p>
      </form>
      <p v-if="!data.page.items.length">{{ t('noJobs') }}</p>
      <UiTable v-else>
        <UiTableHeader
          ><UiTableRow
            ><UiTableHead>{{ t('name') }}</UiTableHead
            ><UiTableHead>{{ t('dates') }}</UiTableHead
            ><UiTableHead>{{ t('status') }}</UiTableHead></UiTableRow
          ></UiTableHeader
        >
        <UiTableBody
          ><UiTableRow v-for="job in data.page.items" :key="job.id">
            <UiTableCell
              ><NuxtLink :to="path('/jobs/' + job.id)">{{ job.name }}</NuxtLink></UiTableCell
            >
            <UiTableCell>{{ job.first_day }} – {{ job.last_day }}</UiTableCell>
            <UiTableCell>{{ t(job.state) }}</UiTableCell>
          </UiTableRow></UiTableBody
        >
      </UiTable>
      <NuxtLink v-if="route.query.cursor" :to="{ query: {} }">{{ t('first') }}</NuxtLink>
      <NuxtLink v-if="data.page.next_cursor" :to="{ query: { cursor: data.page.next_cursor } }">{{
        t('next')
      }}</NuxtLink>
    </template>
  </section>
</template>
