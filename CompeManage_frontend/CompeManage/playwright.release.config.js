import { defineConfig } from '@playwright/test'
import { chromium, serial } from './playwright.shared.js'

export default defineConfig(serial, {
  testDir: './e2e/release',
  outputDir: './test-results/release',
  timeout: 60_000,
  use: {
    baseURL: process.env.E2E_BASE || 'http://localhost:5219',
    trace: 'retain-on-failure',
    ignoreHTTPSErrors: true,
  },
  projects: [chromium],
})
