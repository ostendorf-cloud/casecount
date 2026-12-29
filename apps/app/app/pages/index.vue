<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
onMounted(() =>
  location.replace('/' + (localStorage.getItem('language') === 'de-DE' ? 'de-DE' : 'en-US') + '/equipment'),
)
</script>
<template><span>Casecount</span></template>
