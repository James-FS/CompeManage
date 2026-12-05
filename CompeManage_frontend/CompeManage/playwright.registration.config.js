import { defineConfig } from '@playwright/test'
import { localScenario } from './playwright.shared.js'

export default defineConfig(localScenario(5278), {
  testDir: './e2e/register',
  testMatch: 'participation.spec.js',
  outputDir: './test-results/registration',
})
