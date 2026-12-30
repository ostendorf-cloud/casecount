// SPDX-License-Identifier: Elastic-2.0

const languages = [
  { code: 'de-DE', name: 'Deutsch' },
  { code: 'en-US', name: 'English' },
] as const

/** The root page. `siteUrl` is the public address with its path, `basePath` the path alone, both without a trailing slash, `name` the name of the product. */
export function rootPage(siteUrl: string, basePath: string, defaultLocale: string, name: string): string {
  const alternates = [
    ...languages.map(
      (language) =>
        `    <link rel="alternate" hreflang="${language.code}" href="${siteUrl}/${language.code}/">`,
    ),
    `    <link rel="alternate" hreflang="x-default" href="${siteUrl}/${defaultLocale}/">`,
  ].join('\n')
  const links = languages
    .map(
      (language) =>
        `        <li><a href="${basePath}/${language.code}/" lang="${language.code}">${language.name}</a></li>`,
    )
    .join('\n')
  return `<!doctype html>
<html lang="${defaultLocale}">
  <head>
    <meta charset="utf-8">
    <meta name="viewport" content="width=device-width, initial-scale=1">
    <title>${name}</title>
    <meta name="robots" content="noindex, follow">
    <link rel="icon" type="image/svg+xml" href="${basePath}/favicon.svg">
    <link rel="stylesheet" href="${basePath}/root.css">
${alternates}
    <script src="${basePath}/choose-language.js"></script>
  </head>
  <body>
    <main>
      <h1>${name}</h1>
      <ul>
${links}
      </ul>
    </main>
  </body>
</html>
`
}
