import { defineConfig } from '@playwright/test'
import { previewRegression } from './playwright.shared.js'

// Use a dedicated preview instance so coverage loads the instrumented build.
export default defineConfig(previewRegression(5220, false), {
  outputDir: './test-results/coverage',
})
