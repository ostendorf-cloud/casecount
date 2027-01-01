// SPDX-License-Identifier: Elastic-2.0
import { useQuery } from '@pinia/colada'
import type { Models } from '@casecount/api-client'
export function unwrap<T>(result: { data?: T; error?: Models['Problem']; response: Response }): T {
  if (result.response.status === 401)
    location.replace('/' + (localStorage.getItem('language') === 'de-DE' ? 'de-DE' : 'en-US') + '/sign-in')
  if (!result.response.ok) throw new Error(result.error?.code || 'failed', { cause: result.error })
  return result.data as T
}
export function useWarehouse() {
  const { $api } = useNuxtApp()
  const currentUser = useCurrentUser()
  const route = useRoute()
  const pid = computed(() => String(route.params.id || ''))
  const path = reactive({ business_id: '', product_id: '' })
  const cursor = computed(() => (typeof route.query.cursor === 'string' ? route.query.cursor : undefined))
  const query = useQuery({
    key: () => ['warehouse', route.fullPath],
    staleTime: 0,
    gcTime: 0,
    query: async () => {
      const me = await currentUser()
      const business = me.businesses[0]
      if (!business) {
        location.replace(
          '/' + (localStorage.getItem('language') === 'de-DE' ? 'de-DE' : 'en-US') + '/account',
        )
        throw new Error('No business')
      }
      path.business_id = business.id
      path.product_id = pid.value
      const tracking = route.query.tracking
      const result: {
        canEdit: boolean
        business: string
        product?: Models['Product']
        products: Models['Product'][]
        units: Models['Unit'][]
        changes: Models['Change'][]
        next?: string
      } = { canEdit: canPack(business.role), business: business.name, products: [], units: [], changes: [] }
      const params = { path, query: { cursor: cursor.value } }
      if (!pid.value) {
        const page = unwrap(
          await $api.GET('/v1/businesses/{business_id}/products', {
            params: {
              path,
              query: {
                ...params.query,
                q: String(route.query.q || ''),
                tracking: tracking === 'unit' || tracking === 'count' ? tracking : undefined,
                archived: route.query.archived === 'true',
              },
            },
          }),
        )
        result.products = page.items
        result.next = page.next_cursor
      } else {
        result.product = unwrap(
          await $api.GET('/v1/businesses/{business_id}/products/{product_id}', { params: { path } }),
        )
        if (result.product.tracking === 'unit') {
          const page = unwrap(
            await $api.GET('/v1/businesses/{business_id}/products/{product_id}/units', { params }),
          )
          result.units = page.items
          result.next = page.next_cursor
        } else {
          const page = unwrap(
            await $api.GET('/v1/businesses/{business_id}/products/{product_id}/stock-changes', { params }),
          )
          result.changes = page.items
          result.next = page.next_cursor
        }
      }
      return result
    },
  })
  const firstDay = ref(today()),
    lastDay = ref(today())
  const impacts = ref<Models['Availability'][]>([])
  const availability = ref<Models['Availability'][]>([])
  const unavailable = ref(false)
  const calculating = ref(false)
  watch(
    [firstDay, lastDay, query.data, query.asyncStatus],
    async ([first_day, last_day, data], _, cleanup) => {
      let current = true
      cleanup(() => (current = false))
      availability.value = []
      unavailable.value = false
      calculating.value = false
      if (!data || !validDays(first_day, last_day)) return
      const products = data.product ? [data.product.id] : data.products.map((p) => p.id)
      if (!products.length) return
      calculating.value = true
      try {
        const result = unwrap(
          await $api.POST('/v1/businesses/{business_id}/availability', {
            params: { path },
            body: { products, first_day, last_day },
          }),
        )
        if (current) availability.value = result.items
      } catch {
        if (current) unavailable.value = true
      } finally {
        if (current) calculating.value = false
      }
    },
    { immediate: true },
  )
  function figure(id: string) {
    return availability.value.find((a) => a.product_id === id)
  }
  let impactDay = ''
  async function moreIssues(item: Models['Availability'], cursor: string) {
    const impact = impacts.value.includes(item)
    const target = impact ? impacts : availability
    const page = unwrap(
      await $api.POST('/v1/businesses/{business_id}/availability', {
        params: { path, query: { cursor } },
        body: {
          products: [item.product_id],
          first_day: impact ? impactDay : firstDay.value,
          last_day: impact ? '9999-12-31' : lastDay.value,
        },
      }),
    )
    target.value = extendIssues(target.value, item, page.items)
  }
  function stock(day: string, result: unknown) {
    impactDay = day
    impacts.value = (result as Models['Figures'] | undefined)?.items || []
  }
  const message = ref(''),
    busy = ref(false)
  async function save(fn: () => Promise<void>) {
    if (busy.value) return
    busy.value = true
    message.value = ''
    try {
      await fn()
      message.value = 'saved'
      await query.refetch()
    } catch (e) {
      message.value =
        e instanceof Error && e.message === 'insufficient_stock'
          ? 'negative'
          : e instanceof Error && e.message === 'invalid_move'
            ? 'invalid_move'
            : 'failed'
    } finally {
      busy.value = false
    }
  }
  const localePath = useLocalePath()
  function product(body: Models['NewProduct']) {
    if (!body.rentable) body = { ...body, day_rate_cents: undefined }
    return save(async () => {
      if (pid.value) {
        unwrap(
          await $api.PATCH('/v1/businesses/{business_id}/products/{product_id}', { params: { path }, body }),
        )
        return
      }
      const added = unwrap(
        await $api.POST('/v1/businesses/{business_id}/products', { params: { path }, body }),
      )
      await navigateTo(localePath('/equipment/' + added.id))
    })
  }
  function archive(restore: boolean) {
    return save(async () => {
      unwrap(
        await $api.POST(
          restore
            ? '/v1/businesses/{business_id}/products/{product_id}/restore'
            : '/v1/businesses/{business_id}/products/{product_id}/archive',
          { params: { path } },
        ),
      )
    })
  }
  function add(quantity: number) {
    return save(async () => {
      const day = today()
      stock(
        day,
        unwrap(
          await $api.POST('/v1/businesses/{business_id}/products/{product_id}/units', {
            params: { path },
            body: { quantity, impact_from: day },
          }),
        ),
      )
    })
  }
  function edit(v: Models['Unit']) {
    return save(async () => {
      const day = today()
      stock(
        day,
        unwrap(
          await $api.PATCH('/v1/businesses/{business_id}/units/{unit_id}', {
            params: { path: { ...path, unit_id: v.id } },
            body: { impact_from: day, serial_number: v.serial_number, note: v.note, state: v.state },
          }),
        ),
      )
    })
  }
  function change(body: Models['NewChange']) {
    return save(async () => {
      const day = today()
      stock(
        day,
        unwrap(
          await $api.POST('/v1/businesses/{business_id}/products/{product_id}/stock-changes', {
            params: { path },
            body: { ...body, impact_from: day },
          }),
        ),
      )
    })
  }
  return {
    ...query,
    businessId: computed(() => path.business_id),
    firstDay,
    lastDay,
    figure,
    unavailable,
    calculating,
    impacts,
    moreIssues,
    product,
    archive,
    add,
    edit,
    change,
    message,
    busy,
  }
}
export async function signOut() {
  const { $api } = useNuxtApp()
  const url = useLocalePath()('/sign-in')
  unwrap(await $api.POST('/v1/auth/sign-out', {}))
  location.replace(url)
}
