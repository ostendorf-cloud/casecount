// SPDX-License-Identifier: Elastic-2.0

import assert from 'node:assert/strict'
import { spawn } from 'node:child_process'
import { once } from 'node:events'
import { createServer } from 'node:net'
import { test } from 'node:test'
import { setTimeout as delay } from 'node:timers/promises'

test('static-server substitutes the site path and legal links in both languages', async (t) => {
  const probe = createServer().listen(0, '127.0.0.1')
  await once(probe, 'listening')
  const address = probe.address()
  assert.ok(address && typeof address !== 'string')
  const host = '127.0.0.1:' + address.port
  const site = 'http://' + host + '/help'
  await new Promise<void>((resolve) => probe.close(() => resolve()))

  const server = spawn('static-server', [
    'serve',
    '--manifest',
    '../../build/docs/static-server.yaml',
    '--listen',
    host,
    '--public-url',
    site,
    '--var',
    'imprint_url=https://example.org/imprint',
    '--var',
    'privacy_url=https://example.org/privacy',
    '.output/public',
  ])
  t.after(() => {
    server.kill()
  })
  const read = async (path: string) => {
    const response = await fetch(site + path)
    assert.equal(response.status, 200, path)
    return response.text()
  }
  for (let i = 0; i < 100; i++) {
    if (await fetch(site + '/robots.txt').catch(() => undefined)) break
    await delay(100)
  }
  assert.ok((await read('/robots.txt')).includes(site + '/sitemap_index.xml'))
  for (const locale of ['de-DE', 'en-US']) {
    const path = '/' + locale + '/guides/units'
    const html = await read(path)
    assert.ok(html.includes(`rel="canonical" href="${site}${path}"`))
    const sitemap = await read('/__sitemap__/' + locale + '.xml')
    for (const language of ['en-US', 'de-DE']) {
      const link = `href="${site}/${language}/guides/units" hreflang="${language}"`
      assert.ok(html.includes(link), link)
      assert.ok(sitemap.includes(link), link)
    }
    for (const page of ['imprint', 'privacy']) {
      assert.ok(html.includes(`href="https://example.org/${page}"`))
    }
    assert.ok((await read('/' + locale + '/api/inventory/changestock')).includes('stock-changes'))
    assert.ok((await read('/' + locale + '/reference/settings')).includes('CASECOUNT_DATABASE_URL'))
  }
})
