<!-- SPDX-License-Identifier: Elastic-2.0 -->
<template>
  <LegalFrame v-slot="{ operator, locale }" page="imprint">
    <CustomLegalOperator :operator="operator" :locale="locale" kind="imprint" />
  </LegalFrame>
</template>
