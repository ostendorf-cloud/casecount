// SPDX-License-Identifier: Elastic-2.0
import { defineConfig } from '@playwright/test'
export default defineConfig({
  testDir: './e2e',
  use: {
    actionTimeout: 5000,
    launchOptions: {
      env: { ...process.env, HOME: process.env.CASECOUNT_TEST_HOME || process.env.HOME } as Record<
        string,
        string
      >,
    },
  },
})
