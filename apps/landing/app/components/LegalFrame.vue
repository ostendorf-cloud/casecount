<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import { operatorPlaceholders } from '#ui/operator'
defineProps<{ page: 'privacy' | 'imprint' }>()
const { locale, t } = useI18n()
const translate = useSwitchLocalePath()
const operator = import.meta.dev
  ? { name: '', street: '', postalCode: '', city: '', email: '' }
  : operatorPlaceholders
</script>
<template>
  <CustomLegalPage
    :operator="operator"
    :title="t(page)"
    :missing-label="t('missing')"
    :german-to="translate('de-DE')"
    :locale="locale"
  >
    <slot :operator="operator" :locale="locale" />
  </CustomLegalPage>
</template>
