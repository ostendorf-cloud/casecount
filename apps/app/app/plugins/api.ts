// SPDX-License-Identifier: Elastic-2.0
import { client } from '@casecount/api-client'
export default defineNuxtPlugin(async () => {
  if (
    ['/en-US/account', '/en-US/join'].includes(location.pathname) &&
    location.search === '?confirm=1' &&
    localStorage.getItem('language') === 'de-DE'
  ) {
    location.replace(location.pathname.replace('/en-US/', '/de-DE/') + location.search)
  }
  const settings = await $fetch<{ api_url: string; imprint_url: string; privacy_url: string }>('/config.json')
  const api = client(settings.api_url)
  api.use({
    async onResponse({ request, response }) {
      if (
        ![403, 404].includes(response.status) ||
        !new URL(request.url).pathname.startsWith('/v1/businesses/')
      )
        return
      if (/\/(account|join)$/.test(location.pathname)) return
      const { data } = await api.GET('/v1/me')
      // A demoted owner keeps Settings, which shows the failure and then the crew view.
      const lost = /\/settings$/.test(location.pathname)
        ? data && !data.businesses.length
        : !data?.businesses.length || response.status === 403
      if (lost) {
        const locale = localStorage.getItem('language') === 'de-DE' ? 'de-DE' : 'en-US'
        location.replace('/' + locale + '/account')
      }
    },
  })
  return { provide: { api, settings } }
})
