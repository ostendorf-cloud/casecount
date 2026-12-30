// SPDX-License-Identifier: Elastic-2.0
import type { Models } from '@casecount/api-client'
export function canPack(role: Models['Role']) {
  return role === 'owner' || role === 'warehouse'
}
export function canPlan(role: Models['Role']) {
  return role === 'owner' || role === 'office'
}
