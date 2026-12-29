import { existsSync } from 'node:fs'
import { join } from 'node:path'
import { chromium, defineConfig, devices } from '@playwright/test'

const executablePath = process.env.PLAYWRIGHT_EXECUTABLE_PATH
const edgeRoot = process.env['ProgramFiles(x86)']
const useInstalledEdge =
  !executablePath &&
  edgeRoot &&
  !existsSync(chromium.executablePath()) &&
  existsSync(join(edgeRoot, 'Microsoft', 'Edge', 'Application', 'msedge.exe'))

export default defineConfig({
  testDir: './e2e',
  fullyParallel: true,
  workers: 2,
  use: {
    ...devices['Desktop Chrome'],
    baseURL: 'http://127.0.0.1:4182',
    channel: useInstalledEdge ? 'msedge' : undefined,
    launchOptions: executablePath ? { executablePath } : undefined,
    trace: 'retain-on-failure',
  },
  projects: [
    { name: 'workspace', testIgnore: /login\.spec\.ts/ },
    { name: 'entrada', testMatch: /login\.spec\.ts/, use: { baseURL: 'http://127.0.0.1:4183' } },
  ],
  webServer: [
    {
      command: 'npm run dev -- --host 127.0.0.1 --port 4182 --strictPort',
      url: 'http://127.0.0.1:4182',
      env: { VITE_DEMO_AUTO_START: 'true' },
      reuseExistingServer: !process.env.CI,
    },
    {
      command: 'npm run dev -- --host 127.0.0.1 --port 4183 --strictPort',
      url: 'http://127.0.0.1:4183',
      env: { VITE_DEMO_AUTO_START: 'false' },
      reuseExistingServer: !process.env.CI,
    },
  ],
})
