import { defineConfig } from '@playwright/test'
import { localScenario } from './playwright.shared.js'

export default defineConfig(localScenario(5274, 'dev', 120_000), {
  globalSetup: './e2e/global-setup-award-flow.js',
  testDir: './e2e/flow',
  testMatch: /award-fill-flow\.spec\.js/,
  outputDir: './test-results/award-flow',
  timeout: 120_000,
  use: { actionTimeout: 15_000 },
})
