// SPDX-License-Identifier: Elastic-2.0
import { client } from '@casecount/api-client'
export default defineNuxtPlugin(async () => {
  const settings = await $fetch<{ api_url: string; imprint_url: string; privacy_url: string }>('/config.json')
  return { provide: { api: client(settings.api_url), settings } }
})
