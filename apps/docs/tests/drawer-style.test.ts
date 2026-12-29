// SPDX-License-Identifier: Elastic-2.0

import assert from 'node:assert/strict'
import { test } from 'node:test'
import { drawerStyle, styleOf } from '../build/drawer-style.ts'

test('the CSP copy matches the drawer text without interpreting escapes', () => {
  assert.equal(styleOf("createTextNode('a{}')"), 'a{}')
  assert.throws(() => styleOf(''))
  assert.throws(() => styleOf("createTextNode('a{\\n}')"))
  assert.match(drawerStyle(), /vaul/)
})
