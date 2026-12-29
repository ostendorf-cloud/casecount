// SPDX-License-Identifier: Elastic-2.0

// Check the links after Nuxt has added the locale and deployment path.
export function brokenLinks(pages: Map<string, string>): string[] {
  const issues: string[] = []
  for (const [source, html] of pages) {
    for (const [, href] of html.matchAll(/<a\b[^>]*?\shref="([/#][^"]*)"/g)) {
      if (!href) continue
      const url = new URL(href, 'https://example.org' + source)
      const target = pages.get(url.pathname.replace(/\/$/, '') || '/')
      if (!target || (url.hash && !target.includes(`id="${decodeURIComponent(url.hash.slice(1))}"`))) {
        issues.push(`${source} -> ${href}`)
      }
    }
  }
  return issues
}
