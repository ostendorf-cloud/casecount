// SPDX-License-Identifier: Elastic-2.0
import { expect, type Page } from '@playwright/test'
export async function warehouseFixture(page: Page) {
  const base = process.env.CASECOUNT_TEST_URL!
  await page.goto(base + '/en-US/sign-in')
  await page.getByRole('button', { name: /Crew ID/ }).click()
  await expect(page.getByRole('button', { name: 'Add equipment' })).toBeVisible()
  const me = await (await page.request.get(base + '/v1/me')).json()
  const url = base + '/v1/businesses/' + me.businesses[0].id
  const csrf = (await page.context().cookies()).find((c) => c.name === '__Host-csrf')
  expect(csrf).toBeDefined()
  const headers = { Origin: base, 'X-CSRF-Token': csrf!.value }
  async function write(path: string, data: object, method = 'POST') {
    const response = await page.request.fetch(url + path, { method, headers, data })
    if (response.status() === 204) return
    expect(response.status(), 'fixture request failed').toBe(200)
    return response.json()
  }
  const day = new Date().toISOString().slice(0, 10)
  async function line(name: string, quantity: number, rentable = false) {
    const { id } = await write('/products', {
      name,
      tracking: 'unit',
      rentable,
      day_rate_cents: rentable ? 2500 : undefined,
    })
    const path = '/products/' + id + '/units'
    await write(path, { quantity, impact_from: day })
    const { items } = await (await page.request.get(url + path + '?limit=100')).json()
    return {
      product_id: id,
      quantity,
      packed: false,
      picks: items.map((u: { id: string }) => u.id) as string[],
    }
  }
  return { base, write, line, day, url }
}
