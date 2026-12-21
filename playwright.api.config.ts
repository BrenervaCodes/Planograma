import { defineConfig } from '@playwright/test'
import base from './playwright.config'

// Testes e2e contra a API Go real (backend/). Requer o Postgres do backend no
// ar (`make -C backend up migrate`). Os testes compartilham o banco: rodam um por
// vez, e cada um recria os dados de demonstração antes de começar.
process.env.E2E_API = '1'

export default defineConfig({
  ...base,
  fullyParallel: false,
  workers: 1,
  use: { ...base.use, baseURL: 'http://127.0.0.1:4183' },
  webServer: [
    {
      command: 'make -C backend run-e2e',
      url: 'http://127.0.0.1:8080/api/health',
      reuseExistingServer: !process.env.CI,
      timeout: 120_000,
    },
    {
      command: 'npm run dev -- --host 127.0.0.1 --port 4183 --strictPort',
      url: 'http://127.0.0.1:4183',
      reuseExistingServer: !process.env.CI,
      env: { VITE_ENABLE_MOCKS: 'false' },
    },
  ],
})
