<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import type { Models } from '@casecount/api-client'
const props = defineProps<{ item?: Models['Product']; busy: boolean }>()
const emit = defineEmits<{ save: [Models['NewProduct']]; cancel: [] }>()
const { t } = useI18n()
const form = reactive<Models['NewProduct']>({
  name: props.item?.name ?? '',
  tracking: props.item?.tracking ?? 'unit',
  category: props.item?.category ?? '',
  manufacturer: props.item?.manufacturer ?? '',
  description: props.item?.description ?? '',
})
</script>
<template>
  <form @submit.prevent="emit('save', form)">
    <label>{{ t('name') }}<input v-model="form.name" required maxlength="120" /></label>
    <label
      >{{ t('tracking')
      }}<select v-model="form.tracking">
        <option value="unit">{{ t('unit') }}</option>
        <option value="count">{{ t('count') }}</option>
      </select></label
    >
    <label>{{ t('manufacturer') }}<input v-model="form.manufacturer" maxlength="120" /></label>
    <label>{{ t('category') }}<input v-model="form.category" maxlength="120" /></label>
    <label>{{ t('description') }}<textarea v-model="form.description" maxlength="2000" /></label>
    <div class="row">
      <UiButton type="submit" :disabled="busy">{{ t('save') }}</UiButton><UiButton
        type="button"
        variant="outline"
        @click="emit('cancel')"
        >{{ t('cancel') }}</UiButton
      >
    </div>
  </form>
</template>
