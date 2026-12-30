// SPDX-License-Identifier: Elastic-2.0
import assert from 'node:assert/strict'
import { test } from 'node:test'
import { readFileSync } from 'node:fs'
const root = '.output/public/'
const base = '/__ss_base__/'
for (const lang of ['en-US', 'de-DE']) {
  test(lang + ' routes and metadata', () => {
    assert.ok(readFileSync(root + 'index.html', 'utf8').includes('href="' + base + lang + '/"'))
    for (const page of ['', 'privacy', 'imprint']) {
      const path = lang + '/' + page
      const html = readFileSync(root + path + (page ? '/' : '') + 'index.html', 'utf8')
      assert.match(html, /<title>[^<]+ · Casecount<\/title>/)
      assert.match(html, /<meta name="description" content="[^"]+"/)
      assert.ok(html.includes('lang="' + lang + '"'))
      assert.ok(
        html.includes(
          'rel="canonical" href="https://__ss_origin__.invalid' + base + path + (page ? '/' : '') + '"',
        ),
      )
      for (const other of ['en-US', 'de-DE'])
        assert.ok(
          html.includes(
            'hreflang="' +
              other +
              '" href="https://__ss_origin__.invalid' +
              base +
              other +
              '/' +
              page +
              (page ? '/' : '') +
              '"',
          ),
        )
      for (const legal of ['imprint', 'privacy'])
        assert.ok(html.includes('href="' + base + lang + '/' + legal + '/"'))
      assert.ok(html.includes('href="https://docs.casecount.de/' + lang + '/getting-started/first-item"'))
      if (!page) {
        assert.ok(html.includes('href="https://app.casecount.de"'))
        assert.match(html, /VPN/)
        assert.ok(html.includes('src="' + base + 'job-' + lang + '.webp"'))
      }
    }
  })
}
