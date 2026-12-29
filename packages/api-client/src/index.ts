// SPDX-License-Identifier: Elastic-2.0
import createClient from 'openapi-fetch'
import type { paths, components } from './schema'
export type Models = components['schemas']

export function client(baseUrl: string) {
  if (new URL(baseUrl).origin !== location.origin) throw new Error('Invalid origin')
  const api = createClient<paths>({ baseUrl })
  api.use({
    onRequest({ request }) {
      if (request.method !== 'GET') {
        const name = location.protocol === 'https:' ? '__Host-csrf=' : 'csrf='
        const proof = document.cookie.split('; ').find((item) => item.startsWith(name))
        request.headers.set('X-CSRF-Token', proof?.slice(name.length) ?? '')
      }
    },
  })
  return api
}
