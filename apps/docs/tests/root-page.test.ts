// SPDX-License-Identifier: Elastic-2.0

import { readFileSync } from 'node:fs'
import { runInNewContext } from 'node:vm'
import assert from 'node:assert/strict'
import { test } from 'node:test'
import { rootPage } from '../build/root-page.ts'

for (const base of ['', '/help/docs']) {
  test(`root chooses a first page under ${base || '/'} without competing redirects`, () => {
    const site = 'https://docs.example.com' + base
    const page = rootPage(site, base, 'en-US', 'example')
    const first = '/getting-started/first-item'
    for (const locale of ['en-US', 'de-DE']) {
      assert.ok(page.includes(`href="${base}/${locale}${first}" lang="${locale}"`))
      assert.ok(page.includes(`hreflang="${locale}" href="${site}/${locale}${first}"`))
    }
    assert.ok(page.includes(`hreflang="x-default" href="${site}/en-US${first}"`))
    assert.ok(
      page.includes(`<noscript><meta http-equiv="refresh" content="0;url=${base}/en-US${first}"></noscript>`),
    )
    assert.equal(page.match(/http-equiv="refresh"/g)?.length, 1)
    assert.ok(page.includes('content="noindex, follow"'))
    assert.ok(page.includes(`<script src="${base}/choose-language.js"></script>`))
    assert.equal(page.toLowerCase().split('<script').length, 2)
  })
}

for (const [language, expected] of [
  ['de-AT', 'de-DE'],
  ['en-GB', 'en-US'],
  ['fr', 'en-US'],
]) {
  test(`browser preference ${language} selects ${expected}`, () => {
    let target = ''
    runInNewContext(readFileSync(new URL('../public/choose-language.js', import.meta.url), 'utf8'), {
      URL,
      navigator: { languages: [language] },
      document: { currentScript: { src: 'https://example.org/help/choose-language.js' } },
      window: { location: { replace: (value: string) => (target = value), search: '?x', hash: '#y' } },
    })
    assert.equal(target, `/help/${expected}/getting-started/first-item?x#y`)
  })
}
