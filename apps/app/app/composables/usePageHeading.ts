// SPDX-License-Identifier: Elastic-2.0
export function usePageHeading() {
  const heading = useTemplateRef<HTMLHeadingElement>('heading')
  // Each path mounts a new page. Detail headings appear after the first fetch.
  watch(heading, (element) => element?.focus(), { once: true, flush: 'post' })
}
