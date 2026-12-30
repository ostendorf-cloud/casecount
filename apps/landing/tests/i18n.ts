// SPDX-License-Identifier: Elastic-2.0
import assert from 'node:assert/strict'
import { test } from 'node:test'
import en from '../i18n/locales/en-US.json' with { type: 'json' }
import de from '../i18n/locales/de-DE.json' with { type: 'json' }
test('all translations are present', () => {
  assert.deepEqual(Object.keys(en).sort(), Object.keys(de).sort())
  for (const value of [...Object.values(en), ...Object.values(de)]) assert.ok(value.trim())
})
