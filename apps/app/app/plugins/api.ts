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
  let proof = ''
  if (location.pathname.endsWith('/join') && location.hash) {
    proof = location.hash.slice(1)
    history.replaceState(history.state, '', location.pathname)
  }
  function takeInvitation() {
    const value = proof
    proof = ''
    return value
  }
  const settings = await $fetch<{ api_url: string; imprint_url: string; privacy_url: string }>('/config.json')
  return { provide: { takeInvitation, api: client(settings.api_url), settings } }
})
