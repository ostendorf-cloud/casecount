<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import type { Models } from '@casecount/api-client'
const props = defineProps<{ business: string; job: string; confirmed: boolean; version?: string }>()
const emit = defineEmits<{ saved: [string] }>()
const api = useQuotes(props.business, props.job)
const { t, locale } = useI18n()
const review = ref<Models['Quote']>()
const settings = ref<Models['QuoteSettings']>()
const discounts = ref<Record<string, Models['Discount'] | undefined>>({})
const page = ref<Models['CustomerPage']>()
const selected = ref<Models['Customer']>()
const detail = ref('')
const search = ref('')
const form = ref<Models['CustomerInput']>({ name: '' })
const editing = ref<string>()
const tax = ref('domestic')
const exemption = ref('')
watch(tax, () => {
  vat.value = tax.value === 'domestic' ? undefined : 0
  rates.value = {}
})
const vat = ref<0 | 700 | 1900>()
const rates = ref<Record<string, 0 | 700 | 1900 | undefined>>({})
const busy = ref(false)
const error = ref('')
const open = ref(false)
const money = (value: string) => moneyText(value, locale.value)
async function run(action: () => Promise<void>) {
  if (busy.value) return
  busy.value = true
  error.value = ''
  detail.value = ''
  try {
    await action()
  } catch (e) {
    error.value = quoteError(e instanceof Error ? e.message : '')
    if (
      e instanceof Error &&
      e.cause &&
      typeof e.cause === 'object' &&
      'detail' in e.cause &&
      typeof e.cause.detail === 'string'
    )
      detail.value = e.cause.detail
  } finally {
    busy.value = false
  }
}
function display(v: Models['Quote']) {
  review.value = v
  resetEditor()
  selected.value = v.customer
  settings.value = JSON.parse(JSON.stringify(v.settings))
  discounts.value = Object.fromEntries(settings.value!.discounts.map((l) => [l.product_id, l.discount]))
}
async function list(cursor?: string) {
  const previous = page.value
  const next = await api.customers(search.value || undefined, cursor)
  if (previous && (previous.server !== next.server || previous.business_id !== next.business_id))
    resetEditor()
  page.value = next
  if (
    settings.value?.customer_id &&
    (settings.value.server !== page.value.server || settings.value.business_id !== page.value.business_id)
  ) {
    choose()
    error.value = 'reselect'
  } else if (settings.value?.customer_id) {
    if (!selected.value) {
      choose()
      error.value = 'quoteSource'
    } else {
      selected.value = next.items.find((c) => c.id === selected.value?.id) ?? selected.value
    }
  }
}
function load() {
  return run(async () => {
    display(await api.get())
    page.value = undefined
    search.value = ''
    await list()
  })
}
watch(
  () => props.version,
  (version) => {
    if (open.value && version !== review.value?.settings.version) void load()
  },
)
function resetEditor() {
  editing.value = undefined
  form.value = { name: '' }
}
function choose(id?: string, contact?: Models['Customer']) {
  resetEditor()
  selected.value = contact ?? page.value?.items.find((c) => c.id === id)
  if (!settings.value) return
  Object.assign(settings.value, {
    customer_id: id,
    server: id ? page.value?.server : undefined,
    business_id: id ? page.value?.business_id : undefined,
  })
}
async function contact() {
  const result = await api.contact(form.value, editing.value)
  resetEditor()
  search.value = ''
  await list()
  if (!page.value?.server) choose(result.id, result)
  else error.value = 'reselect'
}
function input() {
  const body = { ...settings.value! }
  if (!body.chargeable_days) delete body.chargeable_days
  body.discounts = Object.entries(discounts.value).flatMap(([product_id, discount]) =>
    discount ? [{ product_id, discount }] : [],
  )
  return body
}
const dirty = computed(() => settings.value && !samePlan(input(), review.value?.settings))
async function save() {
  const value = await api.save(input())
  display(value)
  emit('saved', value.settings.version)
}
async function send(retry = false) {
  if (!review.value) return
  if (retry) await api.retry()
  else if (vat.value !== undefined)
    await api.send({
      review: review.value,
      vat_rate_permyriad: vat.value,
      tax_case: tax.value,
      tax_exemption_reason: tax.value === 'exempt' ? exemption.value : undefined,
      overrides: (vat.value ? review.value.lines : []).flatMap(({ product_id }) => {
        const rate = rates.value[product_id]
        return rate === undefined ? [] : [{ product_id, vat_rate_permyriad: rate }]
      }),
    })
  display(await api.get())
}
const status = computed(() => review.value?.handover)
function togglePanel(event: Event) {
  open.value = (event.target as HTMLDetailsElement).open
  if (open.value && !review.value) load()
}
function editContact() {
  editing.value = settings.value?.customer_id
  const c = page.value!.items.find((c) => c.id === editing.value)!
  form.value = { name: c.name, address: c.address, email: c.email }
}
</script>
<template>
  <details class="no-print" @toggle="togglePanel">
    <summary>{{ t('quote') }}</summary>
    <p v-if="error" role="alert">
      {{ t(error) }} <span v-if="detail" lang="en">{{ detail }}</span>
    </p>
    <UiButton :disabled="busy" @click="load">{{ t('refreshQuote') }}</UiButton>
    <fieldset v-if="review && settings" :disabled="busy">
      <legend>{{ review.subject }}</legend>
      <p v-if="review.settings.version !== version" role="alert">{{ t('quoteStale') }}</p>
      <div v-if="status" class="receipt">
        <strong
          >{{ t('savedQuote') }} · {{ money(status.saved_net_cents) }} ·
          {{ t('handover_' + status.state) }}</strong
        >
        <p v-if="status.changed">{{ t('quoteChanged') }}</p>
        <p v-if="status.detail === 'quote_gone'">{{ t('quoteGone') }}</p>
        <p v-else-if="!status.retry && ['pending', 'uncertain'].includes(status.state)">
          {{ t('restoreSource') }}
        </p>
        <UiButton v-if="status.retry" @click="run(() => send(true))">{{ t('retryQuote') }}</UiButton>
        <a v-if="status.review_url" :href="status.review_url" target="_blank" rel="noopener noreferrer">{{
          t('reviewQuote')
        }}</a>
      </div>
      <div class="quote-columns">
        <section v-if="page">
          <h3>{{ t('customer') }}</h3>
          <form v-if="!page.server" @submit.prevent="run(() => list())">
            <label>{{ t('customerSearch') }}<input v-model="search" /></label
            ><UiButton type="submit">{{ t('searchCustomers') }}</UiButton>
          </form>
          <label
            >{{ t('customer')
            }}<select
              :value="settings.customer_id || ''"
              @change="choose(($event.target as HTMLSelectElement).value || undefined)"
            >
              <option value="">{{ t('unassigned') }}</option>
              <option
                v-if="settings.customer_id && !page.items.some((c) => c.id === settings?.customer_id)"
                :value="settings.customer_id"
              >
                {{ selected?.name || t('reselect') }}
              </option>
              <option v-for="c in page.items" :key="c.id" :value="c.id">{{ c.name }}</option>
            </select></label
          >
          <UiButton v-if="page.next_cursor" @click="run(() => list(page?.next_cursor))">{{
            t('next')
          }}</UiButton>
          <UiButton @click="run(() => list())">{{ t('first') }}</UiButton>
          <details v-if="!page.server">
            <summary>{{ t('localContact') }}</summary>
            <UiButton v-if="page.items.some((c) => c.id === settings?.customer_id)" @click="editContact">{{
              t('edit')
            }}</UiButton>
            <form @submit.prevent="run(contact)">
              <label>{{ t('customerName') }}<input v-model="form.name" required maxlength="200" /></label>
              <label>{{ t('customerAddress') }}<textarea v-model="form.address" maxlength="1000" /></label>
              <label
                >{{ t('customerEmail') }}<input v-model="form.email" type="email" maxlength="254"
              /></label>
              <UiButton type="submit">{{ t('saveCustomer') }}</UiButton>
            </form>
          </details>
        </section>
        <form @submit.prevent="run(save)">
          <label
            >{{ t('chargeDays')
            }}<input
              v-model.number="settings.chargeable_days"
              type="number"
              min="1"
              max="2147483647"
              :placeholder="String(review.days)"
          /></label>
          <UiButton type="button" @click="delete settings.chargeable_days">{{ t('resetDays') }}</UiButton>
          <h3>{{ t('jobDiscount') }}</h3>
          <QuoteDiscount v-model="settings.discount" />
          <fieldset v-for="line in review.lines" :key="line.product_id">
            <legend>{{ line.name }}</legend>
            <p>
              {{ line.quantity }} × {{ review.days }} × {{ money(String(line.day_rate_cents)) }} →
              {{ line.net_cents ? money(line.net_cents) : '—' }}
            </p>
            <QuoteDiscount v-model="discounts[line.product_id]" />
          </fieldset>
          <UiButton type="submit" :disabled="review.settings.version !== version">{{
            t('prepare')
          }}</UiButton>
        </form>
      </div>
      <p v-if="dirty">{{ t('quoteDirty') }}</p>
      <p v-else-if="!review.net_cents">{{ t('emptyQuote') }}</p>
      <strong v-else
        >{{ t('netTotal') }} · {{ review.customer?.name || t('unassigned') }} ·
        {{ money(review.net_cents) }}</strong
      >
      <form
        v-if="
          confirmed &&
          review.customer &&
          review.settings.server &&
          review.net_cents &&
          (!status || status.state === 'rejected')
        "
        @submit.prevent="run(() => send())"
      >
        <label
          >{{ t('taxCase')
          }}<select v-model="tax">
            <option
              v-for="k in ['domestic', 'reverse_charge', 'eu_service', 'third_country_service', 'exempt']"
              :key="k"
              :value="k"
            >
              {{ t('tax_' + k) }}
            </option>
          </select></label
        >
        <label v-if="tax === 'exempt'"
          >{{ t('exemption') }}<input v-model="exemption" required maxlength="1000"
        /></label>
        <label
          >{{ t('vatRate')
          }}<select v-model="vat" required :disabled="tax !== 'domestic'">
            <option :value="undefined">—</option>
            <option v-for="r in [0, 700, 1900]" :key="r" :value="r">{{ r / 100 }} %</option>
          </select></label
        >
        <label v-for="l in vat ? review.lines : []" :key="l.product_id"
          >{{ l.name }} · {{ t('vatRate')
          }}<select v-model="rates[l.product_id]">
            <option :value="undefined">{{ t('sharedVat') }}</option>
            <option v-for="r in [700, 1900]" :key="r" :value="r">{{ r / 100 }} %</option>
          </select></label
        >
        <UiButton
          type="submit"
          :disabled="dirty || vat === undefined || review.settings.version !== version"
          >{{ t('sendQuote') }}</UiButton
        >
      </form>
    </fieldset>
  </details>
</template>
<style scoped>
.receipt {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 1rem;
  padding-block: 1rem;
}
.quote-columns form,
.quote-columns fieldset {
  display: flex;
  flex-direction: column;
  align-items: stretch;
  gap: 0.75rem;
}
fieldset,
section,
form {
  min-width: 0;
  overflow-wrap: anywhere;
}
.quote-columns {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(min(100%, 21rem), 1fr));
  gap: 1.5rem;
}
</style>
