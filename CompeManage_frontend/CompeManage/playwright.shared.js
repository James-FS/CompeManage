import { devices } from '@playwright/test'

const desktopChrome = devices['Desktop Chrome']

export const chromium = { name: 'chromium', use: desktopChrome }

export const serial = {
  fullyParallel: false,
  retries: 0,
  workers: 1,
  reporter: 'list',
}

const regression = {
  testDir: './e2e',
  // Suites with separate seeding or deployment targets have their own entry points.
  testIgnore: [
    '**/prod-*.spec.js',
    '**/{award-boundary,export-style,flow,multi-college,release}/**',
  ],
  globalSetup: './e2e/global-setup.js',
  fullyParallel: true,
  forbidOnly: !!process.env.CI,
  retries: 1,
  workers: 2,
  reporter: 'html',
  use: { trace: 'on-first-retry' },
  projects: [chromium],
}

function bypassProxyForLoopback() {
  process.env.NO_PROXY = [process.env.NO_PROXY, 'localhost', '127.0.0.1', '::1']
    .filter(Boolean)
    .join(',')
}

export function localScenario(port, mode = 'dev', timeout = 60_000) {
  bypassProxyForLoopback()
  const url = `http://127.0.0.1:${port}`
  return {
    ...serial,
    use: { ...desktopChrome, baseURL: url, screenshot: 'only-on-failure' },
    webServer: {
      command: `npm run ${mode} -- --host 127.0.0.1 --port ${port} --strictPort`,
      url,
      reuseExistingServer: false,
      timeout,
    },
  }
}

export function previewRegression(port, reuseExistingServer) {
  bypassProxyForLoopback()
  const url = `http://localhost:${port}`
  return {
    ...regression,
    use: { ...regression.use, baseURL: url },
    webServer: {
      command: `npm run preview -- --port ${port} --strictPort`,
      url,
      reuseExistingServer,
      timeout: 120_000,
    },
  }
}
