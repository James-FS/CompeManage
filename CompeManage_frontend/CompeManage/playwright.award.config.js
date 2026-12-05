import { defineConfig } from '@playwright/test'
import { localScenario } from './playwright.shared.js'

export default defineConfig(localScenario(5273), {
  testDir: './e2e/award',
  // The legacy import.spec.js expects whole-batch rejection. Partial import has its own suite.
  testMatch: [
    'partial-import.spec.js',
    'unified-import.spec.js',
    'unified-import-live.spec.js',
    'detail.spec.js',
    'export.spec.js',
    'student-declare.spec.js',
    'my-competition.spec.js',
    'audit.spec.js',
    'advisor.spec.js',
  ],
  outputDir: './test-results/award-workflow',
})
