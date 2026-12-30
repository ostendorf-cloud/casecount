<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import type { Models } from '@casecount/api-client'
const discount = defineModel<Models['Discount']>()
const { t } = useI18n()
const kind = computed({
  get: () => (!discount.value ? '' : discount.value.amount_cents !== undefined ? 'amount' : 'percent'),
  set: (v: string) => {
    const reason = discount.value?.reason ?? ''
    discount.value = !v
      ? undefined
      : v === 'amount'
        ? { amount_cents: 1, reason }
        : { percent_permyriad: 1000, reason }
  },
})
const percent = computed({
  get: () => (discount.value?.percent_permyriad ?? 0) / 100,
  set: (value: number) => {
    if (discount.value) discount.value.percent_permyriad = Math.round(value * 100)
  },
})
</script>
<template>
  <label
    >{{ t('discount')
    }}<select v-model="kind">
      <option value="">{{ t('noDiscount') }}</option>
      <option value="percent">{{ t('percentage') }}</option>
      <option value="amount">{{ t('amountCents') }}</option>
    </select></label
  >
  <template v-if="discount">
    <label v-if="kind === 'percent'"
      >{{ t('percentage')
      }}<input v-model.number="percent" type="number" required min="0.01" step="0.01" max="100"
    /></label>
    <label v-else
      >{{ t('amountCents')
      }}<input v-model.number="discount.amount_cents" type="number" required min="1" max="10000000000"
    /></label>
    <label>{{ t('discountReason') }}<input v-model="discount.reason" required maxlength="1000" /></label>
  </template>
</template>
