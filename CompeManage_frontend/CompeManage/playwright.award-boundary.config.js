import { defineConfig } from '@playwright/test'
import { localScenario } from './playwright.shared.js'

export default defineConfig(localScenario(5277, 'dev', 120_000), {
  testDir: './e2e/award-boundary',
  testMatch: /import-boundary\.spec\.js/,
  outputDir: './test-results/award-boundary',
  timeout: 180_000,
  use: { actionTimeout: 15_000 },
})
