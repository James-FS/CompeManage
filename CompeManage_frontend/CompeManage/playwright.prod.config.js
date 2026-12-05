import { defineConfig } from '@playwright/test'
import { chromium, serial } from './playwright.shared.js'

export default defineConfig(serial, {
  testDir: './e2e',
  testMatch: '**/prod-*.spec.js',
  outputDir: './test-results/production',
  timeout: 60_000,
  use: {
    baseURL: 'https://xkjs.gzhu.edu.cn',
    trace: 'off',
    ignoreHTTPSErrors: true,
  },
  projects: [chromium],
})
