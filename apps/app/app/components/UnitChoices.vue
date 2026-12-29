<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import { useQuery } from '@pinia/colada'
import type { Models } from '@casecount/api-client'
const props = defineProps<{ business: string; line: Models['PackingLine']; busy: boolean }>()
defineEmits<{ toggle: [id: string] }>()
const { t } = useI18n()
const { $api } = useNuxtApp()
const cursor = ref<string>()
const { data, error, refetch } = useQuery({
  key: () => ['choices', props.business, props.line.product_id, cursor.value || '', 'units'],
  staleTime: 0,
  query: async () =>
    unwrap(
      await $api.GET('/v1/businesses/{business_id}/products/{product_id}/units', {
        params: {
          path: { business_id: props.business, product_id: props.line.product_id },
          query: { cursor: cursor.value },
        },
      }),
    ),
})
</script>
<template>
  <details>
    <summary>{{ t('choose') }}</summary>
    <div v-if="error" role="alert">
      {{ t('error') }} <UiButton @click="refetch()">{{ t('retry') }}</UiButton>
    </div>
    <p v-else-if="!data">{{ t('loading') }}</p>
    <template v-else>
      <p v-if="!data.items.length">{{ t('none') }}</p>
      <div class="row">
        <label v-for="u in data.items" :key="u.id" class="row">
          <UiCheckbox
            :model-value="line.picks.includes(u.id)"
            :disabled="
              busy ||
              (!line.picks.includes(u.id) &&
                (u.state !== 'ready' || line.picks.length >= Math.min(100, line.quantity)))
            "
            @update:model-value="$emit('toggle', u.id)"
          />
          {{ t('number') }} {{ u.number }} · {{ t(u.state) }} {{ u.serial_number }}
        </label>
      </div>
      <UiButton v-if="cursor" @click="cursor = undefined">{{ t('first') }}</UiButton>
      <UiButton v-if="data.next_cursor" @click="cursor = data.next_cursor">{{ t('next') }}</UiButton>
    </template>
  </details>
</template>
