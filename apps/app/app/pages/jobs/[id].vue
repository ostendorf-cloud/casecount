<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
const { t } = useI18n()
const { data, error, refetch } = usePlanning()
const path = useLocalePath()
</script>
<template>
  <section>
    <NuxtLink class="no-print" :to="path('/jobs')">← {{ t('jobs') }}</NuxtLink>
    <div v-if="error" role="alert">
      {{ t('jobError') }} <UiButton @click="refetch()">{{ t('retry') }}</UiButton>
    </div>
    <p v-else-if="!data?.job" role="status">{{ t('loading') }}</p>
    <JobEditor v-else :initial="data.job.review" :business="data.path.business_id" :job="data.job.id" />
  </section>
</template>
