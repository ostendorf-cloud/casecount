<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import {
  cloudflarePlaceholder as proxy,
  hetznerHostingPlaceholder,
  hetznerMailPlaceholder,
  selfHostingPlaceholder,
} from '#ui/operator'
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
    <LegalLocalStorage :locale="locale" />
    <LegalContact :hetzner-mail="hetznerMailPlaceholder" :locale="locale" />
  </LegalFrame>
</template>
