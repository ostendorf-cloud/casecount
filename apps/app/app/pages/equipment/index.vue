<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
const { t } = useI18n()
usePageHeading()
const path = useLocalePath()
const route = useRoute()
const {
  businessId,
  firstDay,
  lastDay,
  figure,
  moreIssues,
  calculating,
  unavailable,
  data,
  error,
  refetch,
  product,
  busy,
  message,
} = useWarehouse()
const adding = ref(false)
const q = ref('')
const tracking = ref('')
const archived = ref(false)
watchEffect(() => {
  q.value = String(route.query.q || '')
  tracking.value = String(route.query.tracking || '')
  archived.value = route.query.archived === 'true'
})
function search() {
  return navigateTo({
    path: route.path,
    query: {
      q: q.value || undefined,
      tracking: tracking.value || undefined,
      archived: archived.value ? 'true' : undefined,
    },
  })
}
</script>
<template>
  <section>
    <header>
      <div>
        <small>{{ data?.business }}</small>
        <h1 ref="heading" tabindex="-1">{{ t('equipment') }}</h1>
      </div>
      <div v-if="data?.canEdit && !error" class="row">
        <UiButton @click="adding = true">{{ t('add') }}</UiButton>
      </div>
    </header>
    <UnitMoves
      v-if="businessId"
      :key="businessId"
      :business="businessId"
      :can-edit="Boolean(data?.canEdit && !error)"
      @changed="refetch()"
    />
    <ProductForm
      v-if="adding && data?.canEdit && !error"
      :busy="busy"
      @save="product"
      @cancel="adding = false"
    />
    <p v-if="message" role="status">{{ t(message) }}</p>
    <form class="filters" @submit.prevent="search">
      <label>{{ t('search') }}<input v-model="q" type="search" maxlength="120" /></label>
      <label
        >{{ t('tracking')
        }}<select v-model="tracking" @change="search">
          <option value="">{{ t('all') }}</option>
          <option value="unit">{{ t('unit') }}</option>
          <option value="count">{{ t('count') }}</option>
        </select></label
      >
      <label class="row"
        ><input v-model="archived" type="checkbox" @change="search" />{{ t('archived') }}</label
      >
      <UiButton type="submit" variant="outline">{{ t('search') }}</UiButton>
    </form>
    <div v-if="error" role="alert">
      {{ t('error') }} <UiButton @click="refetch()">{{ t('retry') }}</UiButton>
    </div>
    <p v-else-if="!data" role="status">{{ t('loading') }}</p>
    <template v-else>
      <JobDays v-model:first="firstDay" v-model:last="lastDay" />
      <p v-if="unavailable" role="alert">{{ t('error') }}</p>
      <p v-if="!data.products.length">{{ t('empty') }}</p>
      <div v-for="item in data.products" :key="item.id" class="item">
        <div>
          <NuxtLink :to="path('/equipment/' + item.id)"
            ><strong>{{ item.name }}</strong></NuxtLink
          ><small>{{
            [item.manufacturer, item.category, t(item.tracking)].filter(Boolean).join(' · ')
          }}</small>
        </div>
        <StockTotals :item="item" />
        <div class="total">
          <small>{{ t('free') }}</small>{{ calculating ? '…' : (figure(item.id)?.free ?? '–') }}
        </div>
        <JobIssues
          v-if="figure(item.id)"
          style="grid-column: 1/-1"
          :item="figure(item.id)!"
          :load="moreIssues"
        />
      </div>
      <NuxtLink v-if="route.query.cursor" :to="{ query: { ...route.query, cursor: undefined } }">{{
        t('first')
      }}</NuxtLink>
      <NuxtLink v-if="data.next" :to="{ query: { ...route.query, cursor: data.next } }">{{
        t('next')
      }}</NuxtLink>
    </template>
  </section>
</template>
