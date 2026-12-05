import { defineConfig } from '@playwright/test'
import { previewRegression } from './playwright.shared.js'

export default defineConfig(previewRegression(5219, !process.env.CI))
