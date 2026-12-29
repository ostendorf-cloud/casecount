<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import type { Models } from '@casecount/api-client'
defineProps<{ item: Models['Product'] }>()
const { t } = useI18n()
</script>
<template>
  <div class="total">
    <small>{{ t('owned') }}</small><span>{{ item.owned }}</span>
  </div>
  <div class="total">
    <small>{{ t('usable') }}</small><span>{{ item.usable }}</span>
  </div>
</template>
