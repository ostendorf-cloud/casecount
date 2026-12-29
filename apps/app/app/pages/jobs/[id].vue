<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
const { t } = useI18n()
const { data, error, refetch } = usePlanning()
const path = useLocalePath()
</script>
<template>
  <section>
    <NuxtLink class="no-print" :to="path('/jobs')">← {{ t('jobs') }}</NuxtLink>
    <div v-if="error" class="no-print" role="alert">
      {{ t('jobError') }} <UiButton @click="refetch()">{{ t('retry') }}</UiButton>
    </div>
    <p v-if="!error && !data?.job" role="status">{{ t('loading') }}</p>
    <JobEditor
      v-if="data?.job"
      :key="data.job.id"
      :initial="data.job.review"
      :business="data.path.business_id"
      :job="data.job.id"
    />
  </section>
</template>
