import { afterAll, afterEach, beforeAll, beforeEach, describe, expect, it, vi } from 'vitest'
import { http, HttpResponse } from 'msw'
import { setupServer } from 'msw/node'
import { acceptSession, loadSession, queryClient, switchCompany } from '../app/providers/session'
import { makeSession } from '../mocks/data'
import { handlers, resetDemo } from '../mocks/handlers'
import { authApi } from '../services/api/auth'
import { workspaceApi } from '../services/api/workspace'
import { getMembership, useWorkspace } from '../stores/workspace'

const server = setupServer(...handlers)

beforeAll(() => server.listen({ onUnhandledRequest: 'error' }))
beforeEach(() => {
  resetDemo(true)
  acceptSession(makeSession())
})
afterEach(() => {
  server.resetHandlers()
  acceptSession(null)
})
afterAll(() => server.close())

describe('sessão e contexto', () => {
  it('limpa a seleção, interrompe a consulta anterior e remove o cache ao trocar de empresa', async () => {
    queryClient.setQueryData(['company', 'horizonte', 'example'], ['contexto anterior'])
    useWorkspace.getState().setStores(['horizonte-loja-1'])
    const canceled = vi.fn()
    const pending = queryClient
      .fetchQuery({
        queryKey: ['company', 'horizonte', 'pending'],
        queryFn: ({ signal }) =>
          new Promise((_, reject) => {
            signal.addEventListener(
              'abort',
              () => {
                canceled()
                reject(signal.reason)
              },
              { once: true },
            )
          }),
      })
      .catch(() => undefined)
    const switching = switchCompany('aurora')
    expect(useWorkspace.getState().phase).toBe('switching')
    await switching
    await pending
    expect(canceled).toHaveBeenCalledOnce()
    expect(useWorkspace.getState().storeIds).toEqual([])
    expect(queryClient.getQueryData(['company', 'horizonte', 'example'])).toBeUndefined()
    expect(getMembership(useWorkspace.getState().session)?.permissions).not.toContain('USER_MANAGE')
    const context = await workspaceApi.context({ companyId: 'aurora' })
    expect(context.stores.every((store) => store.id.startsWith('aurora-'))).toBe(true)
  })

  it('em caso de 401 durante uso, limpa a sessão e o cache', async () => {
    queryClient.setQueryData(['company', 'horizonte', 'example'], 1)
    resetDemo(false)
    await expect(workspaceApi.context({ companyId: 'horizonte' })).rejects.toMatchObject({
      status: 401,
    })
    expect(useWorkspace.getState()).toMatchObject({ phase: 'expired', session: null, storeIds: [] })
    expect(queryClient.getQueryCache().getAll()).toHaveLength(0)
  })

  it('trata indisponibilidade sem criar uma sessão fictícia', async () => {
    acceptSession(null)
    server.use(
      http.get('*/api/auth/session', () =>
        HttpResponse.json(
          { error: { code: 'UNAVAILABLE', message: 'Indisponível' } },
          { status: 503 },
        ),
      ),
    )
    await loadSession()
    expect(useWorkspace.getState()).toMatchObject({ phase: 'error', session: null })
  })

  it('rejeita solicitação de empresa fora da sessão autorizada no mock', async () => {
    await expect(authApi.switchCompany('outro')).rejects.toMatchObject({
      status: 403,
      code: 'FORBIDDEN',
    })
    expect(useWorkspace.getState().session?.activeCompanyId).toBe('horizonte')
  })
})
