// SPDX-License-Identifier: Elastic-2.0

export function buildVersion(input: string | undefined) {
  const value = input?.trim() || 'dev'
  const release = /^\d+\.\d+\.\d+(?:-[0-9A-Za-z.-]+)?$/.test(value)
  return {
    value,
    releaseNotesUrl: release ? `https://github.com/ostendorf-cloud/casecount/releases/tag/v${value}` : '',
  }
}
