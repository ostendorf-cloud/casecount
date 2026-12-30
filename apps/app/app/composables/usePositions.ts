// SPDX-License-Identifier: Elastic-2.0
import type { Models } from '@casecount/api-client'

type Position = Models['Position']

export function usePositions(business: () => string) {
  const { $api } = useNuxtApp()
  async function positions(root?: string, cursor?: string, limit = 100) {
    const page = unwrap(
      await $api.GET('/v1/businesses/{business_id}/positions', {
        params: { path: { business_id: business() }, query: { root, cursor, limit } },
      }),
    )
    // Only the immediate parent and the presence of further ancestors are displayed.
    for (const item of page.items) item.parents = item.parents.slice(0, 2)
    return page
  }
  async function position(id: string) {
    // The positions cursor is exclusive. UUIDv7's variant keeps the low 64 bits
    // nonzero, so stepping back one cannot change the timestamp or version.
    const low = BigInt('0x' + id.slice(19).replace('-', '')) - 1n
    const hex = low.toString(16).padStart(16, '0')
    const cursor = id.slice(0, 19) + hex.slice(0, 4) + '-' + hex.slice(4)
    const [row] = (await positions(undefined, cursor, 1)).items
    if (row?.id !== id) throw new Error('stale_move')
    return row
  }
  async function handover(job_id: string, cursor?: string) {
    return unwrap(
      await $api.GET('/v1/businesses/{business_id}/jobs/{job_id}/handover', {
        params: { path: { business_id: business(), job_id }, query: { cursor, limit: 100 } },
      }),
    )
  }

  async function contents(roots: string[]) {
    const rows = new Map<string, Position>()
    if (exceedsMoveLimit(roots.length, 0)) return []
    for (const root of roots) {
      if (rows.has(root)) continue
      let cursor: string | undefined
      do {
        const page = await positions(root, cursor)
        for (const row of page.items) {
          rows.set(row.id, row)
          if (exceedsMoveLimit(roots.length, rows.size)) return [...rows.values()]
        }
        cursor = page.next_cursor
      } while (cursor)
      if (!rows.has(root)) throw new Error('stale_move')
    }
    return [...rows.values()].sort((a, b) => a.id.localeCompare(b.id))
  }

  return { positions, position, handover, contents }
}
