// SPDX-License-Identifier: Elastic-2.0
import { expect, test } from 'vitest'
import { submission, validDays } from '../app/composables/usePlanning'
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
  expect(submission(plan, 'confirmed', review).acknowledge).toEqual(review)
  expect(plan.state).toBe('draft')
  plan.name = 'New'
  expect(submission(plan, 'confirmed', review).acknowledge).toBeUndefined()
  expect(plan.name).toBe('New')
})
