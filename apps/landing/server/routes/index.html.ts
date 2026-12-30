// SPDX-License-Identifier: Elastic-2.0

import { rootPage } from '../../build/root-page'

// Written once at build time: the prerender renders this route into index.html. No server runs.
// The root address has no content, so the page sends the visitor to a language.
export default defineEventHandler((event) => {
  setHeader(event, 'Content-Type', 'text/html; charset=utf-8')
  const basePath = useRuntimeConfig(event).app.baseURL.replace(/\/+$/, '')
  return rootPage(useRuntimeConfig(event).public.siteUrl, basePath, 'en-US', 'Casecount')
})
