import { defineConfig } from '@playwright/test'
import base from './playwright.config'

// Testes e2e contra a API Go real (backend/). Requer o Postgres do backend no ar
// (`make -C backend up`). A API sobe com `make -C backend run-e2e`, em um banco
// próprio (planograma_e2e), porque cada teste recria os dados de demonstração.
// Os testes compartilham esse banco e por isso rodam um por vez.
//
// Portas e banco configuráveis para rodar mais de uma suíte ao mesmo tempo:
// E2E_API_PORT (8080), E2E_WEB_PORT (4183) e E2E_DB_NAME (planograma_e2e).
process.env.E2E_API = '1'
const apiPort = process.env.E2E_API_PORT ?? '8080'
const webPort = process.env.E2E_WEB_PORT ?? '4183'

export default defineConfig({
  ...base,
  projects: [{ name: 'api', testIgnore: /login\.spec\.ts/ }],
  fullyParallel: false,
  workers: 1,
  use: { ...base.use, baseURL: `http://127.0.0.1:${webPort}` },
  webServer: [
    {
      command: `make -C backend run-e2e E2E_API_PORT=${apiPort}`,
      url: `http://127.0.0.1:${apiPort}/api/health`,
      reuseExistingServer: !process.env.CI,
      timeout: 180_000,
    },
    {
      command: `npm run dev:web -- --port ${webPort} --strictPort`,
      url: `http://127.0.0.1:${webPort}`,
      reuseExistingServer: !process.env.CI,
      env: { VITE_ENABLE_MOCKS: 'false', API_PROXY_TARGET: `http://127.0.0.1:${apiPort}` },
    },
  ],
})
