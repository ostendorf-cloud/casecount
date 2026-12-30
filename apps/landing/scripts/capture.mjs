// SPDX-License-Identifier: Elastic-2.0
import { chromium } from '@playwright/test'
import { writeFile } from 'node:fs/promises'
import { join } from 'node:path'

const browser = await chromium.launch()
try {
  for (const locale of ['de-DE', 'en-US']) {
    const de = locale === 'de-DE'
    const page = await browser.newPage({
      locale,
      viewport: { width: 1120, height: 1120 },
      colorScheme: 'light',
    })
    const plan = {
      name: de ? 'Sommerfestival' : 'Summer festival',
      first_day: '2027-06-11',
      last_day: '2027-06-13',
      place: 'Studio 4',
      note: de ? 'Bühne B · Aufbau ab 08:00 Uhr' : 'Stage B · Load in from 08:00',
      state: 'confirmed',
      lines: [
        { product_id: '1', quantity: 12, packed: true, picks: [] },
        { product_id: '2', quantity: 6, packed: false, picks: [] },
      ],
    }
    const availability = plan.lines.map(({ product_id }, i) => ({
      product_id,
      tracking: 'count',
      issues: [],
      selected: [],
      name: i ? (de ? 'Mikrofonstativ' : 'Microphone stand') : de ? 'XLR-Kabel · 10 m' : 'XLR cable · 10 m',
      free: i ? 8 : 24,
    }))
    const origin = 'http://casecount.test'
    await page.route('**/*', (route) => {
      const path = new URL(route.request().url()).pathname
      if (path === '/config.json') return route.fulfill({ json: { api_url: origin } })
      if (path.startsWith('/v1/'))
        return route.fulfill({
          json: path.endsWith('/me')
            ? { businesses: [{ id: 'demo', name: 'Studio 4' }], name: 'Crew B' }
            : path.endsWith('/jobs/demo')
              ? { review: { plan, availability } }
              : { items: [] },
        })
      return route.fulfill({
        path: join('../app/.output/public', path.startsWith('/_nuxt/') ? path : 'index.html'),
      })
    })
    await page.goto(origin + '/' + locale + '/jobs/demo')
    await page.getByText(availability[1].name).waitFor({ timeout: 5000 })
    await page.mouse.click(5, 5)
    await page.evaluate(() => document.fonts.ready)
    const png = await page.screenshot()
    const webp = await page.evaluate(async (data) => {
      const img = new Image()
      img.src = 'data:image/png;base64,' + data
      await img.decode()
      const canvas = document.createElement('canvas')
      canvas.width = img.width
      canvas.height = img.height
      canvas.getContext('2d').drawImage(img, 0, 0)
      return canvas.toDataURL('image/webp', 0.95).split(',')[1]
    }, png.toString('base64'))
    await writeFile('public/job-' + locale + '.webp', Buffer.from(webp, 'base64'))
  }
} finally {
  await browser.close()
}
