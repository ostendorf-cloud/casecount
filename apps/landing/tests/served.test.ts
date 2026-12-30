// SPDX-License-Identifier: Elastic-2.0

import assert from 'node:assert/strict'
import { spawn } from 'node:child_process'
import { once } from 'node:events'
import { createServer } from 'node:net'
import { test } from 'node:test'
import { setTimeout as delay } from 'node:timers/promises'

import { chromium, expect } from '@playwright/test'
import { AxeBuilder } from '@axe-core/playwright'

const operator = [
  'operator_name=Demo Crew',
  'operator_city=Example',
  'operator_street=Sample 4',
  'operator_postal_code=12345',
  'operator_email=crew@example.org',
]
for (const settings of [
  [],
  operator,
  [...operator, 'privacy_self_hosting=yes', 'privacy_cloudflare=on', 'privacy_hetzner_mail=1'],
]) {
  test('startup with ' + settings.length + ' settings', async (t) => {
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
      '../../build/landing/static-server.yaml',
      '--listen',
      host,
      '--public-url',
      site,
      ...settings.flatMap((s) => ['--var', s]),
      '.output/public',
    ])
    t.after(() => {
      server.kill()
    })
    const origin = 'http://' + host
    for (let i = 0; i < 100; i++) {
      if ((await fetch(origin + '/healthz').catch(() => undefined))?.ok) break
      await delay(100)
    }
    assert.equal((await fetch(origin + '/healthz')).status, 200)
    assert.equal((await fetch(site + '/unknown')).status, 404)
    for (const locale of ['de-DE', 'en-US']) {
      for (const path of ['', 'privacy/', 'imprint/']) {
        const res = await fetch(site + '/' + locale + '/' + path)
        assert.equal(res.status, 200)
        const policy = res.headers.get('content-security-policy')!
        assert.match(policy, /script-src 'self'/)
        assert.doesNotMatch(policy, /unsafe-inline|unsafe-eval/)
        const html = await res.text()
        assert.doesNotMatch(html, /__ss_/)
        assert.ok(html.includes('href="' + site + '/' + locale + '/' + path + '"'))
        if (path) assert.equal(html.includes('Demo Crew'), settings.length > 0)
        if (path === 'privacy/')
          for (const name of ['Cloudflare', 'Hetzner'])
            assert.equal(html.includes(name), settings.length > operator.length)
      }
    }
    if (settings.length > operator.length) return
    const browser = await chromium.launch()
    t.after(() => browser.close())
    const errors: string[] = []
    for (const [width, locale, colorScheme, preferences] of [
      [390, 'de-DE', 'dark', ['fr', 'de-AT', 'en']],
      [1280, 'en-US', 'light', ['en-US']],
      [1920, 'de-DE', 'light', ['de-DE']],
      [2560, 'en-US', 'dark', ['fr']],
    ] as const) {
      const context = await browser.newContext({
        locale,
        colorScheme,
        viewport: { width, height: width === 390 ? 844 : Math.round(width * 0.65) },
      })
      const page = await context.newPage()
      page.setDefaultTimeout(5000)
      page.on('pageerror', (err) => errors.push(err.message))
      page.on('console', (msg) => {
        if (msg.type() === 'error') errors.push(msg.text())
      })
      await page.route('**/*', (route) => {
        if (new URL(route.request().url()).origin === origin) return route.continue()
        errors.push(route.request().url())
        return route.abort()
      })
      const de = locale === 'de-DE'
      if (!settings.length) {
        for (const legal of ['imprint', 'privacy']) {
          await page.goto(site + '/' + locale + '/' + legal + '/')
          await expect(page.getByText(de ? /unvollständig/ : /incomplete/)).toBeVisible()
        }
        await context.close()
        continue
      }
      await page.addInitScript(
        (languages) => Object.defineProperty(navigator, 'languages', { value: languages }),
        preferences,
      )
      await page.goto(site + '/')
      await page.waitForURL(site + '/' + locale + '/')

      await page.waitForLoadState('networkidle')
      assert.equal(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth), true)
      assert.ok(await page.getByRole('img').evaluate((el) => (el as HTMLImageElement).naturalWidth > 0))
      assert.deepEqual(
        (await new AxeBuilder({ page }).analyze()).violations.map((v) => v.id),
        [],
      )
      if (process.env.LANDING_PICTURES)
        await page.screenshot({
          path: process.env.LANDING_PICTURES + '/' + locale + '-' + width + '-' + colorScheme + '.png',
          fullPage: true,
        })
      await page.keyboard.press('Tab')
      await expect(page.getByRole('link', { name: de ? 'Zum Inhalt' : 'Skip to content' })).toBeFocused()
      await page.getByRole('button', { name: de ? 'Darstellung' : 'Theme' }).press('Enter')
      await page.getByRole('menuitemradio', { name: de ? 'Hell' : 'Dark' }).click()
      await expect(page.locator('html')).toHaveClass(de ? /light/ : /dark/)
      for (const legal of ['imprint', 'privacy']) {
        await page.locator('footer a[href$="/' + legal + '/"]').click()
        await expect(page.getByText('Demo Crew', { exact: false }).first()).toBeVisible()
      }
      await page.waitForLoadState('networkidle')
      await page.getByRole('button', { name: de ? 'Sprache' : 'Language' }).click()
      await page.getByRole('menuitemradio', { name: de ? 'English' : 'Deutsch' }).click()
      await page.waitForURL(site + '/' + (de ? 'en-US' : 'de-DE') + '/privacy**')
      await expect(page.getByRole('heading', { level: 1 })).toHaveText(de ? 'Privacy policy' : 'Datenschutz')
      const storage = page.locator('#local-storage')
      await expect(storage).toContainText(
        de ? 'browser language preferences' : 'Spracheinstellungen des Browsers',
      )
      assert.equal(await page.evaluate(() => localStorage.getItem('ui-locale')), de ? 'en-US' : 'de-DE')
      await page.goto(site + '/')
      await page.waitForURL(site + '/' + locale + '/')
      await expect(page.locator('html')).toHaveAttribute('lang', locale)
      await context.close()
    }
    assert.deepEqual(errors, [])
  })
}
