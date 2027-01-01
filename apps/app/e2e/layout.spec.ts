// SPDX-License-Identifier: Elastic-2.0
import { test, expect, type Page } from '@playwright/test'
import { checkLayout, checkLayoutCoverage } from '@ostendorf-cloud/ui/scripts/layout.mjs'
import { warehouseFixture } from './fixture'
import en from '../i18n/locales/en-US.json' with { type: 'json' }
import de from '../i18n/locales/de-DE.json' with { type: 'json' }
import { join } from 'node:path'
import { randomUUID } from 'node:crypto'

type Theme = 'light' | 'dark'
const widths = [390, 1280, 1440, 1920, 2560]
const tabs = ['members', 'invitations'] as const
const exception = { 'index.vue': 'The root redirects to localized equipment before it can be measured.' }

function coverage(paths: string[], routes: Record<string, string>, exceptions = exception) {
  checkLayoutCoverage('app/pages', paths, { routes, exceptions })
}
function checkTabs(measured: string[], available: string[]) {
  expect([...measured].sort()).toEqual([...available].sort())
}

test('coverage rejects missing pages, tabs and unexplained exceptions', () => {
  const routes = { 'settings.vue': '/de-DE/settings' }
  const paths = ['/equipment', '/equipment/[id]', '/jobs', '/jobs/[id]', '/account', '/sign-in', '/join']
  expect(() => coverage(paths, routes)).toThrow('Missing measured page /de-DE/settings')
  paths.push('/de-DE/settings')
  expect(() => coverage(paths, routes, { 'index.vue': ' ' })).toThrow('Missing layout exception reason')
  coverage(paths, routes)
  expect(() => checkTabs(['members'], [...tabs])).toThrow()
})

async function capture(page: Page, dir: string, label: string, width: number, theme: Theme) {
  const name = label + '-' + width + '-' + theme + '.png'
  if (!/^[a-zA-Z0-9-]+\.png$/.test(name)) throw new Error('Invalid picture name')
  const height = await page.evaluate(() => document.documentElement.scrollHeight)
  await page.screenshot({
    path: join(dir, name),
    clip: { x: 0, y: 0, width, height },
    fullPage: true,
    animations: 'disabled',
  })
}

async function geometry(page: Page, kind: 'full' | 'settings' | 'standalone') {
  return page.evaluate((kind) => {
    const main = document.querySelector('main')!
    const frame =
      kind === 'standalone'
        ? main.firstElementChild
        : main.querySelector('[data-layout-frame="' + kind + '"]')
    if (!frame) return 'missing frame'
    const bounds = frame.getBoundingClientRect()
    const room = main.getBoundingClientRect()
    const style = getComputedStyle(main)
    const available = room.width - parseFloat(style.paddingLeft) - parseFloat(style.paddingRight)
    if (
      Math.abs(bounds.width - Math.min(available, kind === 'settings' ? 880 : 1280)) > 1 ||
      Math.abs(bounds.left + bounds.right - room.left - room.right) > 1
    )
      return 'frame width or centering'
    if (document.documentElement.scrollWidth > innerWidth || frame.scrollWidth > frame.clientWidth + 1)
      return 'overflow'
    for (const el of main.querySelectorAll<HTMLElement>(
      '.item, [data-layout-settings-row], .quote-columns, .moves, article, form, button, label',
    )) {
      if (!el.getClientRects().length) continue
      if (el.scrollWidth > el.clientWidth + 1 && el.clientWidth) return el.tagName + ' clipped'
      if (
        innerWidth >= 1280 &&
        el.matches('.item,.quote-columns') &&
        getComputedStyle(el).gridTemplateColumns.split(' ').length < 2
      )
        return 'collapsed columns'
    }
    return ''
  }, kind)
}

async function measure(
  page: Page,
  url: string,
  label: string,
  kind: Parameters<typeof geometry>[1],
  ready: () => Promise<void>,
  review?: string,
) {
  const failures: string[] = []
  let currentTheme: Theme = 'light'
  const directory = test.info().outputPath('pictures')
  const failed = async (width: number, theme: Theme, issue: string) => {
    failures.push(label + ' ' + width + ' ' + theme + ' ' + issue)
    await capture(page, directory, label, width, theme)
  }
  const prepare = async (theme: Theme) => {
    await expect(page.locator('html')).toHaveClass(new RegExp('\\b' + theme + '\\b'))
    await expect(page).toHaveURL(url)
    await ready()
    await page.evaluate(() => document.fonts.ready.then(() => true))
  }
  const resize = async (width: number) => {
    await page.setViewportSize({ width, height: 900 })
    await page.evaluate(
      () =>
        new Promise<void>((resolve) => requestAnimationFrame(() => requestAnimationFrame(() => resolve()))),
    )
  }
  try {
    await checkLayout(page, [url], async (_, __, theme) => {
      currentTheme = theme
      try {
        await prepare(theme)
      } catch {
        await failed(390, theme, 'readiness')
        return
      }
      for (const width of widths) {
        await resize(width)
        const issue = await geometry(page, kind)
        if (issue) await failed(width, theme, issue)
        if (review && width !== 1280) await capture(page, review, label, width, theme)
      }
      await resize(390)
    })
  } catch (error) {
    const messages = String(error).split('\n')
    const visited = new Set<string>()
    for (const message of messages) {
      const match = message.match(/ (\d+)px (light|dark) (.*)/)
      if (!match) {
        await resize(390)
        await page.emulateMedia({ colorScheme: currentTheme })
        await failed(390, currentTheme, 'navigation or measurement failed')
        break
      }
      const width = Number(match[1]),
        theme = match[2] as Theme
      failures.push(label + ' ' + width + ' ' + theme + ' ' + match[3])
      if (visited.has(width + theme)) continue
      visited.add(width + theme)
      await page.emulateMedia({ colorScheme: theme })
      await resize(width)
      await page.goto(url).catch(() => {})
      await prepare(theme).catch(() => {})
      await capture(page, directory, label, width, theme)
    }
  }
  return failures
}

test('failure pictures show the failing theme and width without route data', async ({ page }) => {
  const url = 'https://example.org/test?private=value'
  await page.route(url, (r) =>
    r.fulfill({
      contentType: 'text/html',
      body: '<style>body{margin:0}div{width:200vw} @media(prefers-color-scheme:dark){body{background:black;color:white}}</style><main><div>Example</div></main><script>document.documentElement.className=matchMedia("(prefers-color-scheme: dark)").matches?"dark":"light"</script>',
    }),
  )
  const failures = await measure(page, url, 'en-US-owner-test', 'full', async () => {
    if ((await page.locator('html').getAttribute('class')) === 'dark') throw new Error('not ready')
  })
  expect(failures).toContain('en-US-owner-test 390 dark readiness')
  expect(failures).toContain('en-US-owner-test 1440 light missing frame')
  const { readdir, readFile, rm } = await import('node:fs/promises')
  const folder = test.info().outputPath('pictures')
  const names = await readdir(folder)
  expect(names).toContain('en-US-owner-test-390-dark.png')
  expect(names.every((n) => /^en-US-owner-test-\d+-(light|dark)\.png$/.test(n))).toBe(true)
  expect((await readFile(join(folder, 'en-US-owner-test-1440-light.png'))).readUInt32BE(16)).toBe(1440)
  for (const [file, expected] of [
    ['390-dark', 0],
    ['1440-light', 255],
  ] as const) {
    const data = await readFile(join(folder, 'en-US-owner-test-' + file + '.png'))
    const sample = await page.evaluate(async (encoded) => {
      const image = new Image()
      image.src = 'data:image/png;base64,' + encoded
      await image.decode()
      const canvas = document.createElement('canvas')
      const context = canvas.getContext('2d')!
      context.drawImage(image, 0, 0)
      return context.getImageData(120, 80, 1, 1).data[0]
    }, data.toString('base64'))
    expect(sample).toBe(expected)
  }
  await rm(folder, { recursive: true })
})

test('localized pages and all permitted settings tabs', async ({ page, browser }) => {
  const { base, url, write, line, day } = await warehouseFixture(page)
  const mixer = await line('Stage mixer', 1, true)
  const parent = (await line('Rack', 1)).picks[0]!
  await write('/containers', { unit_id: parent, kind: 'case' })
  const expected = []
  for (const root of [...mixer.picks, parent]) {
    const { items } = await (await page.request.get(url + '/positions?root=' + root)).json()
    expected.push({ id: root, version: items[0].version })
  }
  await write('/movements', {
    client_id: randomUUID(),
    action: 'pack',
    units: mixer.picks,
    container_id: parent,
    expected,
  })
  const { id, review } = await write('/jobs', {
    name: 'Festival',
    first_day: day,
    last_day: day,
    state: 'draft',
    lines: [mixer],
  })
  await write('/jobs/' + id, { plan: { ...review.plan, state: 'confirmed' } }, 'PATCH')
  const job = '/jobs/' + id
  const product = '/equipment/' + mixer.product_id
  await page.goto(base + '/en-US' + job)
  await page.getByText(en.quote, { exact: true }).click()
  await page.getByRole('combobox', { name: en.customer, exact: true }).selectOption({ label: 'Demo' })
  await page.getByRole('button', { name: en.prepare, exact: true }).click()
  const vat = page.getByRole('combobox', { name: en.vatRate, exact: true })
  await vat.selectOption('1900')
  await page.getByRole('button', { name: en.sendQuote, exact: true }).click()
  await page.getByRole('button', { name: en.retryQuote, exact: true }).click()
  await expect(page.getByRole('link', { name: en.reviewQuote })).toBeVisible()

  const signedOut = await browser.newPage()
  const crew = await browser.newPage()
  const returning = await browser.newPage()
  for (const actor of [signedOut, crew, returning]) actor.setDefaultTimeout(5000)
  for (const [name, guest] of [
    ['lighting', crew],
    ['sound', returning],
  ] as const) {
    await page.request.post(base + '/fixture/' + name)
    await guest.goto(base + '/en-US/sign-in')
    async function invite() {
      const invitation = await write('/invitations', { email: name + '@example.org', role: 'read_only' })
      // Consume the proof in memory before visiting any measured URL.
      await guest.evaluate(async (proof) => {
        const result = await fetch('/v1/invitation/start', {
          method: 'POST',
          headers: { 'Content-Type': 'application/json' },
          body: JSON.stringify({ proof }),
        })
        if (!result.ok) throw new Error('Invitation failed')
        location.assign((await result.json()).url)
      }, new URL(invitation.url).hash.slice(1))
    }
    await invite()
    await guest.getByRole('heading', { name: en.equipment, exact: true }).waitFor()
    if (guest === returning) {
      await guest.goto(base + '/en-US/settings')
      await guest.getByRole('button', { name: en.leave }).click()
      await guest.getByRole('button', { name: en.apply }).click()
      await guest.getByText(en.noAccess).waitFor()
      await invite()
      await expect(guest).toHaveURL(base + '/en-US/join?confirm=1')
    }
  }
  await write('/invitations', { email: 'stage@example.org', role: 'warehouse' })
  const failures: string[] = []
  for (const [locale, t] of [
    ['en-US', en],
    ['de-DE', de],
  ] as const) {
    const prefix = '/' + locale
    await page.evaluate((l) => localStorage.setItem('language', l), locale)
    await page.goto(base + '/')
    await expect(page).toHaveURL(base + prefix + '/equipment')
    const routes = {
      'equipment/index.vue': prefix + '/equipment',
      'equipment/[id].vue': prefix + product,
      'jobs/index.vue': prefix + '/jobs',
      'jobs/[id].vue': prefix + job,
      'account.vue': prefix + '/account',
      'settings.vue': prefix + '/settings',
      'sign-in.vue': prefix + '/sign-in',
      'join.vue': prefix + '/join',
    }
    const measured: string[] = []
    const measuredTabs: string[] = []
    const visit = async (p: Page, label: string, path: string, ready: () => Promise<void>) => {
      measured.push(prefix + path)
      const kind =
        path.startsWith('/settings') || path === '/account'
          ? 'settings'
          : path === '/sign-in'
            ? 'standalone'
            : 'full'
      failures.push(
        ...(await measure(
          p,
          base + prefix + path,
          locale + '-' + label,
          kind,
          ready,
          locale === 'en-US' ? process.env.CASECOUNT_LAYOUT_PICTURES : undefined,
        )),
      )
    }
    await visit(signedOut, 'signed-out-sign-in', '/sign-in', () =>
      signedOut.getByRole('button', { name: /Crew ID/ }).waitFor(),
    )
    await visit(page, 'owner-equipment', '/equipment', () =>
      page.getByRole('link', { name: 'Stage mixer' }).waitFor(),
    )
    await visit(page, 'owner-equipment-detail', product, async () => {
      await page.getByText(t.whereabouts, { exact: true }).first().click()
      await page.locator('.moves').first().waitFor()
      await page.locator('article ol li').first().waitFor()
    })
    await visit(page, 'owner-jobs', '/jobs', () => page.getByRole('link', { name: 'Festival' }).waitFor())
    await visit(page, 'owner-job-detail', job, async () => {
      await page.getByText(t.quote, { exact: true }).click()
      await page.getByRole('link', { name: t.reviewQuote }).waitFor()
      await page.getByText(t.handover, { exact: true }).click()
      await page.locator('.moves').waitFor()
      await expect(page.getByText(t.packing, { exact: true })).toBeVisible()
    })
    await visit(page, 'owner-account', '/account', async () => {
      await page.getByText('crew@example.org', { exact: true }).waitFor()
      await expect(page.getByText(t.accountDescription, { exact: true })).toBeVisible()
    })
    for (const tab of tabs) {
      await visit(page, 'owner-settings-' + tab, '/settings?tab=' + tab, async () => {
        const links = page.locator('[data-layout-settings-tabs] a')
        await expect(links.first()).toBeVisible()
        await expect(page.getByText(t.settingsDescription, { exact: true })).toBeVisible()
        await expect(page.locator('[data-layout-settings-tabs] [aria-current]')).toHaveText(t[tab])
        await page
          .getByText(tab === 'members' ? 'lighting@example.org' : 'stage@example.org', { exact: false })
          .first()
          .waitFor()
      })
      measuredTabs.push(tab)
    }
    checkTabs(
      measuredTabs,
      await page
        .locator('[data-layout-settings-tabs] a')
        .evaluateAll((links) =>
          links.map((a) => new URL((a as HTMLAnchorElement).href).searchParams.get('tab')!),
        ),
    )
    await visit(crew, 'crew-settings', '/settings', async () => {
      await crew.getByRole('button', { name: t.leave }).waitFor()
      await expect(crew.locator('[data-layout-settings-tabs]')).toHaveCount(0)
      await expect(crew.getByText(t.settingsDescription, { exact: true })).toBeVisible()
    })
    await visit(returning, 'returning-join', '/join?confirm=1', () =>
      returning.getByRole('button', { name: t.accept }).waitFor(),
    )
    coverage(measured, routes)
  }
  expect(failures).toEqual([])
})
