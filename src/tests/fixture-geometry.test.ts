import { afterAll, beforeAll, beforeEach, expect, it } from 'vitest'
import { setupServer } from 'msw/node'
import { geometryError, newShelf, removeModuleAndCloseGap } from '../engine/fixture-geometry'
import { handlers, resetDemo } from '../mocks/handlers'
import { authApi } from '../services/api/auth'
import { operationsApi } from '../services/api/operations'
import type { StoreFixtureFields } from '../contracts/operations'

const server = setupServer(...handlers)
const scope = { companyId: 'horizonte' }
const model = 'horizonte-equipamento-1'
const store = 'horizonte-loja-1'
const anotherStore = 'horizonte-loja-4'
const paging = { page: 1, pageSize: 10 }
const allocation: StoreFixtureFields = {
  fixtureId: model,
  aisle: 'Corredor café',
  position: 'P-90',
  category: '',
  active: true,
}

beforeAll(() => server.listen({ onUnhandledRequest: 'error' }))
beforeEach(() => resetDemo(true))
afterAll(() => server.close())

it('gera a geometria inicial e permite prateleiras adjacentes com precisão de centésimos', async () => {
  const geometry = await operationsApi.fixtureGeometry(scope, model)
  const [module] = geometry.modules
  expect(geometry.configured).toBe(false)
  expect(module.shelves).toHaveLength((await operationsApi.fixture(scope, model)).shelfCount)
  expect(geometryError(geometry.dimensions, geometry.modules)).toBeNull()
  const shelf = newShelf({ ...module, shelves: [] }, 'a')!
  module.shelves = [
    { ...shelf, x: 0.1, width: 0.2 },
    { ...shelf, id: 'b', x: 0.3, width: 0.5 },
  ]
  expect(geometryError(geometry.dimensions, [module])).toBeNull()
  module.shelves[1].x = 0.29
  expect(geometryError(geometry.dimensions, [module])).toMatch(/sobrepõe/)
  module.shelves[1].elevation = module.height
  expect(geometryError(geometry.dimensions, [module])).toMatch(/limites/)
})

it('fecha o espaço ao excluir um módulo sem alterar as folgas entre os módulos seguintes', () => {
  const moduleAt = (id: string, x: number, width: number) => ({
    id,
    name: id,
    x,
    width,
    height: 1800,
    depth: 450,
    shelves: [],
  })
  const left = moduleAt('Esquerda', 0, 1300.15)
  const middle = moduleAt('Meio', 1320.15, 1200.25)
  const right = moduleAt('Direita', 2550.4, 1300.11)
  const fourth = moduleAt('Quarta', 3900.51, 1300)

  expect(removeModuleAndCloseGap([left, middle, right, fourth], middle.id)).toEqual([
    left,
    { ...right, x: 1300.15 },
    { ...fourth, x: 2650.26 },
  ])
  expect(removeModuleAndCloseGap([left, middle], left.id)).toEqual([{ ...middle, x: 0 }])
})

it('grava módulos, reprojeta a quantidade nas lojas e protege os limites e a revisão', async () => {
  await operationsApi.allocateFixture(scope, store, allocation)
  const initial = await operationsApi.fixtureGeometry(scope, model)
  const [first] = initial.modules
  const left = { ...first, width: 600, shelves: [] }
  const right = { ...left, id: 'module-right', name: 'Módulo direito', x: 600 }
  const shelf = newShelf(right, 'new-shelf')!
  await expect(
    operationsApi.saveFixtureGeometry(scope, model, {
      revision: initial.revision,
      modules: [left, { ...right, x: 599 }],
    }),
  ).rejects.toMatchObject({ status: 422, code: 'INVALID_FIXTURE_GEOMETRY' })
  const saved = await operationsApi.saveFixtureGeometry(scope, model, {
    revision: initial.revision,
    modules: [left, { ...right, shelves: [{ ...shelf, capacityKg: 25 }] }],
  })
  expect(saved.configured).toBe(true)
  expect(await operationsApi.fixtureGeometry(scope, model)).toEqual(saved)
  expect(await operationsApi.fixture(scope, model)).toMatchObject({
    shelfCount: 1,
    geometryConfigured: true,
  })
  expect(
    (await operationsApi.storeFixtures(scope, store, { ...paging, search: 'P-90' })).items[0]
      .shelfCount,
  ).toBe(1)
  await expect(operationsApi.saveFixtureGeometry(scope, model, initial)).rejects.toMatchObject({
    status: 409,
    code: 'STALE_FIXTURE_GEOMETRY',
  })
  const fixture = await operationsApi.fixture(scope, model)
  await expect(
    operationsApi.saveFixture(
      scope,
      { ...fixture, dimensions: { ...fixture.dimensions, width: 1199 } },
      model,
    ),
  ).rejects.toMatchObject({ status: 422, code: 'FIXTURE_DIMENSIONS_CONFLICT' })
  await operationsApi.saveFixture(
    scope,
    { ...fixture, name: 'Gôndola atualizada', shelfCount: 40 },
    model,
  )
  expect((await operationsApi.fixture(scope, model)).shelfCount).toBe(1)
  await expect(operationsApi.saveFixtureGeometry(scope, model, saved)).rejects.toMatchObject({
    status: 409,
    code: 'STALE_FIXTURE_GEOMETRY',
  })
})

it('permite alocar o mesmo modelo em lojas diferentes e protege a posição ativa e o indicador', async () => {
  const before = await operationsApi.storeIndicators(scope, store)
  const first = await operationsApi.allocateFixture(scope, store, allocation)
  await operationsApi.allocateFixture(scope, anotherStore, allocation)
  expect((await operationsApi.storeIndicators(scope, store)).fixtures).toBe(before.fixtures + 1)
  await expect(
    operationsApi.allocateFixture(scope, store, {
      ...allocation,
      aisle: 'corredor cafe',
      position: 'p-90',
    }),
  ).rejects.toMatchObject({ status: 409, code: 'DUPLICATE_FIXTURE_POSITION' })
  const inactive = await operationsApi.updateStoreFixture(scope, store, first.assignmentId, {
    ...allocation,
    active: false,
    revision: first.assignmentRevision,
  })
  expect(inactive).toMatchObject({ active: false, assignmentActive: false, modelActive: true })
  expect((await operationsApi.storeIndicators(scope, store)).fixtures).toBe(before.fixtures)
  await operationsApi.allocateFixture(scope, store, allocation)
  await expect(
    operationsApi.updateStoreFixture(scope, store, first.assignmentId, {
      ...allocation,
      revision: inactive.assignmentRevision,
    }),
  ).rejects.toMatchObject({ status: 409, code: 'DUPLICATE_FIXTURE_POSITION' })
  await expect(
    operationsApi.updateStoreFixture(scope, store, first.assignmentId, {
      ...allocation,
      revision: first.assignmentRevision,
    }),
  ).rejects.toMatchObject({ status: 409, code: 'STALE_FIXTURE_ASSIGNMENT' })
  const fixture = await operationsApi.fixture(scope, model)
  await operationsApi.saveFixture(scope, { ...fixture, active: false }, model)
  const query = await operationsApi.storeFixtures(scope, store, { ...paging, search: 'P-90' })
  expect(query.items).toContainEqual(
    expect.objectContaining({
      active: false,
      assignmentActive: true,
      modelActive: false,
    }),
  )
  expect((await operationsApi.storeIndicators(scope, store)).fixtures).toBe(before.fixtures)
  await expect(
    operationsApi.allocateFixture(scope, store, { ...allocation, position: 'P-91' }),
  ).rejects.toMatchObject({ status: 422, code: 'FIXTURE_UNAVAILABLE' })
})

it('respeita o escopo das lojas, a empresa ativa e permissões de escrita', async () => {
  await expect(
    operationsApi.allocateFixture({ ...scope, storeIds: [anotherStore] }, store, allocation),
  ).rejects.toMatchObject({ status: 404 })
  await expect(
    operationsApi.allocateFixture(scope, store, {
      ...allocation,
      fixtureId: 'aurora-equipamento-1',
    }),
  ).rejects.toMatchObject({ status: 422 })
  const current = await operationsApi.allocateFixture(scope, store, allocation)
  await expect(
    operationsApi.updateStoreFixture(scope, anotherStore, current.assignmentId, {
      ...allocation,
      revision: current.assignmentRevision,
    }),
  ).rejects.toMatchObject({ status: 404 })
  await authApi.switchCompany('aurora')
  const aurora = { companyId: 'aurora' }
  const auroraModel = 'aurora-equipamento-1'
  const geometry = await operationsApi.fixtureGeometry(aurora, auroraModel)
  await expect(operationsApi.fixtureGeometry(aurora, model)).rejects.toMatchObject({ status: 404 })
  await expect(
    operationsApi.saveFixtureGeometry(aurora, auroraModel, geometry),
  ).rejects.toMatchObject({ status: 403 })
  await expect(
    operationsApi.allocateFixture(aurora, 'aurora-loja-1', {
      ...allocation,
      fixtureId: auroraModel,
    }),
  ).rejects.toMatchObject({ status: 403 })
})
