// SPDX-License-Identifier: Elastic-2.0
import { expect, test } from 'vitest'
import en from '../i18n/locales/en-US.json'
import de from '../i18n/locales/de-DE.json'
test('both languages cover all labels and equipment states', () => {
  expect(Object.keys(en).sort()).toEqual(Object.keys(de).sort())
  for (const labels of [en, de]) {
    expect(Object.values(labels).every((s) => s.trim())).toBe(true)
    expect(Object.keys(labels)).toEqual(
      expect.arrayContaining([
        'unit',
        'count',
        'ready',
        'retired',
        'defective',
        'purchase',
        'loss',
        'correction',
      ]),
    )
  }
})
