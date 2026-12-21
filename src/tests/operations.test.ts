import { afterAll, beforeAll, beforeEach, describe, expect, it } from 'vitest'
import { setupServer } from 'msw/node'
import { handlers, resetDemo } from '../mocks/handlers'
import { authApi } from '../services/api/auth'
import { operationsApi } from '../services/api/operations'
import { workspaceApi } from '../services/api/workspace'
import type { ClusterFields } from '../contracts/operations'

const server = setupServer(...handlers)
const scope = { companyId: 'horizonte' }
const paging = { page: 1, pageSize: 100 }
const paulista = 'horizonte-loja-1'
const cambui = 'horizonte-loja-4'
const foreignStore = 'aurora-loja-1'
const input: ClusterFields = {
  name: 'Regional combinada',
  basis: 'region',
  description: 'Capital e interior',
  storeIds: [paulista, cambui],
}

beforeAll(() => server.listen({ onUnhandledRequest: 'error' }))
beforeEach(() => resetDemo(true))
afterAll(() => server.close())

describe('lojas e clusters', () => {
  it('atualiza vínculos em detalhe, filtros e dashboard, preservando os outros clusters', async () => {
    const before = await workspaceApi.store(scope, paulista)
    const created = await operationsApi.createCluster(scope, {
      ...input,
      storeIds: [...input.storeIds, paulista],
    })
    expect(created.storeIds).toEqual(input.storeIds)
    expect((await workspaceApi.store(scope, paulista)).clusterIds).toEqual([
      ...before.clusterIds,
      created.id,
    ])
    expect(
      (await workspaceApi.stores(scope, { ...paging, clusterId: created.id })).items.map(
        (store) => store.id,
      ),
    ).toEqual(input.storeIds)
    expect(
      (await workspaceApi.dashboard(scope, { days: 30, cluster: created.id })).metrics.stores.value,
    ).toBe(2)

    const updated = await operationsApi.updateCluster(scope, created.id, {
      ...input,
      revision: created.revision,
      storeIds: [cambui],
    })
    expect(updated.storeIds).toEqual([cambui])
    expect((await workspaceApi.store(scope, paulista)).clusterIds).toEqual(before.clusterIds)
    expect(
      (await workspaceApi.dashboard(scope, { days: 30, cluster: created.id })).metrics.stores.value,
    ).toBe(1)
  })

  it('preserva os vínculos ao editar os dados cadastrais de uma loja', async () => {
    const created = await operationsApi.createCluster(scope, input)
    const record = await workspaceApi.store(scope, paulista)
    const updated = await workspaceApi.saveStore(
      scope,
      { ...record, owner: 'Camila Duarte' },
      paulista,
    )
    expect(updated.owner).toBe('Camila Duarte')
    expect(updated.clusterIds).toContain(created.id)
  })

  it('rejeita lojas de outra empresa e alterações concorrentes sem modificar a composição', async () => {
    const created = await operationsApi.createCluster(scope, input)
    await expect(
      operationsApi.updateCluster(scope, created.id, {
        ...input,
        storeIds: [foreignStore],
        revision: created.revision,
      }),
    ).rejects.toMatchObject({ status: 422, code: 'INVALID_CLUSTER_STORES' })
    await operationsApi.updateCluster(scope, created.id, {
      ...input,
      storeIds: [paulista],
      revision: created.revision,
    })
    await expect(
      operationsApi.updateCluster(scope, created.id, { ...input, revision: created.revision }),
    ).rejects.toMatchObject({ status: 409, code: 'STALE_CLUSTER' })
    expect((await operationsApi.cluster(scope, created.id)).storeIds).toEqual([paulista])
    await expect(
      operationsApi.createCluster(scope, { ...input, name: '  REGIONAL COMBINADA ' }),
    ).rejects.toMatchObject({ status: 409, code: 'DUPLICATE_CLUSTER_NAME' })
  })

  it('limita consultas às lojas selecionadas e protege alterações do operador', async () => {
    await expect(
      workspaceApi.store({ ...scope, storeIds: [cambui] }, paulista),
    ).rejects.toMatchObject({ status: 404 })
    await expect(operationsApi.storeFixtures(scope, foreignStore, paging)).rejects.toMatchObject({
      status: 404,
    })
    await authApi.switchCompany('aurora')
    const operator = { companyId: 'aurora' }
    const clusters = await operationsApi.clusters(operator, paging)
    expect(clusters.items.every((cluster) => cluster.id.startsWith('aurora-'))).toBe(true)
    await expect(
      operationsApi.createCluster(operator, { ...input, storeIds: [foreignStore] }),
    ).rejects.toMatchObject({ status: 403 })
    await expect(operationsApi.cluster(operator, 'horizonte-urban')).rejects.toMatchObject({
      status: 404,
    })
  })

  it('consulta sortimento, equipamentos e indicadores a partir dos vínculos da loja', async () => {
    const [assortment, fixtures, executions, indicators] = await Promise.all([
      operationsApi.storeAssortment(scope, paulista, paging),
      operationsApi.storeFixtures(scope, paulista, paging),
      operationsApi.storeExecutions(scope, paulista, paging),
      operationsApi.storeIndicators(scope, paulista),
    ])
    expect(assortment.total).toBeGreaterThan(0)
    expect(indicators.activeSkus).toBe(assortment.items.filter((item) => item.active).length)
    expect(indicators.fixtures).toBe(fixtures.total)
    expect(indicators.completedExecutions).toBe(
      executions.items.filter((item) => item.status === 'done').length,
    )
    expect(indicators.pendingExecutions + indicators.completedExecutions).toBe(executions.total)
  })
})
