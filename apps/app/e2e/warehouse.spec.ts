// SPDX-License-Identifier: Elastic-2.0
import { expect, test, type Page } from '@playwright/test'
import AxeBuilder from '@axe-core/playwright'
import { warehouseFixture } from './fixture'
async function capture(page: Page, locale: string, name: string) {
  const initial = page.viewportSize()
  if (!process.env.CASECOUNT_PICTURES) return
  for (const width of [390, 1280, 1920, 2560]) {
    await page.setViewportSize({ width, height: 1000 })
    await page.screenshot({
      path: process.env.CASECOUNT_PICTURES + '/' + locale + '-' + name + '-' + width + '.png',
      fullPage: true,
    })
  }
  if (initial) await page.setViewportSize(initial)
}
test.use({ timezoneId: 'America/New_York' })
test('warehouse through the real API', async ({ page }) => {
  const base = process.env.CASECOUNT_TEST_URL!
  const button = (name: string) => page.getByRole('button', { name, exact: true })
  const link = (name: string) => page.getByRole('link', { name, exact: true })
  const check = async () => {
    const issues = (await new AxeBuilder({ page }).analyze()).violations
    expect(issues.map((v) => [v.id, v.nodes.map((n) => n.target)])).toEqual([])
    expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true)
  }
  page.on('pageerror', (err) => console.error(err.message))
  await page.setViewportSize({ width: 360, height: 800 })
  await page.goto(base + '/en-US/sign-in')
  await expect(button('Sign in with Crew ID')).toBeVisible()
  await check()
  await button('Sign in with Crew ID').click()
  await expect(button('Add equipment')).toBeVisible()
  await expect(page.getByText(/No equipment found/)).toBeVisible()
  await check()
  const create = async (name: string, tracking: string) => {
    await button('Add equipment').click()
    await page.getByLabel('Name', { exact: true }).fill(name)
    await page.getByLabel('Tracking').first().selectOption(tracking)
    await button('Save').click()
    await expect(page.getByRole('heading', { name, exact: true })).toBeVisible()
  }
  await create('Mixer', 'unit')
  await page.getByLabel('Quantity').fill('3')
  await button('Add units').click()
  const unit = page.getByRole('article').first()
  await expect(unit).toBeVisible()
  const mixer = page.url()
  await link('Jobs').click()
  await page.getByLabel('Name', { exact: true }).fill('Soundcheck')
  await button('Create draft').click()
  await page.getByText('Add to packing list', { exact: true }).click()
  await button('Mixer').click()
  await page.getByText('Choose units').click()
  const pick = page.getByRole('checkbox', { name: /Unit 1/ })
  await pick.click()
  const selected = page.locator('article span').filter({ hasText: /Unit 1/ })
  await expect(selected).toBeVisible()
  await page.route(
    '**/jobs/*/preview',
    (r) =>
      r.fulfill({
        status: 500,
        contentType: 'application/problem+json',
        json: { status: 500, code: 'internal_error', detail: 'Unavailable' },
      }),
    { times: 1 },
  )
  await pick.click()
  await expect(page.getByRole('alert')).toBeVisible()
  await expect(selected).toBeHidden()
  await expect(page.getByText(/^Free /)).toBeHidden()
  await expect(button('Print packing list')).toBeDisabled()
  await page.emulateMedia({ media: 'print' })
  await expect(page.getByRole('article')).toBeHidden()
  await page.emulateMedia({ media: 'screen' })
  await button('Save').click()
  await expect(button('Print packing list')).toBeEnabled()
  await page.goto(mixer)
  await unit.getByRole('button', { name: 'Edit' }).click()
  await page.getByLabel('Condition').selectOption('defective')
  await button('Save').click()
  await expect(unit.getByText('Defective')).toBeVisible()
  await check()
  await link('Equipment').click()
  await create('Cable', 'count')
  const delta = page.getByLabel('Change in quantity')
  await delta.fill('12')
  await page.route(
    '**/stock-changes',
    (r) =>
      r.request().method() === 'POST'
        ? r.fulfill({
            status: 409,
            contentType: 'application/problem+json',
            json: { code: 'insufficient_stock', status: 409, detail: 'Insufficient stock' },
          })
        : r.continue(),
    { times: 1 },
  )
  await button('Record change').click()
  await expect(page.getByText(/negative/)).toBeVisible()
  await expect(delta).toHaveValue('12')
  await button('Record change').click()
  await expect(page.getByText(/\+12/)).toBeVisible()
  await check()
  await link('Equipment').click()
  await page.getByRole('searchbox').fill('Mix')
  await button('Search equipment').click()
  await expect(link('Cable')).toHaveCount(0)
  await page.reload()
  await expect(link('Mixer')).toBeVisible()
  await expect(page.getByText('3', { exact: true })).toBeVisible()
  await expect(page.getByText('2', { exact: true })).toBeVisible()
  await link('Mixer').focus()
  await page.keyboard.press('Enter')
  await expect(page.getByRole('heading', { name: 'Mixer' })).toBeFocused()
  await link('Equipment').focus()
  await page.keyboard.press('Enter')
  await expect(page.getByRole('heading', { name: 'Equipment' })).toBeFocused()
  await page.goBack()
  await expect(page.getByRole('heading', { name: 'Mixer' })).toBeFocused()
  await page.goBack()
  await expect(page.getByRole('searchbox')).toHaveValue('Mix')
  const search = page.getByRole('searchbox')
  const tracking = page.getByLabel('Tracking')
  const archived = page.getByRole('checkbox')
  await page.goBack()
  await expect(search).toHaveValue('')
  await tracking.selectOption('count')
  await expect(page).toHaveURL(/tracking=count/)
  await expect(link('Mixer')).toHaveCount(0)
  await expect(link('Cable')).toBeVisible()
  await search.fill('Cable')
  await archived.check()
  await expect(page).toHaveURL(/archived=true/)
  await expect(page).toHaveURL(/q=Cable/)
  await page.goBack()
  await expect(archived).not.toBeChecked()
  await expect(search).toHaveValue('')
  await page.goBack()
  await expect(tracking).toHaveValue('')
  await page.goForward()
  await expect(tracking).toHaveValue('count')
  await page.goForward()
  await expect(search).toHaveValue('Cable')
  await expect(archived).toBeChecked()
  await page.goto(base + '/de-DE/equipment')
  await expect(link('Cable')).toBeVisible()
  await expect(page.getByText('12', { exact: true })).toHaveCount(2)
  await page.route('**/products*', (r) =>
    r.fulfill({
      status: 500,
      contentType: 'application/problem+json',
      json: { status: 500, code: 'internal_error', detail: 'Unavailable' },
    }),
  )
  await page.reload()
  await expect(page.getByRole('alert')).toBeVisible()
})

for (const locale of ['en-US', 'de-DE'] as const) {
  test('pack and print ' + locale, async ({ page }) => {
    await page.clock.setFixedTime(new Date('2025-01-16T01:00:00Z'))
    const labels = (await import('../i18n/locales/' + locale + '.json', { with: { type: 'json' } })).default
    const base = process.env.CASECOUNT_TEST_URL!
    const button = (key: string) => page.getByRole('button', { name: labels[key], exact: true })
    const label = (key: string) => page.getByLabel(labels[key], { exact: true })
    const check = async () => {
      const issues = (await new AxeBuilder({ page }).analyze()).violations
      expect(issues.map((v) => [v.id, v.nodes.map((n) => n.target)])).toEqual([])
      expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true)
    }
    await page.setViewportSize({ width: 360, height: 800 })
    await page.goto(base + '/' + locale + '/sign-in')
    await page.getByRole('button', { name: /Crew ID/ }).click()
    const product = 'Cable ' + locale
    await button('add').click()
    await label('name').fill(product)
    await label('rentable').check()
    await label('dayRate').fill('125')
    await page.getByLabel(labels.tracking).first().selectOption('count')
    await button('save').click()
    await label('delta').fill('12')
    await button('change').click()
    await expect(page.getByText(/\+12/)).toBeVisible()
    await capture(page, locale, 'stock')
    await page.getByRole('link', { name: labels.jobs, exact: true }).click()
    await expect(button('newJob')).toBeVisible()
    await expect(label('firstDay')).toHaveValue('2025-01-15')
    await check()
    const name = 'Tour ' + locale
    await label('name').fill(name)
    await button('newJob').click()
    await page.getByText(labels.addLine, { exact: true }).click()
    await page.getByRole('button', { name: product, exact: true }).click()
    await label('quantity').fill('15')
    await label('place').fill('Hall A')
    await page.route(
      '**/jobs/*',
      (r) =>
        r.request().method() === 'PATCH'
          ? r.fulfill({ status: 500, json: { code: 'internal_error' } })
          : r.continue(),
      { times: 1 },
    )
    await button('save').click()
    await expect(page.getByRole('alert')).toBeVisible()
    await expect(label('place')).toHaveValue('Hall A')
    let firstWarning = true
    await page.route(
      '**/jobs/*',
      async (r) => {
        const response = await r.fetch()
        const json = await response.json()
        const continuation = structuredClone(json.review)
        continuation.availability[0].issues[0].jobs = [
          {
            name: 'Opening',
            id: crypto.randomUUID(),
            state: 'confirmed',
            first_day: '2025-01-15',
            last_day: '2025-01-15',
          },
        ]
        await page.route('**/preview?cursor=*', (route) => route.fulfill({ json: continuation }), {
          times: 1,
        })
        if (firstWarning) {
          json.review.digest = '0'.repeat(64)
          firstWarning = false
        }
        json.review.availability[0].next_cursor = 'another'
        await r.fulfill({ response, json })
      },
      { times: 2 },
    )
    await button('confirm').click()
    await expect(button('proceed')).toBeDisabled()
    await button('next').click()
    await expect(button('proceed')).toHaveCount(0)
    await expect(page.getByRole('alert')).toHaveText(labels.conflictsChanged)
    await expect(label('quantity')).toHaveValue('15')
    await expect(label('place')).toHaveValue('Hall A')
    await button('reviewAgain').click()
    await expect(page.getByText(labels.shortage.replace('{n}', '3'), { exact: true })).toBeVisible()
    await expect(button('proceed')).toHaveCount(0)
    const retry = page.waitForRequest((request) => request.method() === 'PATCH')
    await button('confirm').click()
    expect(Object.keys((await retry).postDataJSON())).toEqual(['plan'])
    await expect(button('proceed')).toBeDisabled()
    await button('next').click()
    await expect(page.getByRole('link', { name: /Opening/ })).toBeVisible()
    await expect(button('proceed')).toBeEnabled()
    await check()
    await button('proceed').click()
    await expect(page.getByText(labels.confirmed, { exact: true })).toBeVisible()
    await page.getByRole('checkbox').click()
    await button('save').click()
    await expect(page.getByText(labels.saved, { exact: true })).toBeVisible()
    await page.reload()
    await expect(page.getByRole('checkbox')).toBeChecked()
    await capture(page, locale, 'packing')
    await page.getByText(labels.quote, { exact: true }).click()
    await page.getByText(labels.localContact, { exact: true }).click()
    await label('customerName').fill('Demo')
    await button('saveCustomer').click()
    await label('chargeDays').fill('2')
    await button('prepare').click()
    await expect(page.getByText(new RegExp(labels.netTotal + '.*Demo'))).toBeVisible()
    await check()
    await capture(page, locale, 'quote')
    const picker = page.getByRole('combobox', { name: labels.customer, exact: true })
    await label('customerName').fill('Stage')
    await button('saveCustomer').click()
    await expect(picker.locator('option:checked')).toHaveText('Stage')
    await picker.selectOption({ label: 'Demo' })
    await page.getByRole('button', { name: labels.edit, exact: true }).last().click()
    await expect(label('customerName')).toHaveValue('Demo')
    await picker.selectOption({ label: 'Stage' })
    await expect(label('customerName')).toHaveValue('')
    await label('customerSearch').fill('Demo')
    await button('searchCustomers').click()
    await expect(picker.locator('option:checked')).toHaveText('Stage')
    await button('prepare').click()
    await expect(page.getByText(new RegExp(labels.netTotal + '.*Stage'))).toBeVisible()
    await page.reload()
    await expect(page.getByRole('checkbox')).toBeChecked()
    await page.emulateMedia({ media: 'print' })
    await expect(page.locator('aside')).toBeHidden()
    await expect(button('save')).toBeHidden()
    await expect(page.getByText(/☑/)).toBeVisible()
    await expect(page.getByText(/Hall A/).first()).toBeVisible()
    await page.emulateMedia({ media: 'screen' })
    const refresh = () =>
      page.evaluate(() => {
        document.dispatchEvent(new Event('visibilitychange'))
      })
    await label('place').fill('Unsaved edit')
    await page.route('**/jobs/*', (r) => r.fulfill({ status: 500, json: { code: 'internal_error' } }), {
      times: 1,
    })
    await refresh()
    await expect(button('retry')).toBeVisible()
    await expect(label('place')).toHaveValue('Unsaved edit')
    await button('retry').click()
    await expect(button('retry')).toBeHidden()
    await expect(label('place')).toHaveValue('Unsaved edit')

    await label('place').fill('Hall A')
    await page.route(
      '**/jobs/*',
      async (r) => {
        const response = await r.fetch()
        const json = await response.json()
        json.review.plan.place = 'New hall'
        await r.fulfill({ response, json })
      },
      { times: 1 },
    )
    await refresh()
    await expect(label('place')).toHaveValue('New hall')
    await page.emulateMedia({ media: 'print' })
    await expect(page.getByText(/New hall/)).toBeVisible()
    await page.emulateMedia({ media: 'screen' })
    const job = page.url()
    await page.getByRole('link', { name: labels.equipment, exact: true }).click()
    await page.getByRole('link', { name: product, exact: true }).click()
    await label('delta').fill('-1')
    await button('change').click()
    await expect(page.getByText(labels.impact)).toBeVisible()
    await expect(page.getByRole('link', { name: new RegExp(name) }).first()).toBeVisible()
    await page.goto(job)
    await button('cancelJob').click()
    await expect(button('reopen')).toBeVisible()
  })
}

for (const locale of ['en-US', 'de-DE'] as const) {
  test('team access ' + locale, async ({ page, context }) => {
    const base = process.env.CASECOUNT_TEST_URL!
    const labels = (await import('../i18n/locales/' + locale + '.json', { with: { type: 'json' } })).default
    const id = 'crew-' + locale.toLowerCase()
    const button = (key: string) => page.getByRole('button', { name: labels[key], exact: true })
    await page.goto(base + '/' + locale + '/sign-in')
    await page.getByRole('button', { name: /Crew ID/ }).click()
    await expect(button('add')).toBeVisible()
    await page.getByText(labels.locations, { exact: true }).click()
    await page.getByLabel(labels.locationName).fill('Team shelf ' + locale)
    await button('addLocation').click()
    await expect(page.getByText('Team shelf ' + locale, { exact: true })).toBeVisible()
    const menu = page.locator('aside [data-layout-control~="user-menu"]')
    await menu.focus()
    await page.keyboard.press('Enter')
    await page.getByRole('menuitem', { name: labels.settings }).click()
    await expect(page.locator('h1')).toBeFocused()
    await page.getByRole('link', { name: labels.invitations, exact: true }).click()
    await expect(page).toHaveURL(/tab=invitations/)
    await page.reload()
    await expect(page).toHaveURL(/tab=invitations/)
    await expect(page.getByText(labels.noInvites)).toBeVisible()
    await page.getByLabel(labels.email).fill(id + '@example.org')
    const response = page.waitForResponse(
      (r) => r.request().method() === 'POST' && r.url().endsWith('/invitations'),
    )
    await button('invite').click()
    await response
    await context.grantPermissions(['clipboard-read', 'clipboard-write'], { origin: base })
    await button('copy').click()
    await expect(page.getByText(labels.copied)).toBeVisible()
    const link = await page.evaluate(() => navigator.clipboard.readText())
    await page.evaluate(() => navigator.clipboard.writeText(''))
    await expect(button('revoke').first()).toBeVisible()
    await capture(page, locale, 'team')
    await page.goto('about:blank')
    await context.clearCookies()
    await page.request.post(base + '/fixture/' + id)
    try {
      await page.goto(link)
      for (const language of locale === 'de-DE' ? ['English', 'Deutsch'] : ['Deutsch', 'English']) {
        await expect(page.locator('main button')).toBeVisible()
        await page.getByRole('link', { name: language, exact: true }).click()
        await expect(page).toHaveURL(base + (language === 'Deutsch' ? '/de-DE' : '/en-US') + '/join')
      }
      await expect(button('accept')).toBeVisible()
      expect(Boolean(new URL(page.url()).hash)).toBe(false)
      expect(
        await page.evaluate(
          (fragment) => ({
            history: JSON.stringify(history.state).includes(fragment.slice(1)),
            links: Array.from(document.links).some((a) => a.href.includes(fragment.slice(1))),
            stored: JSON.stringify([localStorage, sessionStorage]).includes(fragment.slice(1)),
          }),
          new URL(link).hash,
        ),
      ).toEqual({ history: false, links: false, stored: false })
      await capture(page, locale, 'join')
      await button('accept').click()
      await expect(page.getByRole('heading', { name: labels.equipment, exact: true })).toBeVisible()
      await expect(button('add')).toHaveCount(0)
      await page.getByText(labels.locations, { exact: true }).click()
      await expect(page.getByText('Team shelf ' + locale, { exact: true })).toBeVisible()
      await expect(button('addLocation')).toHaveCount(0)
      await capture(page, locale, 'equipment')
      await page.goto(base + '/' + locale + '/jobs')
      await expect(page.getByRole('heading', { name: labels.jobs, exact: true })).toBeVisible()
      await expect(button('newJob')).toHaveCount(0)
      await capture(page, locale, 'jobs')
      const restricted: string[] = []
      page.on('request', (r) => {
        if (/\/(members|invitations)/.test(r.url())) restricted.push(r.method())
      })
      await page.goto(base + '/' + locale + '/settings?tab=invitations')
      await expect(button('leave')).toBeVisible()
      await expect(button('invite')).toHaveCount(0)
      expect(restricted).toEqual([])
      await button('leave').click()
      await button('cancel').click()
      await button('leave').click()
      await button('apply').click()
      await expect(page.getByText(labels.noAccess)).toBeVisible()
      await page.goto(base + '/' + locale + '/settings')
      await expect(page).toHaveURL(base + '/' + locale + '/account')
      await expect(button('deleteAccount')).toBeVisible()
      await capture(page, locale, 'account')
    } finally {
      await page.request.post(base + '/fixture/crew')
    }
  })
}

for (const locale of ['en-US', 'de-DE'] as const) {
  test(
    'restart account deletion after refusal ' + locale,
    { tag: '@deletion-' + locale },
    async ({ page }) => {
      const base = process.env.CASECOUNT_TEST_URL!
      const account = base + '/' + locale + '/account'
      const labels = (await import('../i18n/locales/' + locale + '.json', { with: { type: 'json' } })).default
      const button = (key: string) => page.getByRole('button', { name: labels[key], exact: true })
      await page.goto(base + '/' + locale + '/sign-in')
      await page.getByRole('button', { name: /Crew ID/ }).click()
      await expect(button('add')).toBeVisible()
      await page.goto(account)
      await page.route(
        '**/deletion/confirm',
        (r) =>
          r.fulfill({
            status: 409,
            contentType: 'application/problem+json',
            json: { status: 409, code: 'conflict', detail: 'conflict' },
          }),
        { times: 1 },
      )
      const requests: string[] = []
      page.on('request', (r) => {
        if (r.url().includes('/v1/account/deletion/'))
          requests.push(new URL(r.url()).pathname.split('/').pop()!)
      })
      for (const reason of ['failed', 'last_owner']) {
        requests.length = 0
        await button('deleteAccount').click()
        await button('reauth').click()
        await expect(page).toHaveURL(account + '?confirm=1')
        await expect(page.getByRole('dialog')).toBeVisible()
        expect(requests).toEqual(['start'])
        await button('apply').click()
        await expect(page.getByText(labels[reason], { exact: true })).toBeVisible()
        await expect(page).toHaveURL(account)
        await expect(button('deleteAccount')).toBeEnabled()

        expect(requests).toEqual(['start', 'confirm'])
      }
      await page.goto(account + '?confirm=1')
      await button('cancel').click()
      await expect(page).toHaveURL(account)
      await page.goto(account + '?confirm=1')
      await button('apply').click()
      await expect(page.getByText(labels.failed, { exact: true })).toBeVisible()
      await expect(page).toHaveURL(account)
      await expect(button('deleteAccount')).toBeEnabled()
    },
  )
}

for (const locale of ['en-US', 'de-DE'] as const) {
  test('return a case on a phone ' + locale, { tag: '@movement' }, async ({ page }) => {
    const labels = (await import('../i18n/locales/' + locale + '.json', { with: { type: 'json' } })).default
    const button = (key: string) => page.getByRole('button', { name: labels[key], exact: true })
    const label = (key: string) => page.getByLabel(labels[key], { exact: true })
    const pictures = async (name: string) => {
      if (!process.env.CASECOUNT_PICTURES || locale !== 'en-US') return
      for (const width of [390, 1280, 1920, 2560]) {
        await page.setViewportSize({ width, height: 900 })
        expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true)
        await page.screenshot({
          path: process.env.CASECOUNT_PICTURES + '/' + name + '-' + width + '.png',
          fullPage: true,
        })
      }
      await page.setViewportSize({ width: 390, height: 900 })
    }
    await page.setViewportSize({ width: 390, height: 900 })
    await page.goto(process.env.CASECOUNT_TEST_URL + '/' + locale + '/sign-in')
    await page.getByRole('button', { name: /Crew ID/ }).click()
    await page.getByText(labels.locations, { exact: true }).click()
    await label('locationName').fill('Studio ' + locale)
    await button('addLocation').click()
    await expect(page.getByText('Studio ' + locale, { exact: true })).toBeVisible()
    await pictures('locations')
    const product = 'Stage kit ' + locale
    await button('add').click()
    await label('name').fill(product)
    await button('save').click()
    await label('quantity').fill('2')
    await button('units').click()
    const details = page.locator('article details')
    await details.first().locator('summary').click()
    await button('makeCase').click()
    await expect(details.first().getByText(labels.case, { exact: true })).toBeVisible()
    await details.first().locator('summary').click()
    await details.last().locator('summary').click()
    await details.last().getByRole('combobox').first().selectOption('pack')
    const destination = details.last().getByRole('combobox').last()
    await destination.selectOption(
      (await destination
        .locator('option')
        .filter({ hasText: product })
        .first()
        .getAttribute('value')) as string,
    )
    await button('move_pack').click()
    await expect(details.last().locator('li')).toHaveCount(1)
    await pictures('contents')
    await page.getByRole('link', { name: '← ' + labels.back }).click()
    const reopen = page.getByRole('link', { name: product, exact: true })
    await expect(reopen).toBeVisible()
    let release!: () => void
    const gate = new Promise<void>((resolve) => {
      release = resolve
    })
    await page.route(
      '**/v1/me',
      async (route) => {
        await gate
        await route.continue()
      },
      { times: 1 },
    )
    const refreshingMembership = page.waitForRequest('**/v1/me')
    await reopen.click()
    await refreshingMembership
    try {
      await expect(page.getByRole('article')).toHaveCount(0)
    } finally {
      release()
    }
    await expect(page.getByRole('article').first()).toBeVisible()
    await details.last().locator('summary').click()
    await expect(details.last().locator('li')).toHaveCount(1)
    await page.getByRole('link', { name: labels.jobs, exact: true }).click()
    await label('name').fill('Festival ' + locale)
    await button('newJob').click()
    await page.getByText(labels.addLine, { exact: true }).click()
    await page.getByRole('button', { name: product, exact: true }).click()
    await button('confirm').click()
    await page.getByText(labels.handover, { exact: true }).click()
    const panel = page.locator('details').filter({ hasText: labels.handover })
    const choices = panel.locator('.choices input')
    await label('quantity').fill('2')
    await panel.locator('.choices label').filter({ hasText: product }).first().click()
    await expect(panel.getByText(labels.extra, { exact: true })).toBeVisible()
    await label('quantity').fill('1')
    await label('reviewMove').check()
    await expect(button('move_checkout')).toBeEnabled()
    await pictures('checkout')
    let sent = ''
    await page.route(
      '**/movements',
      async (route) => {
        sent = route.request().postDataJSON().client_id
        await route.fetch()
        await route.abort()
      },
      { times: 1 },
    )
    await button('move_checkout').click()
    await expect(panel.getByRole('alert')).toBeVisible()
    const retry = page.waitForRequest('**/movements')
    await button('move_checkout').click()
    expect((await retry).postDataJSON().client_id).toBe(sent)
    await expect(panel.getByText(labels.stillOut.replace('{n}', '2'))).toBeVisible()
    await panel.getByRole('combobox').first().selectOption('return')
    await choices.first().check()
    await panel.getByRole('combobox').last().selectOption('missing')
    await expect(button('move_return')).toBeEnabled()
    await pictures('return')
    await button('move_return').click()
    await expect(panel.getByText(labels.stillOut.replace('{n}', '1'))).toBeVisible()
    await panel.getByRole('combobox').first().selectOption('return')
    await choices.first().check()
    await label('note').fill('Local edit')
    const second = await page.context().newPage()
    await second.goto(page.url())
    await second.getByLabel(labels.note, { exact: true }).fill('Another crew')
    await second.getByRole('button', { name: labels.save, exact: true }).click()
    await expect(second.getByText(labels.saved, { exact: true })).toBeVisible()
    await second.close()
    await button('move_return').click()
    await expect(panel.getByText(labels.stale_move)).toBeVisible()
    await panel.getByRole('combobox').first().selectOption('return')
    await choices.first().check()
    await button('move_return').click()
    await expect(panel.getByText(labels.stillOut.replace('{n}', '0'))).toBeVisible()
    await expect(label('note')).toHaveValue('Local edit')
  })
}

test(
  'review only the selected case and refresh oversized contents on conflict',
  { tag: '@movement' },
  async ({ page }) => {
    await page.setViewportSize({ width: 390, height: 900 })
    await page.goto(process.env.CASECOUNT_TEST_URL + '/en-US/sign-in')
    await page.getByRole('button', { name: /Crew ID/ }).click()
    await page.getByRole('button', { name: 'Add equipment' }).click()
    await page.getByLabel('Name', { exact: true }).fill('Tour case')
    await page.getByRole('button', { name: 'Save', exact: true }).click()
    await page.getByLabel('Quantity', { exact: true }).fill('1')
    await page.getByRole('button', { name: 'Add units' }).click()
    const toggle = page.getByText('Location and history', { exact: true })
    let size = 1
    let requests = 0
    let root = ''
    await page.route('**/positions?*', async (route) => {
      const params = new URL(route.request().url()).searchParams
      root ||= params.get('root') || ''
      expect(root).toBeTruthy()
      expect(params.get('root')).toBe(root)
      requests++
      const id = (n: number) => (n ? '019b72cd-bdce-7541-8069-' + String(n).padStart(12, '0') : root)
      const start = Number(params.get('cursor')?.slice(-12) ?? -1) + 1
      const end = Math.min(size, start + Number(params.get('limit')))
      const items = Array.from({ length: end - start }, (_, i) => {
        const n = start + i
        return {
          id: id(n),
          name: 'Tour case',
          number: n + 1,
          kind: 'case',
          state: 'ready',
          version: '1:ready:case',
          destination: 'warehouse',
          parent_id: n ? id(n - 1) : undefined,
          parents: Array.from({ length: Math.min(n, 2) }, (_, j) => id(n - 1 - j)),
          more_parents: n > 2,
        }
      })
      await route.fulfill({ json: { items, next_cursor: end < size ? id(end - 1) : undefined } })
    })
    await toggle.click()
    await expect(page.getByText('Selected units including contents · 1', { exact: true })).toBeVisible()
    expect(requests).toBe(1)
    await page.getByRole('combobox').first().selectOption('service')
    await page.route('**/movements', async (route) => {
      size = 20000
      await route.fulfill({
        status: 409,
        contentType: 'application/problem+json',
        json: { status: 409, code: 'stale_move', detail: 'stale move' },
      })
    })
    await page.getByRole('button', { name: 'Send to service' }).click()
    await expect(page.getByText(/Equipment or job changed/)).toBeVisible()
    await expect(page.getByText(/Select up to 100 units/)).toBeVisible({ timeout: 10000 })
    await expect(page.getByRole('button', { name: 'Send to service' })).toBeDisabled()
    expect(requests).toBeLessThanOrEqual(12)
    await toggle.click()
    size = 1000
    await toggle.click()
    await expect(page.getByText('Selected units including contents · 1000', { exact: true })).toBeVisible({
      timeout: 10000,
    })
    await expect(page.getByText(/Tour case · Unit 1000/).last()).toBeVisible()
    expect((await page.locator('body').innerText()).length).toBeLessThan(100000)
  },
)

test(
  'check out 101 saved picks in two batches without changing the plan',
  { tag: '@movement' },
  async ({ page }) => {
    const { base, write, line, day } = await warehouseFixture(page)
    const lines = [await line('Stage lights', 100), await line('Lighting desk', 1)]
    const { id, review } = await write('/jobs', {
      name: 'Light show',
      first_day: day,
      last_day: day,
      state: 'draft',
      lines,
    })
    await write('/jobs/' + id, { plan: { ...review.plan, state: 'confirmed' } }, 'PATCH')
    await page.goto(base + '/en-US/jobs/' + id)
    await page.getByText('Equipment handover', { exact: true }).click()
    const panel = page.locator('details').filter({ hasText: 'Equipment handover' })
    for (const [batch, total] of [
      [100, 100],
      [1, 101],
    ] as const) {
      await expect(panel.locator('.choices input:checked')).toHaveCount(batch, { timeout: 10000 })
      await panel.getByRole('button', { name: 'Check out', exact: true }).click()
      await expect(panel.getByText('Outstanding units · ' + total, { exact: true })).toBeVisible({
        timeout: 10000,
      })
    }
  },
)

test('identify a newer parent case after ten older children', { tag: '@movement' }, async ({ page }) => {
  const { base, write, line, url } = await warehouseFixture(page)
  const children = await line('Microphones', 10)
  const parent = (await line('Microphone case', 1)).picks[0]!
  await write('/containers', { unit_id: parent, kind: 'case' })
  let number = 0
  const expected = []
  for (const root of [...children.picks, parent]) {
    const { items } = await (await page.request.get(url + '/positions?root=' + root)).json()
    if (root === parent) number = items[0].number
    expected.push({ id: root, version: items[0].version })
  }
  await write('/movements', {
    client_id: crypto.randomUUID(),
    action: 'pack',
    units: children.picks,
    container_id: parent,
    expected,
  })
  await page.goto(base + '/en-US/equipment/' + children.product_id)
  const details = page.locator('article details').first()
  await details.locator('summary').click()
  await expect(details.locator('p').filter({ hasText: 'Microphone case · Unit ' + number })).toBeVisible()
})

test('return a case with everything nested inside it', { tag: '@movement' }, async ({ page }) => {
  const { base, write, line, day, url } = await warehouseFixture(page)
  const cases = await line('Nested case', 5)
  for (const unit_id of cases.picks) await write('/containers', { unit_id, kind: 'case' })
  for (const [i, container_id] of cases.picks.slice(0, -1).entries()) {
    const unit = cases.picks[i + 1]!
    const expected = []
    for (const id of [unit, container_id]) {
      const { items } = await (await page.request.get(url + '/positions?root=' + id)).json()
      expected.push({ id, version: items.find((u: { id: string }) => u.id === id).version })
    }
    await write('/movements', {
      client_id: crypto.randomUUID(),
      action: 'pack',
      units: [unit],
      container_id,
      expected,
    })
  }
  const { id, review } = await write('/jobs', {
    name: 'Nested show',
    first_day: day,
    last_day: day,
    state: 'draft',
    lines: [cases],
  })
  await write('/jobs/' + id, { plan: { ...review.plan, state: 'confirmed' } }, 'PATCH')
  await page.goto(base + '/en-US/jobs/' + id)
  await page.getByText('Equipment handover', { exact: true }).click()
  const panel = page.locator('details').filter({ hasText: 'Equipment handover' })
  await panel.getByRole('button', { name: 'Check out', exact: true }).click()
  await expect(panel.getByText('Outstanding units · 5', { exact: true })).toBeVisible()
  await panel.getByRole('combobox').first().selectOption('return')
  await panel
    .getByRole('checkbox', { name: /Nested case · Unit/ })
    .first()
    .check()
  await expect(panel.getByText('Selected units including contents · 5', { exact: true })).toBeVisible()
  await panel.getByRole('button', { name: 'Check in', exact: true }).click()
  await expect(panel.getByText('Outstanding units · 0', { exact: true })).toBeVisible()
})

for (const locale of ['en-US', 'de-DE']) {
  test('review a saved draft ' + locale, { tag: '@quote' }, async ({ page }) => {
    const labels = (await import('../i18n/locales/' + locale + '.json', { with: { type: 'json' } })).default
    const base = process.env.CASECOUNT_TEST_URL!
    const button = (key: string) => page.getByRole('button', { name: labels[key], exact: true })
    const field = (key: string) => page.getByLabel(labels[key])
    await page.goto(base + '/' + locale + '/sign-in')
    await page.getByRole('button', { name: /Crew ID/ }).click()
    await expect(button('add')).toBeVisible()
    const id = await page.evaluate(async (language) => {
      const request = async (path: string, body?: object) => {
        const response = await fetch(
          path,
          body
            ? {
                method: 'POST',
                headers: {
                  'X-CSRF-Token':
                    document.cookie
                      .split('; ')
                      .find((v) => v.startsWith('__Host-csrf='))
                      ?.split('=')[1] ?? '',
                  'Content-Type': 'application/json',
                },
                body: JSON.stringify(body),
              }
            : {},
        )
        if (!response.ok) throw new Error(path + response.status)
        if (response.status !== 204) return response.json()
      }
      const prefix = '/v1/businesses/' + (await request('/v1/me')).businesses[0].id
      const lines = []
      for (const rentable of [true, false]) {
        const name = rentable ? 'Mixer' : language === 'de-DE' ? 'Kabel' : 'Cable'
        const item = await request(prefix + '/products', {
          name,
          tracking: 'count',
          rentable,
          day_rate_cents: rentable ? 2500 : undefined,
        })
        await request(prefix + '/products/' + item.id + '/stock-changes', { delta: 4, reason: 'purchase' })
        lines.push({ product_id: item.id, quantity: rentable ? 2 : 1, packed: false, picks: [] })
      }
      return (
        await request(prefix + '/jobs', {
          name: 'Festival',
          state: 'draft',
          first_day: '2027-05-01',
          last_day: '2027-05-03',
          lines,
        })
      ).id
    }, locale)
    await page.goto(base + '/' + locale + '/jobs/' + id)
    await button('confirm').click()
    await expect(page.getByText(labels.confirmed, { exact: true })).toBeVisible()
    await page.getByText(labels.quote, { exact: true }).click()
    await page.getByRole('combobox', { name: labels.customer, exact: true }).selectOption({ label: 'Demo' })
    await field('chargeDays').fill('2')
    const discount = page.getByRole('combobox', { name: labels.discount, exact: true })
    await discount.first().selectOption('amount')
    await page.getByRole('spinbutton', { name: labels.amountCents }).fill('500')
    await field('discountReason').first().fill('Festival')
    await discount.last().selectOption('percent')
    await field('discountReason').last().fill('Demo')
    await button('prepare').click()
    await expect(page.getByText(/85[.,]00/)).toBeVisible()
    await page.getByRole('combobox', { name: labels.vatRate, exact: true }).selectOption('1900')
    await button('sendQuote').click()
    await expect(button('retryQuote')).toBeVisible()
    await capture(page, locale, 'retry')
    await button('retryQuote').click()
    await expect(page.getByRole('link', { name: labels.reviewQuote })).toHaveAttribute(
      'href',
      /\/quotes\/[a-f0-9-]+$/,
    )
    await capture(page, locale, 'draft')
    const picker = page.getByRole('combobox', { name: labels.customer, exact: true })
    await page.route('**/customers*', async (route) => {
      const response = await route.fetch()
      const data = await response.json()
      if (!route.request().url().includes('cursor=')) {
        data.items.push({ id: '019b72cd-bdce-7541-8069-78490982a211', name: 'Stage' })
        data.next_cursor = 'more'
      }
      await route.fulfill({ response, json: data })
    })
    await button('refreshQuote').click()
    await picker.selectOption({ label: 'Stage' })
    await button('next').last().click()
    await expect(button('next').last()).toBeHidden()
    await expect(picker.locator('option:checked')).toHaveText('Stage')
    await page.route('**/quote', async (route) => {
      const response = await route.fetch()
      const data = await response.json()
      delete data.customer
      await route.fulfill({ response, json: data })
    })
    await button('refreshQuote').click()
    await expect(page.getByText(labels.quoteSource)).toBeVisible()
    await expect(picker).toHaveValue('')
    await picker.selectOption({ label: 'Demo' })
    await page.route('**/customers*', (route) =>
      route.fulfill({
        status: 503,
        contentType: 'application/problem+json',
        json: { status: 503, code: 'source_unavailable', detail: 'Customer service unavailable' },
      }),
    )
    await button('refreshQuote').click()
    await expect(page.locator('[role=alert] span[lang=en]')).toHaveText('Customer service unavailable')
    await expect(page.getByRole('alert').filter({ hasText: labels.quoteSource })).toBeVisible()
  })
}

test(
  'preferences and independent settings cursors survive reload and Back',
  { tag: '@preferences' },
  async ({ page }) => {
    const base = process.env.CASECOUNT_TEST_URL!
    await page.goto(base + '/en-US/sign-in')
    await page.getByRole('button', { name: /Crew ID/ }).click()
    await page.locator('aside [data-layout-control~="user-menu"]').click()
    await page.getByRole('menuitem', { name: 'Your account' }).click()
    await expect(page.getByText('crew@example.org')).toBeVisible()
    await page.getByText('Dark', { exact: true }).click()
    await expect(page.getByRole('status')).toContainText('Saved')
    await page.locator('[data-layout-control="language"]').click()
    await page.getByRole('menuitemradio', { name: 'Deutsch' }).click()
    await expect(page).toHaveURL(base + '/de-DE/account')
    await page.reload()
    await expect(page.locator('html')).toHaveClass(/dark/)
    await expect(page.getByText('crew@example.org')).toBeVisible()
    expect(await page.evaluate(() => localStorage.getItem('language'))).toBe('de-DE')
    expect((await new AxeBuilder({ page }).analyze()).violations.map((v) => v.id)).toEqual([])
    await page.setViewportSize({ width: 390, height: 900 })
    await page.evaluate(() => {
      document.documentElement.style.fontSize = '200%'
    })
    expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true)

    for (const segment of ['members', 'invitations']) {
      await page.route('**/' + segment + '*', async (route) => {
        const path = new URL(route.request().url())
        if (path.searchParams.has('cursor')) return route.fulfill({ json: { items: [] } })
        const response = await route.fetch()
        await route.fulfill({ response, json: { ...(await response.json()), next_cursor: segment + '2' } })
      })
    }
    let release!: () => void
    const gate = new Promise<void>((resolve) => {
      release = resolve
    })
    await page.route(
      '**/members*',
      async (r) => {
        await gate
        await r.fulfill({ status: 500, json: { code: 'failed' } })
      },
      { times: 1 },
    )
    await page.goto(base + '/en-US/settings?keep=yes')
    await expect(page.locator('main [role=status]')).toBeAttached()
    release()
    await page.getByRole('button', { name: 'Try again' }).click()
    await expect(page.getByText('crew@example.org')).toBeVisible()
    expect((await new AxeBuilder({ page }).analyze()).violations.map((v) => v.id)).toEqual([])
    const next = page.locator('main a[href*="2"]')
    await next.first().click()
    await expect(page).toHaveURL(/members=members2/)
    await page.getByRole('link', { name: 'Invitations', exact: true }).click()
    await expect(page).toHaveURL(/tab=invitations/)
    await page.locator('#invitations a[href*="invites=invitations2"]').click()
    await expect(page).toHaveURL(/invites=invitations2/)
    await page.reload()
    await expect(page.locator('[aria-current=page]').filter({ hasText: 'Invitations' })).toBeVisible()
    expect(Object.fromEntries(new URL(page.url()).searchParams)).toEqual({
      keep: 'yes',
      tab: 'invitations',
      members: 'members2',
      invites: 'invitations2',
    })
    await page.goBack()
    await expect(page).not.toHaveURL(/invites=/)
    await expect(page).toHaveURL(/members=members2/)
    await page.goBack()
    await expect(page.locator('[data-layout-settings-tabs] [aria-current]')).toHaveText('Members')
  },
)

test(
  'retry storage and recover from a lost membership without a redirect loop',
  { tag: '@preferences' },
  async ({ page }) => {
    const base = process.env.CASECOUNT_TEST_URL!
    await page.goto(base + '/en-US/sign-in')
    await page.getByRole('button', { name: /Crew ID/ }).click()
    await page.getByRole('button', { name: 'Add equipment' }).waitFor()
    await page.goto(base + '/en-US/account')
    await page.getByText('crew@example.org').waitFor()
    await page.evaluate(() => {
      const set = Storage.prototype.setItem
      Storage.prototype.setItem = function (key, value) {
        if (key === 'language') {
          Storage.prototype.setItem = set
          throw new DOMException('Write blocked', 'QuotaExceededError')
        }
        set.call(this, key, value)
      }
    })
    await page.getByText('Dark', { exact: true }).click()
    await page.getByRole('button', { name: 'Try again' }).click()
    await expect(page.getByRole('status')).toContainText('Saved')
    await page.goto(base + '/en-US/settings')
    const owner = page.locator('#members select').first()
    await owner.selectOption('office')
    await page.getByRole('dialog').getByRole('button', { name: 'Cancel' }).click()
    await expect(owner).toHaveValue('owner')
    await owner.selectOption('office')
    await page.getByRole('dialog').getByRole('button', { name: 'Confirm change' }).click()
    await expect(page.getByText(/Appoint another active owner/)).toBeVisible()
    await expect(owner).toHaveValue('owner')
    let lost = false
    await page.route('**/v1/me', async (route) => {
      const response = await route.fetch()
      const me = await response.json()
      await route.fulfill({ response, json: lost ? { ...me, businesses: [] } : me })
    })
    await page.route('**/members*', async (route) => {
      lost = true
      await route.fulfill({ status: 403, json: { code: 'forbidden' } })
    })
    await page.reload()
    await expect(page).toHaveURL(base + '/en-US/account')
    await expect(page.getByText(/You have no business access/)).toBeVisible()
    await expect(page.getByRole('button', { name: 'Delete Casecount account' })).toBeEnabled()
  },
)

test(
  'keep a demoted owner in Settings with the failure and the crew view',
  { tag: '@preferences' },
  async ({ page }) => {
    const base = process.env.CASECOUNT_TEST_URL!
    await page.goto(base + '/en-US/sign-in')
    await page.getByRole('button', { name: /Crew ID/ }).click()
    await page.getByRole('button', { name: 'Add equipment' }).waitFor()
    let demoted = false
    await page.route('**/v1/me', async (route) => {
      const response = await route.fetch()
      const me = await response.json()
      const businesses = me.businesses.map((b: object) => ({ ...b, role: 'office' }))
      await route.fulfill({ response, json: demoted ? { ...me, businesses } : me })
    })
    await page.route('**/invitations', async (route) => {
      if (route.request().method() !== 'POST') return route.fallback()
      demoted = true
      await route.fulfill({ status: 403, json: { code: 'forbidden' } })
    })

    await page.setViewportSize({ width: 360, height: 800 })
    await page.goto(base + '/en-US/settings')
    const role = page.getByRole('combobox', { name: 'Role · crew@example.org' })
    const remove = page.getByRole('button', { name: 'Remove · crew@example.org' })
    for (const width of [360, 390, 1440]) {
      await page.setViewportSize({ width, height: 800 })
      const [left, right] = [await role.boundingBox(), await remove.boundingBox()]
      expect(right).toMatchObject({ y: left!.y, height: left!.height })
      const address = page.locator('#members').getByText('crew@example.org')
      expect(
        await address.evaluate((el) => {
          const range = document.createRange()
          range.selectNodeContents(el)
          return range.getClientRects().length
        }),
      ).toBe(1)
    }
    const permalink = page.locator('#members > a')
    await expect(permalink).toHaveCSS('opacity', '0')
    await page.locator('#members button').last().focus()
    await page.keyboard.press('Tab')
    await expect(permalink).toBeFocused()
    await expect(permalink).toHaveCSS('opacity', '1')
    expect((await new AxeBuilder({ page }).analyze()).violations.map((v) => v.id)).toEqual([])

    await page.goto(base + '/en-US/settings?tab=invitations')
    await page.getByLabel('Verified email address').fill('stage@example.org')
    await page.getByRole('button', { name: 'Create invitation' }).click()
    await expect(page.getByText(/^Could not save/)).toBeVisible()
    await expect(page.getByText(/ · Office$/)).toBeVisible()
    await expect(page.getByRole('button', { name: 'Leave business' })).toBeEnabled()
    await expect(page.getByRole('button', { name: 'Create invitation' })).toHaveCount(0)
    await expect(page.locator('[data-layout-settings-tabs]')).toHaveCount(0)
    await expect(page).toHaveURL(base + '/en-US/settings?tab=invitations')

    await page.route('**/v1/me', (r) => r.fulfill({ status: 500, json: { code: 'failed' } }))
    await page.goto(base + '/en-US/account')
    await expect(page.getByText('Could not load this page.')).toBeVisible()
    await page.getByRole('button', { name: 'Sign out' }).click()
    await expect(page).toHaveURL(base + '/en-US/sign-in')
  },
)
