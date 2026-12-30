<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import type { Models } from '@casecount/api-client'
import { useQuery } from '@pinia/colada'
const { t, locale } = useI18n()
const { $api } = useNuxtApp()
const route = useRoute()
const router = useRouter()
const path = useLocalePath()
usePageHeading()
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
  key: () => ['account', route.fullPath],
  staleTime: 0,
  gcTime: 0,
  query: async () => {
    const me = unwrap(await $api.GET('/v1/me'))
    const business = me.businesses[0]
    if (!business || business.role !== 'owner') {
      link.value = ''
      return { me, business }
    }
    const path = { business_id: business.id }
    const members = unwrap(
      await $api.GET('/v1/businesses/{business_id}/members', {
        params: { path, query: { cursor: String(route.query.members || '') || undefined } },
      }),
    )
    const invitations = unwrap(
      await $api.GET('/v1/businesses/{business_id}/invitations', {
        params: { path, query: { cursor: String(route.query.invites || '') || undefined } },
      }),
    )
    return { me, business, members, invitations }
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
async function start() {
  location.assign(unwrap(await $api.POST('/v1/account/deletion/start')).url)
}
async function erase() {
  try {
    unwrap(await $api.POST('/v1/account/deletion/confirm', { body: { confirm: true } }))
  } catch (error) {
    await router.replace({ query: { ...route.query, confirm: undefined } })
    throw error
  }
  location.replace(path('/sign-in'))
}
</script>
<template>
  <section>
    <h1 ref="heading" tabindex="-1">{{ t('account') }}</h1>
    <p v-if="message" role="status">{{ t(message) }}</p>
    <p v-if="error" role="alert">
      {{ t('error') }} <UiButton @click="refetch()">{{ t('retry') }}</UiButton>
    </p>
    <p v-else-if="!data" role="status">{{ t('loading') }}</p>
    <template v-else>
      <div class="account-grid">
        <article>
          <h2>{{ data.me.name }}</h2>
          <p>{{ data.me.email }}</p>
          <template v-if="data.business">
            <p>{{ data.business.name }} · {{ t(data.business.role) }}</p>
            <UiButton :disabled="busy" variant="outline" @click="ask(t('leave'), leave)">{{
              t('leave')
            }}</UiButton>
          </template>
          <p v-else>{{ t('noAccess') }}</p>
        </article>
        <article>
          <h2>{{ t('deleteAccount') }}</h2>
          <p>{{ t('erase') }}</p>
          <UiButton
            v-if="route.query.confirm === '1'"
            :disabled="busy"
            @click="ask(t('deleteAccount'), erase)"
            >{{ t('deleteAccount') }}</UiButton
          >
          <UiButton v-else variant="outline" :disabled="busy" @click="run(start)">{{ t('reauth') }}</UiButton>
        </article>
      </div>
      <template v-if="data.members && data.invitations">
        <h2>{{ t('members') }}</h2>
        <article v-for="member in data.members.items" :key="member.id" class="member-row">
          <div>
            <strong>{{ member.name }}</strong>
            <p>{{ member.email }}</p>
          </div>
          <label
            >{{ t('role')
            }}<select :value="member.role" :disabled="busy" @change="change(member, $event)">
              <option v-for="r in roles" :key="r" :value="r">{{ t(r) }}</option>
            </select></label
          >
          <UiButton variant="outline" :disabled="busy" @click="remove(member)">{{ t('remove') }}</UiButton>
        </article>
        <NuxtLink v-if="route.query.members" :to="{ query: {} }">{{ t('first') }}</NuxtLink>
        <NuxtLink v-if="data.members.next_cursor" :to="{ query: { members: data.members.next_cursor } }">{{
          t('next')
        }}</NuxtLink>
        <h2>{{ t('invite') }}</h2>
        <form class="account-grid" @submit.prevent="run(invite)">
          <label>{{ t('email') }}<input v-model.trim="email" type="email" required maxlength="254" /></label>
          <label
            >{{ t('role')
            }}<select v-model="role">
              <option v-for="r in roles" :key="r" :value="r">{{ t(r) }}</option>
            </select></label
          >
          <UiButton type="submit" :disabled="busy">{{ t('invite') }}</UiButton>
        </form>
        <article v-if="link">
          <p>{{ t('share') }}</p>
          <UiButton :disabled="busy" @click="run(copy)">{{ t('copy') }}</UiButton>
        </article>
        <h2>{{ t('invitations') }}</h2>
        <p v-if="!data.invitations.items.length">{{ t('noInvites') }}</p>
        <article v-for="item in data.invitations.items" :key="item.id" class="member-row">
          <strong>{{ item.email || t('returning') }} · {{ t(item.role) }}</strong>
          <span>{{ t('expires') }} {{ new Date(item.expires_at).toLocaleString(locale) }}</span>
          <UiButton variant="outline" :disabled="busy" @click="revoke(item.id)">{{ t('revoke') }}</UiButton>
        </article>
        <NuxtLink v-if="route.query.invites" :to="{ query: {} }">{{ t('first') }}</NuxtLink>
        <NuxtLink
          v-if="data.invitations.next_cursor"
          :to="{ query: { invites: data.invitations.next_cursor } }"
          >{{ t('next') }}</NuxtLink
        >
      </template>
    </template>
    <dialog ref="dialog" class="panel" aria-labelledby="access-title">
      <h2 id="access-title">{{ title }}</h2>
      <p>{{ t(title === t('deleteAccount') ? 'erase' : 'accessWarning') }}</p>
      <div class="row">
        <UiButton variant="outline" @click="dialog?.close()">{{ t('cancel') }}</UiButton><UiButton
          @click="applyChange"
          >{{ t('apply') }}</UiButton
        >
      </div>
    </dialog>
  </section>
</template>
<style scoped>
.account-grid,
.member-row {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 1rem;
  max-width: none;
}
.member-row {
  grid-template-columns: minmax(0, 1fr) minmax(12rem, 1fr) auto;
  align-items: center;
}
article > * + * {
  margin-top: 0.7rem;
}
dialog:not([open]) {
  display: none;
}
dialog {
  margin: auto;
  max-width: min(32rem, 94vw);
  color: var(--foreground);
}
dialog::backdrop {
  background: rgb(0 0 0 / 40%);
}
@media (max-width: 850px) {
  .account-grid,
  .member-row {
    grid-template-columns: minmax(0, 1fr);
  }
}
</style>
