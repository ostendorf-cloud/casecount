<!-- SPDX-License-Identifier: Elastic-2.0 -->
<script setup lang="ts">
import { ArrowUpRight, BookOpen } from '@lucide/vue'
const { locale, t } = useI18n()
const base = useRuntimeConfig().app.baseURL
const image = computed(() => base + 'job-' + locale.value + '.webp')
</script>
<template>
  <div class="frame">
    <section class="hero">
      <div>
        <p class="text-primary font-semibold uppercase tracking-widest text-sm">{{ t('crew') }}</p>
        <h1>{{ t('home') }}</h1>
        <p class="intro">{{ t('homeDescription') }}</p>
        <div class="flex flex-wrap gap-3 mt-8">
          <UiButton as-child size="lg"
            ><a href="https://app.casecount.de">{{ t('open') }}<ArrowUpRight aria-hidden="true" /></a
          ></UiButton>
          <UiButton as-child size="lg" variant="outline"
            ><a :href="'https://docs.casecount.de/' + locale + '/getting-started/first-item'"
              ><BookOpen aria-hidden="true" />{{ t('guide') }}</a
            ></UiButton
          >
        </div>
        <p class="mt-4 text-sm text-muted-foreground">{{ t('vpn') }}</p>
      </div>
      <a class="preview" :href="image"><img :src="image" width="1120" height="1120" :alt="t('alt')" /></a>
    </section>
    <ol class="grid md:grid-cols-3 gap-8 border-t py-12">
      <li v-for="(step, i) in ['stock', 'dates', 'pack']" :key="step">
        <h2 class="flex gap-3 font-semibold text-xl">
          <span class="text-primary">0{{ i + 1 }}</span
          >{{ t(step) }}
        </h2>
        <p class="mt-3 leading-relaxed text-muted-foreground">{{ t(step + 'Text') }}</p>
      </li>
    </ol>
  </div>
</template>
<style scoped>
.hero {
  display: grid;
  align-items: center;
  gap: 5vw;
  padding-block: clamp(2rem, 4vw, 6rem);
}
h1 {
  font-size: clamp(2.4rem, 4.7vw, 4.5rem);
  line-height: 1.04;
  font-weight: 700;
  letter-spacing: -0.05em;
  margin-block: 1.25rem;
  text-wrap: balance;
  hyphens: auto;
}
.intro {
  font-size: clamp(1.125rem, 1.55vw, 1.6rem);
  max-width: 42ch;
  line-height: 1.5;
  color: var(--muted-foreground);
}
.preview {
  padding: clamp(0.75rem, 2vw, 3rem);
  border-radius: 1.25rem;
  background:
    radial-gradient(color-mix(in oklab, var(--primary) 28%, transparent) 1px, transparent 1px) 0 0/14px 14px,
    color-mix(in oklab, var(--primary) 9%, var(--background));
}
img {
  border-radius: 0.65rem;
  box-shadow: 0 12px 30px color-mix(in oklab, var(--foreground) 12%, transparent);
}
@media (min-width: 52rem) {
  .hero {
    grid-template-columns: 1fr 1fr;
  }
}
</style>
