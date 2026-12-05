import { defineConfig } from '@playwright/test'
import { localScenario } from './playwright.shared.js'

// The tests route API requests to fixtures.
export default defineConfig(localScenario(5283, 'preview'), {
  testDir: './e2e/competition',
  testMatch: 'college-manager.spec.js',
  outputDir: './test-results/college-manager',
})
