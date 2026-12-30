<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import type { Models } from '@casecount/api-client'
type Position = Models['Position']
type Move = Models['Move']
const props = defineProps<{ business: string; canEdit: boolean; unit?: string; job?: string }>()
const emit = defineEmits<{ changed: [] }>()
const { t } = useI18n()
const { $api } = useNuxtApp()
const path = {
  get business_id() {
    return props.business
  },
}
const plan = ref<Models['Plan']>()
const readPlan = useHandoverPlan()
const local = useLocalePath()
const busy = ref(false),
  loaded = ref(false),
  message = ref(''),
  locationName = ref(''),
  locationId = ref(''),
  target = ref(''),
  accepted = ref(false)
const { positions, position, handover, contents } = usePositions(() => props.business)
const choices = shallowRef<Position[]>([])
const next = ref<string>()
const outstanding = shallowRef<Position[]>([])
const selected = shallowRef<Position[]>([])
const parent = shallowRef<Position>()
const locations = ref<Models['Location'][]>([]),
  history = ref<Models['Event'][]>([])
const chosen = ref<string[]>([]),
  exceptions = ref<Record<string, '' | 'missing' | 'defective'>>({})
const action = ref<Move['action']>(props.job ? 'checkout' : 'place')
const byId = computed(() => {
  const index = new Map<string, Position>()
  if (parent.value) index.set(parent.value.id, parent.value)
  for (const list of [choices.value, outstanding.value, selected.value])
    for (const row of list) index.set(row.id, row)
  return index
})
const current = computed(() => (props.unit ? byId.value.get(props.unit) : undefined))
const candidates = computed(() => {
  if (action.value !== 'checkout') return outstanding.value
  const ids = new Set([...choices.value.map((u) => u.id), ...chosen.value])
  return [...ids]
    .map((id) => byId.value.get(id))
    .filter((u): u is Position => !!u && u.state === 'ready' && u.destination === 'warehouse')
})
const remainingPicks = computed(() => {
  const out = new Set(outstanding.value.map((u) => u.id))
  return plan.value?.lines.flatMap((l) => l.picks).filter((id) => !out.has(id)) ?? []
})
const tooLarge = computed(() => exceedsMoveLimit(chosen.value.length, selected.value.length))
const extras = computed(() =>
  action.value === 'checkout' && !tooLarge.value
    ? moveExtras(plan.value?.lines ?? [], outstanding.value, selected.value)
    : [],
)
const containers = computed(() => {
  const excluded = new Set(selected.value.map((u) => u.id))
  return choices.value.filter(
    (u) => u.kind && u.destination === 'warehouse' && u.state !== 'retired' && !excluded.has(u.id),
  )
})
const actions = computed<Move['action'][]>(() => {
  if (!props.canEdit) return []
  if (props.job) return ['checkout', 'return', 'lost']
  const u = current.value
  if (!u || u.state === 'retired') return []
  if (u.destination === 'service') return ['restore', 'lost']
  if (u.destination !== 'warehouse') return []
  return u.parent_id
    ? ['unpack', 'pack', 'place', 'service', 'sold', 'lost']
    : ['place', 'pack', 'service', 'sold', 'lost']
})
function name(u: Position) {
  return u.name + ' · ' + t('number') + ' ' + u.number
}
function describe(id: string) {
  const u = byId.value.get(id)
  return u ? name(u) : id
}
function destination(u: Position | Models['Event']) {
  return (
    locations.value.find((l) => l.id === u.location_id)?.name ??
    t(u.destination === 'out' ? 'checkedOut' : u.destination)
  )
}
function verb(a: string) {
  return t('move_' + a)
}
async function pages<T>(get: (cursor?: string) => Promise<{ items: T[]; next_cursor?: string }>) {
  const items: T[] = []
  let cursor: string | undefined
  do {
    const page = await get(cursor)
    items.push(...page.items)
    cursor = page.next_cursor
  } while (cursor)
  return items
}
let prior: Move | undefined
async function more() {
  const page = await positions(undefined, next.value, 25)
  choices.value = [...choices.value, ...page.items]
  next.value = page.next_cursor
}
async function review() {
  accepted.value = false
  if (props.job && action.value !== 'checkout') {
    const ids = new Set(chosen.value)
    selected.value = outstanding.value.filter((u) => ids.has(u.id) || u.parents.some((id) => ids.has(id)))
    return
  }
  selected.value = []
  selected.value = await contents(chosen.value)
}
async function clearSelection() {
  chosen.value = []
  await review()
}
async function reset(keep = false) {
  exceptions.value = {}
  target.value = ''
  locationId.value = ''
  if (props.job && props.canEdit) {
    const ids = new Set(outstanding.value.map((u) => u.id))
    if (action.value === 'checkout') {
      chosen.value = keep ? chosen.value.filter((id) => !ids.has(id)) : remainingPicks.value.slice(0, 100)
    } else {
      chosen.value = keep ? chosen.value.filter((id) => ids.has(id)) : []
    }
    const count = chosen.value.length
    await review()
    if (action.value === 'checkout' && !tooLarge.value) {
      const available = new Set(candidates.value.map((u) => u.id))
      chosen.value = chosen.value.filter((id) => available.has(id))
      if (!chosen.value.length) selected.value = []
      else if (count !== chosen.value.length) await review()
    }
  }
  if (['pack', 'checkout'].includes(action.value) && !choices.value.length && !next.value) await more()
}
async function update(read: () => Promise<void>) {
  busy.value = true
  message.value = ''
  try {
    await read()
  } catch {
    loaded.value = false
    message.value = 'error'
  } finally {
    busy.value = false
  }
}
async function load(keep = false) {
  loaded.value = false
  choices.value = []
  next.value = undefined
  parent.value = undefined
  if (props.job && props.canEdit) {
    plan.value = await readPlan(props.business, props.job)
    if (plan.value.state !== 'confirmed') {
      message.value = 'stale_move'
      return
    }
  }
  if (props.job) outstanding.value = await pages((cursor) => handover(props.job!, cursor))
  if (props.unit) {
    chosen.value = [props.unit]
    await review()
    const id = current.value?.parent_id
    if (id) parent.value = await position(id)
  }
  locations.value = await pages(async (cursor) =>
    unwrap(
      await $api.GET('/v1/businesses/{business_id}/locations', {
        params: { path, query: { cursor, limit: 100 } },
      }),
    ),
  )
  if (props.unit)
    history.value = await pages(async (cursor) =>
      unwrap(
        await $api.GET('/v1/businesses/{business_id}/units/{unit_id}/history', {
          params: { path: { ...path, unit_id: props.unit! }, query: { cursor, limit: 100 } },
        }),
      ),
    )
  if (!keep || !actions.value.includes(action.value)) action.value = actions.value[0] ?? 'place'
  await reset(keep)
  loaded.value = true
}
async function run(write?: () => Promise<void>) {
  if (busy.value) return
  busy.value = true
  message.value = ''
  try {
    if (write) {
      await write()
      prior = undefined
      emit('changed')
      message.value = 'saved'
    }
    await load()
  } catch (e) {
    const code = e instanceof Error ? e.message : ''
    message.value = ['stale_move', 'invalid_move', 'reused_id', 'conflict'].includes(code) ? code : 'failed'
    if (message.value !== 'failed') {
      prior = undefined
      try {
        await load(code === 'stale_move')
      } catch {
        message.value = 'error'
      }
    }
  } finally {
    busy.value = false
  }
}
function toggle(e: Event) {
  if ((e.target as HTMLDetailsElement).open) run()
}
function addLocation() {
  run(async () => {
    unwrap(
      await $api.POST('/v1/businesses/{business_id}/locations', {
        params: { path },
        body: { name: locationName.value },
      }),
    )
    locationName.value = ''
  })
}
function designate(kind: 'case' | 'rack') {
  run(async () => {
    unwrap(
      await $api.POST('/v1/businesses/{business_id}/containers', {
        params: { path },
        body: { unit_id: props.unit!, kind },
      }),
    )
  })
}
function submit() {
  if (busy.value || !loaded.value || tooLarge.value) return
  const a = action.value
  const body = movementIntent(
    {
      action: a,
      units: [...chosen.value],
      expected: [
        ...selected.value,
        ...containers.value.filter((u) => a === 'pack' && u.id === target.value),
      ].map(({ id, version }) => ({ id, version })),
      container_id: a === 'pack' ? target.value : undefined,
      location_id: ['place', 'return', 'restore', 'unpack'].includes(a)
        ? locationId.value || undefined
        : undefined,
      job_id: props.job,
      job_version: plan.value?.version,
      extras: a === 'checkout' ? extras.value : undefined,
      exceptions:
        a === 'return'
          ? selected.value.flatMap(({ id }) => {
              const outcome = exceptions.value[id]
              return outcome ? [{ id, outcome }] : []
            })
          : undefined,
    },
    prior,
  )
  if (prior && prior !== body) {
    prior = undefined
    run().then(() => {
      message.value = 'stale_move'
    })
    return
  }
  prior = body
  run(async () => {
    unwrap(await $api.POST('/v1/businesses/{business_id}/movements', { params: { path }, body }))
  })
}
</script>
<template>
  <details class="no-print" @toggle="toggle">
    <summary>
      <strong>{{ t(job ? 'handover' : unit ? 'whereabouts' : 'locations') }}</strong>
    </summary>
    <p v-if="message" :role="message === 'saved' ? 'status' : 'alert'">{{ t(message) }}</p>
    <p v-if="busy" role="status">{{ t('loading') }}</p>
    <UiButton v-if="!busy && !loaded" @click="run()">{{ t('retry') }}</UiButton>
    <fieldset v-if="loaded" :disabled="busy" class="moves">
      <div>
        <template v-if="canEdit && !job && !unit">
          <label>{{ t('locationName') }}<input v-model="locationName" maxlength="120" /></label>
          <UiButton :disabled="!locationName.trim()" @click="addLocation">{{ t('addLocation') }}</UiButton>
        </template>
        <template v-if="current">
          <strong>{{ name(current) }} · {{ destination(current) }}</strong>
          <p v-if="current.parents.length">
            {{ describe(current.parents[0]!) + (current.parents.length > 1 ? ' → …' : '') }}
          </p>
          <NuxtLink
            v-if="current.job_id && ['out', 'missing'].includes(current.destination)"
            :to="local('/jobs/' + current.job_id)"
            >{{ t('handover') }}</NuxtLink
          >
          <p v-if="current.kind">{{ t(current.kind) }}</p>
          <div
            v-else-if="canEdit && current.destination === 'warehouse' && current.state !== 'retired'"
            class="row"
          >
            <UiButton variant="outline" @click="designate('case')">{{ t('makeCase') }}</UiButton><UiButton
              variant="outline"
              @click="designate('rack')"
              >{{ t('makeRack') }}</UiButton
            >
          </div>
        </template>
        <template v-if="job">
          <strong>{{ t('stillOut', { n: outstanding.length }) }}</strong>
          <p v-for="u in outstanding" :key="u.id">{{ name(u) }} · {{ destination(u) }}</p>
        </template>
        <template v-if="actions.length">
          <label
            >{{ t('movement')
            }}<select v-model="action" @change="update(() => reset())">
              <option v-for="a in actions" :key="a" :value="a">{{ verb(a) }}</option>
            </select></label
          >
          <label v-if="action === 'pack'"
            >{{ t('container')
            }}<select v-model="target">
              <option value="">–</option>
              <option v-for="u in containers" :key="u.id" :value="u.id">
                {{ name(u) }} · {{ t(u.kind) }}
              </option>
            </select></label
          >
          <label v-if="['place', 'return', 'restore', 'unpack'].includes(action)"
            >{{ t('locations')
            }}<select v-model="locationId">
              <option value="">–</option>
              <option v-for="l in locations" :key="l.id" :value="l.id">{{ l.name }}</option>
            </select></label
          >
          <p v-if="job && action === 'checkout' && remainingPicks.length > 100">{{ t('checkoutBatch') }}</p>
          <UiButton v-if="job && tooLarge" @click="update(clearSelection)">{{
            t('clearSelection')
          }}</UiButton>
          <div v-if="job" class="choices">
            <label v-for="u in candidates" :key="u.id" class="row"
              ><input v-model="chosen" type="checkbox" :value="u.id" @change="update(review)" />{{
                name(u)
              }}
              · {{ destination(u) }}</label
            >
          </div>
          <UiButton v-if="next && ['pack', 'checkout'].includes(action)" @click="update(more)">{{
            t('next')
          }}</UiButton>
        </template>
      </div>
      <div v-if="unit || (job && canEdit)">
        <strong>{{ t('contents', { n: tooLarge ? '…' : selected.length }) }}</strong>
        <p v-if="tooLarge" role="alert">{{ t('moveLimit') }}</p>
        <div v-for="u in tooLarge ? [] : selected" :key="u.id">
          {{ name(u) }} · {{ t(u.state) }} <strong v-if="extras.includes(u.id)">{{ t('extra') }}</strong>
          <small v-if="u.parent_id && u.id !== unit">{{ describe(u.parent_id) }}</small>
          <label v-if="action === 'return'"
            >{{ t('outcome') }} {{ u.number
            }}<select v-model="exceptions[u.id]">
              <option :value="undefined">{{ t('returned') }}</option>
              <option value="missing">{{ t('missing') }}</option>
              <option value="defective">{{ t('defective') }}</option>
            </select></label
          >
        </div>
        <label v-if="extras.length || ['sold', 'lost'].includes(action)" class="row"
          ><input v-model="accepted" type="checkbox" />{{ t('reviewMove') }}</label
        >
        <UiButton
          v-if="actions.length"
          :disabled="
            tooLarge ||
            !selected.length ||
            (action === 'pack' && !target) ||
            (action === 'place' && !locationId) ||
            ((extras.length > 0 || ['sold', 'lost'].includes(action)) && !accepted)
          "
          @click="submit"
          >{{ verb(action) }}</UiButton
        >
      </div>
      <div v-else-if="!job">
        <p v-for="l in locations" :key="l.id">{{ l.name }}</p>
      </div>
    </fieldset>
    <ol v-if="loaded && unit">
      <li v-for="event in history" :key="event.id">
        {{ new Date(event.created_at).toLocaleString() }} · {{ verb(event.action) }} ·
        {{ destination(event) }} {{ event.parent_id ? describe(event.parent_id) : '' }}
        {{ event.outcome === 'none' ? '' : t(event.outcome) }}
      </li>
    </ol>
  </details>
</template>
<style scoped>
.moves {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 1rem;
  padding: 1rem;
  border: 1px solid var(--border);
  border-radius: 0.8rem;
}
.moves > div {
  display: grid;
  align-content: start;
  gap: 0.8rem;
  min-width: 0;
}
.moves button,
.moves select,
.choices label {
  min-height: 48px;
}
.choices {
  max-height: 18rem;
  overflow: auto;
}
@media (max-width: 760px) {
  .moves {
    grid-template-columns: minmax(0, 1fr);
  }
}
</style>
