<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import type { Models } from '@casecount/api-client'
defineProps<{ item: Models['Availability'] }>()
const { t } = useI18n()
const path = useLocalePath()
</script>
<template>
  <ul v-if="item.issues.length">
    <li v-for="(issue, i) in item.issues" :key="i">
      <strong>{{
        issue.kind === 'shortage'
          ? t('shortage', { n: issue.missing })
          : t('number') + ' ' + issue.number + ' · ' + t(issue.kind)
      }}</strong>
      {{ issue.first_day }} – {{ issue.last_day }}
      <NuxtLink v-for="job in issue.jobs" :key="job.id" :to="path('/jobs/' + job.id)">
        · {{ job.name }}</NuxtLink
      >
    </li>
  </ul>
</template>
