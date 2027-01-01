// SPDX-License-Identifier: Elastic-2.0
import { expect, test } from 'vitest'
import {
  submission,
  moneyText,
  quoteError,
  validDays,
  movementIntent,
  moveExtras,
  exceedsMoveLimit,
  withContents,
} from '../app/composables/usePlanning'

import type { Models } from '@casecount/api-client'
test('inclusive calendar dates', () => {
  expect(validDays('2028-02-29', '2028-02-29')).toBe(true)
  expect(validDays('2027-02-29', '2027-03-01')).toBe(false)
  expect(validDays('2028-02-29', '2028-02-28')).toBe(false)
})
test('retry only the reviewed edit and preserve the draft on failure', () => {
  const plan: Models['Plan'] = {
    name: 'Tour',
    state: 'draft',
    first_day: '2027-06-02',
    last_day: '2027-06-03',
    lines: [],
  }
  const review: Models['Review'] = { plan: { ...plan, state: 'confirmed' }, availability: [] }
  expect(submission(plan, 'confirmed', review).acknowledge_digest).toBeUndefined()
  review.digest = 'a'.repeat(64)
  const retry = submission(plan, 'confirmed', review)
  expect(retry).toEqual({ plan: review.plan, acknowledge_digest: review.digest })
  expect(plan.state).toBe('draft')
  plan.name = 'New'
  expect(submission(plan, 'confirmed', review).acknowledge_digest).toBeUndefined()
  expect(plan.name).toBe('New')
})

test('retry the same movement and review extras in unit order', () => {
  const input = { action: 'checkout' as const, units: ['box'], expected: [{ id: 'box', version: '1' }] }
  const first = movementIntent(input)
  expect(movementIntent(input, first)).toEqual(first)
  expect(movementIntent({ ...input, units: ['rack'] }, first).client_id).not.toBe(first.client_id)
  const unit = (id: string) => ({ id, product_id: 'p' }) as Models['Position']
  expect(
    moveExtras(
      [{ product_id: 'p', quantity: 2, picks: [], packed: false }],
      [unit('a')],
      [unit('c'), unit('b')],
    ),
  ).toEqual(['c'])
})

test('a chosen case selects all of its outstanding contents', () => {
  const unit = (id: string, parent_id?: string) => ({ id, parent_id }) as Models['Position']
  const rows = [
    unit('d', 'c'),
    unit('b', 'a'),
    unit('c', 'b'),
    unit('a'),
    unit('y', 'x'),
    unit('x'),
    unit('z'),
  ]
  const ids = (chosen: string[]) => withContents(rows, chosen).map((u) => u.id)
  expect(ids([])).toEqual([])
  expect(ids(['a'])).toEqual(['d', 'b', 'c', 'a'])
  expect(ids(['c'])).toEqual(['d', 'c'])
  expect(ids(['a', 'c', 'x'])).toEqual(['d', 'b', 'c', 'a', 'y', 'x'])
  const chain = Array.from({ length: 20000 }, (_, n) => unit(String(n), n ? String(n - 1) : undefined))
  expect(withContents(chain, ['0'])).toHaveLength(20000)
})

test('movement limits count selections separately from expanded contents', () => {
  expect(exceedsMoveLimit(100, 1000)).toBe(false)
  expect(exceedsMoveLimit(101, 101)).toBe(true)
  expect(exceedsMoveLimit(1, 1001)).toBe(true)
})

test('large quote totals keep their last cent', () => {
  expect(moneyText('10000000000000001', 'en-US')).toBe('€100,000,000,000,000.01')
  expect(moneyText('1', 'de-DE')).toContain('0,01')
})

test('quote problems distinguish lookup, replay and input failures', () => {
  expect(quoteError('source_unavailable')).toBe('quoteSource')
  expect(quoteError('retry_unavailable')).toBe('quoteRetry')
  expect(quoteError('invalid_quote')).toBe('quoteInvalid')
})
