import { defineConfig } from '@playwright/test'
import { localScenario } from './playwright.shared.js'

export default defineConfig(localScenario(5275, 'dev', 120_000), {
  globalSetup: './e2e/multi-college/global-setup.js',
  testDir: './e2e/multi-college',
  testMatch: /parallel-import\.spec\.js/,
  outputDir: './test-results/multi-college',
  timeout: 180_000,
  expect: { timeout: 15_000 },
  use: { actionTimeout: 15_000 },
})
