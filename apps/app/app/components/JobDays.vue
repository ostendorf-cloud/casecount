<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
const first = defineModel<string>('first', { required: true })
const last = defineModel<string>('last', { required: true })
const { t, locale } = useI18n()
const open = ref(false)
function select(range: { start?: { toString(): string }; end?: { toString(): string } } | null | undefined) {
  if (range?.start && range.end) {
    first.value = range.start.toString()
    last.value = range.end.toString()
  }
}
</script>
<template>
  <div>
    <div class="row">
      <label>{{ t('firstDay') }}<input v-model="first" type="date" required /></label>
      <label>{{ t('lastDay') }}<input v-model="last" type="date" required :min="first" /></label>
      <details @toggle="open = ($event.target as HTMLDetailsElement).open">
        <summary>{{ t('calendar') }}</summary>
        <UiRangeCalendar v-if="open" :locale="locale" @update:model-value="select" />
      </details>
    </div>
    <p v-if="!validDays(first, last)" role="alert">{{ t('badDays') }}</p>
  </div>
</template>
