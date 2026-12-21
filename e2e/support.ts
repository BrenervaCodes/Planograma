import { test as base, expect } from '@playwright/test'

// Os testes rodam em dois modos:
//   - padrão (playwright.config.ts): frontend com os mocks MSW e a sessão de
//     demonstração criada em memória;
//   - API real (playwright.api.config.ts, E2E_API=1): frontend sem mocks,
//     falando com a API Go. Antes de cada teste, os dados de demonstração são
//     recriados (POST /api/_dev/reset) e a gestora entra, como na sessão
//     automática do modo padrão.
const realApi = process.env.E2E_API === '1'

export const test = base.extend<{ demoSession: void }>({
  demoSession: [
    async ({ page }, use) => {
      if (realApi) {
        const reset = await page.request.post('/api/_dev/reset')
        expect(reset.status(), 'POST /api/_dev/reset (a API precisa de DEV_RESET=true)').toBe(204)
        const login = await page.request.post('/api/auth/login', {
          data: { email: 'mariana@demo.prateleira.test', password: 'Prateleira123!' },
        })
        expect(login.status(), 'login da demonstração').toBe(200)
      }
      await use()
    },
    { auto: true },
  ],
})

export { expect }
