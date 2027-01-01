<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import type { Models } from '@casecount/api-client'
import { settingsLabels } from '#ui/settings'
import { useQuery } from '@pinia/colada'
const { t, locale } = useI18n()
const { $api } = useNuxtApp()
const route = useRoute()

const path = useLocalePath()
const currentUser = useCurrentUser()
const labels = computed(() => settingsLabels[locale.value])
onMounted(() => document.querySelector<HTMLElement>('main h1')?.focus())
const roles: Models['Role'][] = ['owner', 'office', 'warehouse', 'read_only']
const role = ref<Models['Role']>('read_only')
const email = ref('')
const link = ref('')
const busy = ref(false)
const message = ref('')
const dialog = ref<HTMLDialogElement>()
const action = shallowRef<() => Promise<void>>()
const title = ref('')
const { data, error, refetch } = useQuery({
  key: () => ['settings', route.query.members ?? '', route.query.invites ?? ''],
  staleTime: 0,
  gcTime: 0,
  query: async () => {
    const me = await currentUser()
    const business = me.businesses[0]
    if (!business) location.replace(path('/account'))
    if (!business || business.role !== 'owner') {
      link.value = ''
      return { business }
    }
    const businessPath = { business_id: business.id }
    const members = unwrap(
      await $api.GET('/v1/businesses/{business_id}/members', {
        params: { path: businessPath, query: { cursor: String(route.query.members || '') || undefined } },
      }),
    )
    const invitations = unwrap(
      await $api.GET('/v1/businesses/{business_id}/invitations', {
        params: { path: businessPath, query: { cursor: String(route.query.invites || '') || undefined } },
      }),
    )
    return { business, members, invitations }
  },
})
function params() {
  return { path: { business_id: data.value!.business!.id } }
}
async function run(fn: () => Promise<void>) {
  if (busy.value) return
  busy.value = true
  message.value = ''
  try {
    await fn()
    if (fn === leave) return
    if (!message.value) message.value = 'saved'
    await refetch()
  } catch (e) {
    message.value = e instanceof Error && e.message === 'last_owner' ? 'last_owner' : 'failed'
    await refetch()
  } finally {
    busy.value = false
  }
}
function applyChange() {
  dialog.value?.close()
  if (action.value) void run(action.value)
}
function ask(label: string, fn: () => Promise<void>) {
  title.value = label
  action.value = fn
  dialog.value?.showModal()
}
async function invite() {
  link.value = ''
  const result = unwrap(
    await $api.POST('/v1/businesses/{business_id}/invitations', {
      params: params(),
      body: { email: email.value, role: role.value },
    }),
  )
  const url = new URL(result.url)
  url.pathname = path('/join')
  link.value = url.href
  email.value = ''
}
async function copy() {
  await navigator.clipboard.writeText(link.value)
  message.value = 'copied'
}
function change(member: Models['Member'], event: Event) {
  const select = event.target as HTMLSelectElement
  const role = select.value as Models['Role']
  select.value = member.role
  ask(member.email + ' → ' + t(role), async () => {
    unwrap(
      await $api.PATCH('/v1/businesses/{business_id}/members/{user_id}', {
        params: { path: { ...params().path, user_id: member.id } },
        body: { role },
      }),
    )
  })
}
function remove(member: Models['Member']) {
  ask(t('remove') + ' · ' + member.email, async () => {
    unwrap(
      await $api.DELETE('/v1/businesses/{business_id}/members/{user_id}', {
        params: { path: { ...params().path, user_id: member.id } },
      }),
    )
  })
}
function revoke(id: string) {
  ask(t('revoke'), async () => {
    unwrap(
      await $api.DELETE('/v1/businesses/{business_id}/invitations/{invitation_id}', {
        params: { path: { ...params().path, invitation_id: id } },
      }),
    )
    link.value = ''
  })
}
async function leave() {
  unwrap(await $api.POST('/v1/businesses/{business_id}/leave', { params: params() }))
  location.replace(path('/account'))
}

const groups = computed(() =>
  data.value?.business?.role === 'owner'
    ? [
        { id: 'members', label: t('members'), cards: ['business', 'members'] },
        { id: 'invitations', label: t('invitations'), cards: ['invitations'] },
      ]
    : [{ id: 'business', label: t('business'), cards: ['business'] }],
)
</script>
<template>
  <div class="business-controls">
    <CustomSettingsPage
      class="[&_a.absolute]:opacity-0 [&_a.absolute:focus-visible]:opacity-100 [&_div[id]:hover>a.absolute]:opacity-100"
      app-only
      :description="t('settingsDescription')"
      :labels="{ ...labels, title: t('settings') }"
      :groups="groups"
      :card-labels="{ business: t('business'), members: t('members'), invitations: t('invitations') }"
      :error="error ? t('loadFailed') : undefined"
      :loading="!data && !error"
      @retry="refetch()"
    >
      <template #business
        ><CustomSettingsCard v-if="data?.business" :title="t('business')"
          ><CustomSettingsRow
            >{{ data.business.name }} · {{ t(data.business.role)
            }}<template #control
              ><UiButton :disabled="busy" variant="outline" @click="ask(t('leave'), leave)">{{
                t('leave')
              }}</UiButton></template
            ></CustomSettingsRow
          ></CustomSettingsCard
        ></template
      >
      <template #members
        ><CustomSettingsCard v-if="data?.members" :title="t('members')"
          ><CustomSettingsRow
            v-for="member in data.members.items"
            :key="member.id"
            class="max-sm:flex-col max-sm:items-stretch max-sm:[&>:last-child]:max-w-full max-sm:[&>:last-child]:justify-start"
          >
            <div>
              <strong>{{ member.name }}</strong>
              <p>{{ member.email }}</p>
            </div>
            <template #control
              ><select
                class="h-11 w-auto!"
                :aria-label="t('role') + ' · ' + member.email"
                :value="member.role"
                :disabled="busy"
                @change="change(member, $event)"
              >
                <option v-for="r in roles" :key="r" :value="r">{{ t(r) }}</option>
              </select>
              <UiButton
                variant="outline"
                class="h-11"
                :aria-label="t('remove') + ' · ' + member.email"
                :disabled="busy"
                @click="remove(member)"
                >{{ t('remove') }}</UiButton
              >
            </template></CustomSettingsRow
          >
          <NuxtLink v-if="route.query.members" :to="{ query: { ...route.query, members: undefined } }">{{
            t('first')
          }}</NuxtLink>
          <NuxtLink
            v-if="data.members.next_cursor"
            :to="{ query: { ...route.query, members: data.members.next_cursor } }"
            >{{ t('next') }}</NuxtLink
          >
        </CustomSettingsCard></template
      >
      <template #invitations
        ><CustomSettingsCard v-if="data?.invitations" :title="t('invitations')"
          ><form class="grid gap-3" @submit.prevent="run(invite)">
            <CustomSettingsRow
              >{{ t('email')
              }}<template #control
                ><input
                  v-model.trim="email"
                  :aria-label="t('email')"
                  type="email"
                  required
                  maxlength="254" /></template
            ></CustomSettingsRow>
            <CustomSettingsRow
              >{{ t('role')
              }}<template #control
                ><select v-model="role" :aria-label="t('role')">
                  <option v-for="r in roles" :key="r" :value="r">{{ t(r) }}</option>
                </select></template
              ></CustomSettingsRow
            >
            <UiButton type="submit" :disabled="busy">{{ t('invite') }}</UiButton>
          </form>
          <CustomSettingsRow v-if="link">
            <p>{{ t('share') }}</p>
            <template #control
              ><UiButton :disabled="busy" @click="run(copy)">{{ t('copy') }}</UiButton>
            </template></CustomSettingsRow
          >
          <p v-if="!data.invitations.items.length">{{ t('noInvites') }}</p>
          <CustomSettingsRow v-for="item in data.invitations.items" :key="item.id">
            <div>
              <strong>{{ item.email || t('returning') }} · {{ t(item.role) }}</strong>
              <p>{{ t('expires') }} {{ new Date(item.expires_at).toLocaleString(locale) }}</p>
            </div>
            <template #control
              ><UiButton variant="outline" :disabled="busy" @click="revoke(item.id)">{{
                t('revoke')
              }}</UiButton>
            </template></CustomSettingsRow
          >
          <NuxtLink v-if="route.query.invites" :to="{ query: { ...route.query, invites: undefined } }">{{
            t('first')
          }}</NuxtLink>
          <NuxtLink
            v-if="data.invitations.next_cursor"
            :to="{ query: { ...route.query, invites: data.invitations.next_cursor } }"
            >{{ t('next') }}</NuxtLink
          >
        </CustomSettingsCard></template
      >
    </CustomSettingsPage>
    <p v-if="message" role="status">{{ t(message) }}</p>
    <dialog ref="dialog" class="panel" aria-labelledby="access-title">
      <h2 id="access-title">{{ title }}</h2>
      <p>{{ t('accessWarning') }}</p>
      <div class="row">
        <UiButton variant="outline" @click="dialog?.close()">{{ t('cancel') }}</UiButton><UiButton
          @click="applyChange"
          >{{ t('apply') }}</UiButton
        >
      </div>
    </dialog>
  </div>
</template>
