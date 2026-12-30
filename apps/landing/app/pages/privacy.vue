<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import {
  cloudflarePlaceholder as proxy,
  hetznerHostingPlaceholder,
  hetznerMailPlaceholder,
  selfHostingPlaceholder,
} from '#ui/operator'
const { t } = useI18n()
const hosting = { selfHosting: selfHostingPlaceholder, hetznerHosting: hetznerHostingPlaceholder }
</script>
<template>
  <LegalFrame v-slot="{ operator, locale }" page="privacy">
    <LegalController :operator="operator" :locale="locale" />
    <LegalRights :locale="locale" />
    <LegalHosting v-bind="hosting" :locale="locale" />
    <LegalCloudflare :cloudflare="proxy" :locale="locale" />
    <LegalEncryption :cloudflare="proxy" :locale="locale" />
    <LegalServerLogs v-bind="hosting" :locale="locale" />
    <section id="local-storage" class="flex flex-col gap-3">
      <h2 class="text-xl font-semibold">{{ t('storageTitle') }}</h2>
      <p>{{ t('storageTheme') }}</p>
      <p>{{ t('storageLanguage') }}</p>
      <p>{{ t('storageSession') }}</p>
      <p>{{ t('storageLimits') }}</p>
    </section>
    <LegalContact :hetzner-mail="hetznerMailPlaceholder" :locale="locale" />
  </LegalFrame>
</template>
