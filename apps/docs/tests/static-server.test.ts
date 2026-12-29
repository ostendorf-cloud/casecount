// SPDX-License-Identifier: Elastic-2.0

import assert from 'node:assert/strict'
import { globSync, readFileSync } from 'node:fs'
import { test } from 'node:test'
import { brokenLinks } from '../scripts/output-links.ts'

test('documentation pages contain no reserved static-server markers', () => {
  for (const page of globSync(`${import.meta.dirname}/../../../docs/**/*.md`)) {
    assert.doesNotMatch(readFileSync(page, 'utf8'), /__ss_/i, page)
  }
})

test('the exported redirects point directly to files under one deployment base', () => {
  const read = (file: string) => readFileSync(new URL('../.output/public/' + file, import.meta.url), 'utf8')
  const root = read('index.html')
  assert.ok(root.includes('src="/__ss_base__/choose-language.js"'))
  assert.ok(read('choose-language.js').includes('/getting-started/first-item'))
  for (const locale of ['en-US', 'de-DE']) {
    const path = locale + '/getting-started/first-item'
    const target = '/__ss_base__/' + path
    const redirect = read(locale + '/index.html')
    assert.ok(redirect.includes(`url=${target}"`))
    assert.ok(redirect.includes(`href="${target}"`))
    assert.doesNotMatch(redirect, /<script/i)
    assert.ok(root.includes(`href="${target}"`))
    assert.ok(read(path + '/index.html').includes('<h1'))
    assert.ok(read(path + '.md').length > 0)
    for (const file of ['llms.txt', 'llms-full.txt']) {
      const content = read(file)
      assert.ok(content.includes(path))
      assert.ok(!content.includes('/' + locale + '.md'))
      assert.doesNotMatch(content, /^Source: https?:\/\/[^\s]+\/(?:en-US|de-DE)\/?$/m)
    }
  }
})

test('all folder redirects retain the base path and point to a generated page', () => {
  const root = import.meta.dirname + '/../.output/public'
  const pages = new Map<string, string>()
  for (const file of globSync('**/index.html', { cwd: root })) {
    const html = readFileSync(root + '/' + file, 'utf8')
    pages.set('/__ss_base__/' + file.replace(/\/?index.html$/, ''), html)
    for (const [, path] of html.matchAll(/(?:location\.replace\("|url=)(\/[^"]*)/g)) {
      assert.ok(path?.startsWith('/__ss_base__/'), file)
      assert.ok(
        readFileSync(root + path.slice('/__ss_base__'.length) + '/index.html', 'utf8').includes('<h1'),
      )
    }
    assert.doesNotMatch(
      html,
      /<script[^>]+src="(?:https?:)?\/\/|googletagmanager|plausible\.io|statsmith/i,
      file,
    )
  }
  assert.deepEqual(brokenLinks(pages), [])
})

test('links distinguish missing pages from missing anchors', () => {
  const pages = new Map([
    ['/guide', '<a href="/gone">A</a><a href="/ref#lost">B</a><a href="/ref#ok">C</a>'],
    ['/ref', '<h2 id="ok">Ref</h2>'],
  ])
  assert.deepEqual(brokenLinks(pages), ['/guide -> /gone', '/guide -> /ref#lost'])
})
