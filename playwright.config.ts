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
  webServer: {
    command: 'npm run dev -- --host 127.0.0.1 --port 4182 --strictPort',
    url: 'http://127.0.0.1:4182',
    reuseExistingServer: !process.env.CI,
  },
})
