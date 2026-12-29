// SPDX-License-Identifier: Elastic-2.0

import { readFileSync, realpathSync } from 'node:fs'
import { createRequire } from 'node:module'
import { fileURLToPath } from 'node:url'

const styleText = /createTextNode\('([^'\\]*)'\)/

export function styleOf(source: string): string {
  const text = styleText.exec(source)?.[1]
  if (!text)
    throw new Error(
      'vaul-vue adds its style in a new way or not at all: update or remove build/drawer-style.ts',
    )
  return text
}

// Only the layer depends on vaul-vue, so it is resolved from there.
export function drawerStyle(): string {
  const layer = realpathSync(
    fileURLToPath(new URL('../node_modules/@kirchdev/duxt/package.json', import.meta.url)),
  )
  const entry = createRequire(layer)
    .resolve('vaul-vue')
    .replace(/index\.umd\.cjs$/, 'index.js')
  return styleOf(readFileSync(entry, 'utf8'))
}
