import { defineConfig } from '@playwright/test'
import { localScenario } from './playwright.shared.js'

// The test backend needs 2025 data.
export default defineConfig(localScenario(5276, 'dev', 120_000), {
  testDir: './e2e/export-style',
  testMatch: /export-report\.spec\.js/,
  outputDir: './test-results/export-style',
  timeout: 150_000,
  use: { acceptDownloads: true, actionTimeout: 20_000 },
})
