// SPDX-License-Identifier: Elastic-2.0
import { useQuery } from '@pinia/colada'

export function useSignInProvider() {
  const { $api } = useNuxtApp()
  return useQuery({
    key: ['sign-in-provider'],
    query: async () => {
      const { error } = await $api.GET('/v1/me')
      return error?.provider ?? ''
    },
  })
}
