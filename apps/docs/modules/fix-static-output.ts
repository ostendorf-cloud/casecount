// SPDX-License-Identifier: Elastic-2.0

import { glob, readFile, writeFile } from 'node:fs/promises'
import { join } from 'node:path'
import { defineNuxtModule } from '@nuxt/kit'
import { fixSitemaps, removePreviews } from '../build/sitemap-alternates'
import { siteLocales } from '../site'

// The sitemap module lists a sitemap for every language of the theme and knows only some of the
// alternate links. After the prerender the sitemaps get the languages of the site and the
// alternate links of every page (build/sitemap-alternates.ts), and the previews of the layer, a
// development aid, are left out of the files.
export default defineNuxtModule({
  meta: { name: 'fix-static-output' },
  setup(_options, nuxt) {
    nuxt.hook('nitro:init', (nitro) => {
      nitro.hooks.hook('prerender:done', async () => {
        // Nitro writes only a refresh for a 301. Keep its localized target and offer
        // a link to readers whose browser blocks automatic redirects.
        for (const locale of siteLocales) {
          const file = join(nitro.options.output.publicDir, locale, 'index.html')
          const html = await readFile(file, 'utf8')
          const target = html.match(/url=([^"]+)"/i)?.[1]
          if (!target) throw new Error('Missing documentation redirect')
          if (!html.includes('<a ')) {
            const title = locale === 'de-DE' ? 'Das erste Mischpult erfassen' : 'Save your first mixer'
            const body = `<body><a lang="${locale}" href="${target}">${title}</a></body>`
            await writeFile(file, html.replace('</html>', body + '</html>'))
          }
        }
        await fixSitemaps(nitro.options.output.publicDir, [...siteLocales], siteLocales[0])
      })
      // The static files of the layer are copied when the build ends, after the prerender.
      nitro.hooks.hook('compiled', async () => {
        const root = nitro.options.output.publicDir
        await removePreviews(root)
        // Duxt emits folder redirects after prerender. Both targets must
        // stay inside the deployment path, including with scripts disabled.
        const base = nuxt.options.app.baseURL.replace(/\/+$/, '')
        if (!base) return
        for await (const name of glob('**/index.html', { cwd: root })) {
          const file = join(root, name)
          const html = await readFile(file, 'utf8')
          if (!html.includes('http-equiv="refresh"')) continue
          const fixed = html.replace(/(location\.replace\("|url=)(\/[^"]*)/g, (match, prefix, path) =>
            path.startsWith(base + '/') ? match : prefix + base + path,
          )
          if (fixed !== html) await writeFile(file, fixed)
        }
      })
    })
  },
})
