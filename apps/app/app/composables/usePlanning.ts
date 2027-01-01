// SPDX-License-Identifier: Elastic-2.0
import { useQuery } from '@pinia/colada'
import type { Models } from '@casecount/api-client'

export function today() {
  const now = new Date()
  return new Date(now.getTime() - now.getTimezoneOffset() * 60000).toISOString().slice(0, 10)
}
export function validDays(first: string, last: string) {
  return (
    first <= last &&
    [first, last].every(
      (d) =>
        /^\d{4}-\d\d-\d\d$/.test(d) &&
        d > '0000-12-31' &&
        Number.isFinite(Date.parse(d)) &&
        new Date(d).toISOString().startsWith(d),
    )
  )
}
export function extendIssues(
  items: Models['Availability'][],
  item: Models['Availability'],
  page: Models['Availability'][],
) {
  const more = page.find((row) => row.product_id === item.product_id)
  if (!more) throw new Error('failed')
  return items.map((row) =>
    row === item ? { ...row, issues: [...row.issues, ...more.issues], next_cursor: more.next_cursor } : row,
  )
}
export function submission(
  plan: Models['Plan'],
  state: Models['Plan']['state'],
  review?: Models['Review'],
): Models['Submission'] {
  const next = { ...plan, state }
  const accepted = review && samePlan(review.plan, next) ? review : undefined
  return {
    plan: next,
    acknowledge_digest: accepted?.digest,
  }
}
export function usePlanning() {
  const { $api } = useNuxtApp()
  const currentUser = useCurrentUser()
  const route = useRoute()
  const job_id = String(route.params.id || '')
  const cursor = computed(() => String(route.query.cursor || '') || undefined)
  const query = useQuery({
    key: () => ['planning', job_id, cursor.value || ''],
    staleTime: 0,
    gcTime: 0,
    query: async () => {
      const member = (await currentUser()).businesses[0]
      if (!member) {
        location.replace(
          '/' + (localStorage.getItem('language') === 'de-DE' ? 'de-DE' : 'en-US') + '/account',
        )
        throw new Error('forbidden')
      }
      const { id: business_id, role } = member
      const path = { business_id, job_id }
      if (job_id)
        return {
          path,
          role,
          job: unwrap(await $api.GET('/v1/businesses/{business_id}/jobs/{job_id}', { params: { path } })),
        }
      return {
        path,
        role,
        page: unwrap(
          await $api.GET('/v1/businesses/{business_id}/jobs', {
            params: { path, query: { cursor: cursor.value } },
          }),
        ),
      }
    },
  })
  return query
}
export function samePlan<T>(left: T, right: T) {
  const key = (plan: T) =>
    JSON.stringify(plan, (_, value) =>
      value && typeof value === 'object' && !Array.isArray(value)
        ? Object.fromEntries(Object.entries(value).sort(([a], [b]) => a.localeCompare(b)))
        : value,
    )
  return key(left) === key(right)
}

export function moveExtras(
  lines: Models['PackingLine'][],
  outstanding: Models['Position'][],
  selected: Models['Position'][],
) {
  const capacity = new Map(lines.map((l) => [l.product_id, l.quantity]))
  function consume(u: Models['Position']) {
    const remaining = (capacity.get(u.product_id) ?? 0) - 1
    capacity.set(u.product_id, remaining)
    return remaining < 0
  }
  outstanding.forEach(consume)
  return [...selected]
    .sort((a, b) => a.id.localeCompare(b.id))
    .filter(consume)
    .map((u) => u.id)
}

export function withContents(outstanding: Models['Position'][], chosen: string[]) {
  const children = new Map<string, string[]>()
  for (const { id, parent_id } of outstanding) {
    if (!parent_id) continue
    const siblings = children.get(parent_id)
    if (siblings) siblings.push(id)
    else children.set(parent_id, [id])
  }
  // A set also iterates over the ids added during the loop.
  const ids = new Set(chosen)
  for (const id of ids) for (const child of children.get(id) ?? []) ids.add(child)
  return outstanding.filter((u) => ids.has(u.id))
}

export function movementIntent(
  input: Omit<Models['Move'], 'client_id'>,
  prior?: Models['Move'],
): Models['Move'] {
  if (prior && JSON.stringify({ ...input, client_id: prior.client_id }) === JSON.stringify(prior))
    return prior
  return { ...input, client_id: crypto.randomUUID() }
}

export function useHandoverPlan() {
  const { $api } = useNuxtApp()
  return async (business_id: string, job_id: string) =>
    unwrap(
      await $api.GET('/v1/businesses/{business_id}/jobs/{job_id}', {
        params: { path: { business_id, job_id } },
      }),
    ).review.plan
}

export function exceedsMoveLimit(chosen: number, affected: number) {
  return chosen > 100 || affected > 1000
}

export function moneyText(cents: string, locale: string) {
  const whole = BigInt(cents) / 100n
  return new Intl.NumberFormat(locale, { style: 'currency', currency: 'EUR' })
    .formatToParts(whole)
    .map((part) => (part.type === 'fraction' ? cents.padStart(2, '0').slice(-2) : part.value))
    .join('')
}
export function quoteError(code: string) {
  switch (code) {
    case 'stale_job':
      return 'quoteStale'
    case 'source_unavailable':
      return 'quoteSource'
    case 'retry_unavailable':
      return 'quoteRetry'
    case 'invalid_request':
    case 'invalid_quote':
      return 'quoteInvalid'
    case 'forbidden':
      return 'quoteForbidden'
    default:
      return 'quoteFailed'
  }
}
export function useQuotes(business_id: string, job_id: string) {
  const { $api } = useNuxtApp()
  const path = { business_id, job_id }
  const endpoint = '/v1/businesses/{business_id}/jobs/{job_id}/quote'
  const quote = useQuery({
    key: ['quote', business_id, job_id],
    enabled: false,
    gcTime: 0,
    query: async () => unwrap(await $api.GET(endpoint, { params: { path } })),
  })
  const filters = ref<{ search?: string; cursor?: string }>({})
  const customers = useQuery({
    key: () => ['customers', business_id, filters.value.search ?? '', filters.value.cursor ?? ''],
    enabled: false,
    gcTime: 0,
    query: async () =>
      unwrap(
        await $api.GET('/v1/businesses/{business_id}/customers', {
          params: { path: { business_id }, query: filters.value },
        }),
      ),
  })
  return {
    get: async () => (await quote.refetch(true)).data!,
    save: async (body: Models['QuoteSettings']) =>
      unwrap(await $api.POST(endpoint, { params: { path }, body })),
    send: async (body: Models['SendQuote']) =>
      unwrap(
        await $api.POST('/v1/businesses/{business_id}/jobs/{job_id}/quote/send', { params: { path }, body }),
      ),
    retry: async () =>
      unwrap(await $api.POST('/v1/businesses/{business_id}/jobs/{job_id}/quote/retry', { params: { path } })),
    customers: async (search?: string, cursor?: string) => {
      filters.value = { search, cursor }
      await nextTick()
      return (await customers.refetch(true)).data!
    },
    contact: async (body: Models['CustomerInput'], customer_id?: string) =>
      customer_id
        ? unwrap(
            await $api.PATCH('/v1/businesses/{business_id}/customers/{customer_id}', {
              params: { path: { business_id, customer_id } },
              body,
            }),
          )
        : unwrap(await $api.POST('/v1/businesses/{business_id}/customers', { params: { path }, body })),
  }
}
