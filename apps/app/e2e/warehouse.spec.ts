// SPDX-License-Identifier: Elastic-2.0
import { expect, test } from '@playwright/test'
import AxeBuilder from '@axe-core/playwright'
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
  await expect(link('Sign in with Crew ID')).toBeVisible()
  await check()
  await link('Sign in with Crew ID').click()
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
    await page.getByRole('link', { name: /Crew ID/ }).click()
    const product = 'Cable ' + locale
    await button('add').click()
    await label('name').fill(product)
    await page.getByLabel(labels.tracking).first().selectOption('count')
    await button('save').click()
    await label('delta').fill('12')
    await button('change').click()
    await expect(page.getByText(/\+12/)).toBeVisible()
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
