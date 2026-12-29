// SPDX-License-Identifier: Elastic-2.0
import { defineConfig } from '@playwright/test'
export default defineConfig({ testDir: './e2e', use: { actionTimeout: 5000 } })
