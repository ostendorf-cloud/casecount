// SPDX-License-Identifier: Elastic-2.0
import type { Models } from '@casecount/api-client'

export function useCurrentUser() {
  const { $api } = useNuxtApp()
  const identity = useState<Pick<Models['Me'], 'id' | 'name'> | null>('identity')
  return async () => {
    try {
      const me = unwrap(await $api.GET('/v1/me'))
      identity.value = { id: me.id, name: me.name }
      return me
    } catch (error) {
      // Null tells the shell to offer sign-out without the user menu.
      identity.value ??= null
      throw error
    }
  }
}
