// SPDX-License-Identifier: Elastic-2.0
import type { Models } from '@casecount/api-client'

export function useCurrentUser() {
  const { $api } = useNuxtApp()
  const identity = useState<Pick<Models['Me'], 'id' | 'name'>>('identity')
  return async () => {
    const me = unwrap(await $api.GET('/v1/me'))
    identity.value = { id: me.id, name: me.name }
    return me
  }
}
