<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
const { t } = useI18n()
usePageHeading()
</script>
<template>
  <section class="panel">
    <h1 ref="heading" tabindex="-1">{{ t('signIn') }}</h1>
    <p>{{ t('intro') }}</p>
    <UiButton as-child
      ><a href="/v1/auth/sign-in">{{ t('signIn') }}</a></UiButton
    >
  </section>
</template>
