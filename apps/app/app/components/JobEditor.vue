<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import type { Models } from '@casecount/api-client'
import { useQuery } from '@pinia/colada'
const props = defineProps<{
  role: Models['Role']
  initial: Models['Review']
  business: string
  job: string
}>()
const planning = computed(() => canPlan(props.role))
const packing = computed(() => canPack(props.role))
const { t } = useI18n()
usePageHeading()
const { $api } = useNuxtApp()
const path = { business_id: props.business, job_id: props.job }
let savedPlan = JSON.stringify(props.initial.plan)
const plan = ref<Models['Plan']>(JSON.parse(savedPlan))
const figures = ref(props.initial.availability)
const currentFigures = ref(true)
const issue = ref<Models['Review']>()
const message = ref(''),
  busy = ref(false),
  pending = ref(false)
const search = ref(''),
  cursor = ref<string>()
watch(search, () => (cursor.value = undefined))
const {
  data: products,
  error,
  refetch,
} = useQuery({
  key: () => ['choices', props.business, search.value, cursor.value || ''],
  staleTime: 0,
  query: async () =>
    unwrap(
      await $api.GET('/v1/businesses/{business_id}/products', {
        params: { path, query: { q: search.value, cursor: cursor.value, limit: 10 } },
      }),
    ),
})
const valid = computed(
  () =>
    validDays(plan.value.first_day, plan.value.last_day) &&
    plan.value.name.trim() &&
    plan.value.lines.every((l) => l.quantity >= Math.max(1, l.picks.length) && Number.isInteger(l.quantity)),
)
function figure(id: string) {
  return figures.value.find((a) => a.product_id === id)
}
let applying = false
function applyReview(review: Models['Review']) {
  savedPlan = JSON.stringify(review.plan)
  applying = true
  plan.value = JSON.parse(savedPlan)
  applying = false
  figures.value = review.availability
  currentFigures.value = true
}
watch(
  () => props.initial,
  (review) => {
    if (busy.value || issue.value || JSON.stringify(plan.value) !== savedPlan) return
    if (Date.parse(review.plan.version ?? '') < Date.parse(plan.value.version ?? '')) return
    applyReview(review)
  },
)
let revision = 0
const previewRequest = ref(0)
watch(
  [plan, previewRequest],
  (_, __, cleanup) => {
    const current = ++revision
    currentFigures.value = false
    issue.value = undefined
    message.value = ''
    pending.value = false
    if (applying || busy.value || !valid.value) return
    pending.value = true
    const timer = setTimeout(async () => {
      try {
        const result = unwrap(
          await $api.POST('/v1/businesses/{business_id}/jobs/{job_id}/preview', {
            params: { path },
            body: plan.value,
          }),
        )
        if (current === revision) {
          figures.value = result.availability
          currentFigures.value = true
        }
      } catch (e) {
        if (current === revision) message.value = reason(e)
      } finally {
        if (current === revision) pending.value = false
      }
    }, 200)
    cleanup(() => clearTimeout(timer))
  },
  { deep: true, flush: 'sync' },
)
function reason(e: unknown) {
  return e instanceof Error && ['invalid_pick', 'stale_job', 'archived', 'outstanding'].includes(e.message)
    ? e.message
    : 'failed'
}
async function save(state: Models['Plan']['state'], ack?: Models['Review']) {
  if (busy.value || !valid.value) return
  busy.value = true
  revision++
  pending.value = false
  message.value = ''
  try {
    const result = await $api.PATCH('/v1/businesses/{business_id}/jobs/{job_id}', {
      params: { path },
      body: submission(plan.value, state, ack),
    })
    if (result.error?.review) {
      issue.value = result.error.review
      figures.value = result.error.review.availability
      currentFigures.value = true
      return
    }
    applyReview(unwrap(result).review)
    message.value = 'saved'
  } catch (e) {
    message.value = reason(e)
  } finally {
    busy.value = false
  }
}
async function moreIssues(item: Models['Availability'], cursor: string) {
  const review = issue.value
  const page = unwrap(
    await $api.POST('/v1/businesses/{business_id}/jobs/{job_id}/preview', {
      params: { path, query: { cursor } },
      body: review?.plan ?? plan.value,
    }),
  )
  if (!figures.value.includes(item) || !currentFigures.value) return
  if (review && review.digest !== page.digest) {
    issue.value = undefined
    currentFigures.value = false
    message.value = 'conflictsChanged'
    return
  }
  figures.value = extendIssues(figures.value, item, page.availability)
}
function print() {
  window.print()
}
function toggle(line: Models['PackingLine'], id: string) {
  line.picks = line.picks.includes(id) ? line.picks.filter((k) => k !== id) : [...line.picks, id]
}
function quoteSaved(version: string) {
  const saved = JSON.parse(savedPlan)
  saved.version = version
  savedPlan = JSON.stringify(saved)
  applying = true
  plan.value.version = version
  applying = false
  currentFigures.value = true
}
</script>
<template>
  <section :class="{ 'no-print': !currentFigures }">
    <header>
      <h1 ref="heading" tabindex="-1">{{ plan.name }}</h1>
      <strong>{{ t(plan.state) }}</strong>
      <UiButton class="no-print transition-none" :disabled="!currentFigures || !valid" @click="print">{{
        t('print')
      }}</UiButton>
    </header>
    <p class="paper">{{ plan.first_day }} – {{ plan.last_day }} · {{ plan.place }} {{ plan.note }}</p>
    <fieldset class="panel no-print booking" :disabled="busy || !planning">
      <label>{{ t('name') }}<input v-model="plan.name" maxlength="120" required /></label>
      <JobDays v-model:first="plan.first_day" v-model:last="plan.last_day" />
      <label>{{ t('place') }}<input v-model="plan.place" maxlength="120" /></label>
      <label>{{ t('note') }}<textarea v-model="plan.note" maxlength="2000" /></label>
    </fieldset>
    <h2>{{ t('packing') }}</h2>
    <UnitMoves
      v-if="plan.state === 'confirmed'"
      :key="plan.version"
      :business="business"
      :job="job"
      :can-edit="packing"
      @changed="previewRequest++"
    />
    <p v-if="!plan.lines.length">{{ t('noLines') }}</p>
    <article v-for="(line, index) in plan.lines" :key="line.product_id">
      <header>
        <strong>{{
          figure(line.product_id)?.name || products?.items.find((p) => p.id === line.product_id)?.name
        }}</strong>
        <span class="paper">{{ line.packed ? '☑' : '☐' }} × {{ line.quantity }}</span>
        <label class="row no-print"
          ><UiCheckbox v-model="line.packed" :disabled="busy || !packing" />{{ t('packed') }}</label
        >
        <UiButton
          v-if="planning"
          class="no-print"
          variant="outline"
          :disabled="busy || (!packing && (line.packed || line.picks.length > 0))"
          @click="plan.lines.splice(index, 1)"
          >{{ t('remove') }}</UiButton
        >
      </header>
      <div class="row no-print">
        <label
          >{{ t('quantity')
          }}<input
            v-model.number="line.quantity"
            type="number"
            :min="Math.max(1, line.picks.length)"
            :disabled="busy || !planning || (!packing && line.packed)"
        /></label>
        <span v-if="pending">{{ t('loading') }}</span>
        <strong v-else-if="currentFigures">{{ t('free') }} {{ figure(line.product_id)?.free }}</strong>
      </div>
      <template v-for="a in figures.filter((v) => v.product_id === line.product_id)" :key="a.product_id">
        <span v-for="unit in currentFigures ? a.selected : []" :key="unit.id"
          >{{ t('number') }} {{ unit.number }} · {{ t(unit.state) }}
        </span>
        <UnitChoices
          v-if="packing && a.tracking === 'unit'"
          class="no-print"
          :business="business"
          :line="line"
          :busy="busy"
          @toggle="toggle(line, $event)"
        />
        <JobIssues v-if="currentFigures" :item="a" :load="moreIssues" />
      </template>
    </article>
    <section class="no-print">
      <div v-if="issue" role="alert">
        <p>{{ t('warning') }}</p>
        <UiButton
          class="transition-none"
          :disabled="busy || figures.some((row) => row.next_cursor)"
          @click="save('confirmed', issue)"
          >{{ t('proceed') }}</UiButton
        >
        <UiButton variant="outline" @click="issue = undefined">{{ t('backEdit') }}</UiButton>
      </div>
      <div v-else-if="planning || packing" class="row">
        <UiButton :disabled="busy || !valid" @click="save(plan.state)">{{ t('save') }}</UiButton>
        <template v-if="planning"
          ><UiButton v-if="plan.state === 'draft'" :disabled="busy || !valid" @click="save('confirmed')">{{
            t('confirm')
          }}</UiButton>
          <UiButton
            v-if="plan.state !== 'canceled'"
            variant="outline"
            :disabled="busy || !valid"
            @click="save('canceled')"
            >{{ t('cancelJob') }}</UiButton
          >
          <UiButton v-else :disabled="busy || !valid" @click="save('draft')">{{
            t('reopen')
          }}</UiButton></template
        >
      </div>
      <p v-if="message" :role="message === 'saved' ? 'status' : 'alert'">{{ t(message) }}</p>
      <UiButton v-if="message === 'conflictsChanged'" @click="previewRequest++">{{
        t('reviewAgain')
      }}</UiButton>
      <details v-if="planning">
        <summary>{{ t('addLine') }}</summary>
        <label>{{ t('search') }}<input v-model="search" type="search" maxlength="120" /></label>
        <div v-if="error" role="alert">
          {{ t('error') }} <UiButton @click="refetch()">{{ t('retry') }}</UiButton>
        </div>
        <p v-else-if="!products">{{ t('loading') }}</p>
        <template v-else>
          <p v-if="!products.items.length">{{ t('empty') }}</p>
          <div class="row">
            <UiButton
              v-for="p in products.items"
              :key="p.id"
              variant="outline"
              :disabled="busy || plan.lines.length >= 100 || plan.lines.some((l) => l.product_id === p.id)"
              @click="plan.lines.push({ product_id: p.id, quantity: 1, packed: false, picks: [] })"
              >{{ p.name }}</UiButton
            >
          </div>
          <UiButton v-if="cursor" @click="cursor = undefined">{{ t('first') }}</UiButton>
          <UiButton v-if="products.next_cursor" @click="cursor = products.next_cursor">{{
            t('next')
          }}</UiButton>
        </template>
      </details>
    </section>
    <JobQuote
      v-if="planning && JSON.stringify(plan) === savedPlan"
      :job="job"
      :business="business"
      :version="plan.version"
      :confirmed="plan.state === 'confirmed'"
      @saved="quoteSaved"
    />
  </section>
</template>

<style scoped>
.booking {
  max-width: none;
}
@media (min-width: 761px) {
  .booking {
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }
}
</style>
