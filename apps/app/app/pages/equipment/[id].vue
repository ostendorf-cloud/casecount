<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import type { Models } from '@casecount/api-client'
const { t, locale } = useI18n()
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
  impacts,
  data,
  error,
  refetch,
  product,
  archive,
  add,
  change,
  edit,
  busy,
  message,
} = useWarehouse()
const item = computed(() => data.value?.product)
const editing = ref(false)
const quantity = ref(1)
const selected = ref<Models['Unit']>()
const entry = reactive<Models['NewChange']>({ delta: 1, reason: 'purchase', note: '' })
watchEffect(() => {
  const draft = selected.value
  if (!draft || !item.value?.archived_at) return
  const unit = data.value?.units.find((unit) => unit.id === draft.id)
  if (unit?.state === 'retired') draft.state = 'retired'
})
async function update(body: Models['NewProduct']) {
  await product(body)
  if (message.value === 'saved') editing.value = false
}
async function updateUnit() {
  if (selected.value) {
    await edit(selected.value)
    if (message.value === 'saved') selected.value = undefined
  }
}
async function record() {
  await change(entry)
  if (message.value === 'saved') {
    entry.note = ''
    entry.delta = 1
  }
}
</script>
<template>
  <section>
    <NuxtLink :to="path('/equipment')">← {{ t('back') }}</NuxtLink>
    <div v-if="error" role="alert">
      {{ t('error') }} <UiButton @click="refetch()">{{ t('retry') }}</UiButton>
    </div>
    <p v-else-if="!item || !data" role="status">{{ t('loading') }}</p>
    <template v-else>
      <header>
        <h1 ref="heading" tabindex="-1">{{ item.name }}</h1>
        <div v-if="data.canEdit" class="row">
          <UiButton variant="outline" @click="editing = true">{{ t('edit') }}</UiButton><UiButton
            variant="outline"
            :disabled="busy"
            @click="archive(!!item.archived_at)"
            >{{ t(item.archived_at ? 'restore' : 'archive') }}</UiButton
          >
        </div>
      </header>
      <p>{{ [item.manufacturer, item.category, t(item.tracking)].filter(Boolean).join(' · ') }}</p>
      <p v-if="item.description">{{ item.description }}</p>
      <ProductForm
        v-if="editing && data.canEdit"
        :busy="busy"
        :item="item"
        @save="update"
        @cancel="editing = false"
      />
      <JobDays v-model:first="firstDay" v-model:last="lastDay" />
      <p v-if="unavailable" role="alert">{{ t('error') }}</p>
      <section v-if="impacts.length">
        <h2>{{ t('impact') }}</h2>
        <JobIssues v-for="a in impacts" :key="a.product_id" :item="a" :load="moreIssues" />
      </section>
      <div class="row">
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
      <p v-if="message" role="status">{{ t(message) }}</p>
      <strong v-if="item.archived_at">{{ t('archived') }}</strong>
      <section v-if="item.tracking === 'unit'">
        <h2>{{ t('unit') }}</h2>
        <form v-if="data.canEdit && !item.archived_at" class="filters" @submit.prevent="add(quantity)">
          <label
            >{{ t('quantity')
            }}<input v-model.number="quantity" type="number" min="1" max="100" required /></label
          ><UiButton :disabled="busy" type="submit">{{ t('units') }}</UiButton>
        </form>
        <p v-if="!data.units.length">{{ t('none') }}</p>
        <article v-for="unit in data.units" :key="unit.id" data-layout-card>
          <header>
            <strong>{{ t('number') }} {{ unit.number }}</strong
            ><span>{{ unit.serial_number }}</span
            ><span>{{ t(unit.state) }}</span
            ><UiButton v-if="data.canEdit" variant="outline" @click="selected = { ...unit }">{{
              t('edit')
            }}</UiButton>
          </header>
          <p>{{ unit.note }}</p>
          <UnitMoves
            v-if="businessId"
            :key="businessId"
            :business="businessId"
            data-layout-column
            :unit="unit.id"
            :can-edit="data.canEdit"
            @changed="refetch()"
          />
          <form v-if="data.canEdit && selected && selected.id === unit.id" @submit.prevent="updateUnit">
            <label>{{ t('serial') }}<input v-model="selected.serial_number" maxlength="120" /></label>
            <label
              >{{ t('state')
              }}<select v-model="selected.state" :disabled="!!item.archived_at && unit.state === 'retired'">
                <option v-for="state in ['ready', 'defective', 'retired']" :key="state" :value="state">
                  {{ t(state) }}
                </option>
              </select></label
            >
            <label>{{ t('note') }}<input v-model="selected.note" maxlength="1000" /></label>
            <UiButton type="submit" :disabled="busy">{{ t('save') }}</UiButton><UiButton
              type="button"
              variant="outline"
              @click="selected = undefined"
              >{{ t('cancel') }}</UiButton
            >
          </form>
        </article>
      </section>
      <section v-else>
        <form v-if="data.canEdit && !item.archived_at" @submit.prevent="record">
          <label
            >{{ t('delta')
            }}<input v-model.number="entry.delta" type="number" min="-1000000" max="1000000" required
          /></label>
          <label
            >{{ t('reason')
            }}<select v-model="entry.reason">
              <option v-for="reason in ['purchase', 'loss', 'correction']" :key="reason" :value="reason">
                {{ t(reason) }}
              </option>
            </select></label
          >
          <label>{{ t('note') }}<input v-model="entry.note" maxlength="1000" /></label>
          <UiButton type="submit" :disabled="busy">{{ t('change') }}</UiButton>
        </form>
        <h2>{{ t('changes') }}</h2>
        <p v-if="!data.changes.length">{{ t('none') }}</p>
        <article v-for="line in data.changes" :key="line.id">
          <header>
            <strong>{{ line.delta > 0 ? '+' : '' }}{{ line.delta }} · {{ t(line.reason) }}</strong
            ><time :datetime="line.created_at">{{ new Date(line.created_at).toLocaleString(locale) }}</time>
          </header>
          <span v-if="line.created_by === null">{{ t('anonymous') }} · </span>{{ line.note }}
        </article>
      </section>
      <NuxtLink v-if="route.query.cursor" :to="{ query: {} }">{{ t('first') }}</NuxtLink>
      <NuxtLink v-if="data.next" :to="{ query: { cursor: data.next } }">{{ t('next') }}</NuxtLink>
    </template>
  </section>
</template>
