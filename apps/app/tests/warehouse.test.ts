// SPDX-License-Identifier: Elastic-2.0
import { expect, test } from 'vitest'
import { unwrap } from '../app/composables/useWarehouse'
test('return data and retain stable refusal codes', () => {
  expect(unwrap({ response: new Response(), data: { usable: 0 } })).toEqual({ usable: 0 })
  expect(() =>
    unwrap({
      response: new Response(null, { status: 409 }),
      error: { status: 409, code: 'insufficient_stock', detail: 'Insufficient stock' },
    }),
  ).toThrow('insufficient_stock')
})

test('role controls match equipment and planning permissions', async () => {
  const { canPack, canPlan } = await import('../app/composables/roles')
  for (const role of ['owner', 'office', 'warehouse', 'read_only'] as const) {
    expect(canPack(role)).toBe(['owner', 'warehouse'].includes(role))
    expect(canPlan(role)).toBe(['owner', 'office'].includes(role))
  }
})
