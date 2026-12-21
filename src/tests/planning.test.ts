import { afterAll, beforeAll, beforeEach, expect, it } from 'vitest'
import { setupServer } from 'msw/node'
import type { FixtureModule } from '../contracts/fixture-geometry'
import type { Placement, ProjectFields } from '../contracts/planning'
import { draftBounds } from '../engine/fixture-geometry'
import {
  adjustPlacementsFacings,
  clampPlacementX,
  closePlacementGaps,
  insertShelfPlacement,
  insertShelfPlacements,
  layoutIssue,
  nextFreePlacement,
  orderPlacementsVisually,
  placementRectangle,
  reorderShelfPlacements,
  shelfIndex,
  setPlacementFacings,
  setPlacementsFacings,
  transferShelfPlacement,
  transferShelfPlacements,
} from '../engine/planogram'
import { handlers, resetDemo } from '../mocks/handlers'
import { authApi } from '../services/api/auth'
import { operationsApi } from '../services/api/operations'
import { planningApi } from '../services/api/planning'
import { workspaceApi } from '../services/api/workspace'

const server = setupServer(...handlers)
const scope = { companyId: 'horizonte' }
const store = 'horizonte-loja-1'
const otherStore = 'horizonte-loja-2'
const projectId = 'horizonte-projeto-1'
const paging = { page: 1, pageSize: 10 }
const project: ProjectFields = {
  name: 'Nova exposição sazonal',
  description: 'Área central',
  objective: 'Revisar frentes',
  owners: ['Mariana Costa'],
  category: 'Refrigerantes',
  storeIds: [store],
  clusterIds: ['horizonte-urban'],
  status: 'planned',
  priority: 'high',
  startDate: '2026-12-16',
  dueDate: '2026-12-31',
}

beforeAll(() => server.listen({ onUnhandledRequest: 'error' }))
beforeEach(() => resetDemo(true))
afterAll(() => server.close())

async function newDraft() {
  const equipment = (
    await operationsApi.storeFixtures(scope, store, {
      ...paging,
      status: 'active',
      geometry: 'configured',
    })
  ).items[0]
  const draft = await planningApi.createDraft(scope, {
    name: 'Exposição de dezembro',
    projectId,
    storeId: store,
    assignmentId: equipment.assignmentId,
  })
  return { draft, equipment }
}

it('copia a revisão da loja de referência para a loja de destino e mantém as duas disposições independentes', async () => {
  const category = 'Refrigerantes'
  expect(await planningApi.categories(scope)).toContain(category)
  expect((await planningApi.references(scope, store, category, paging)).total).toBe(0)
  const [reference] = (await planningApi.references(scope, otherStore, category, paging)).items
  const source = await planningApi.draft(scope, reference.id)
  const input = {
    name: 'Cópia para Paulista',
    storeId: store,
    category,
    origin: {
      kind: 'copy' as const,
      storeId: otherStore,
      planogramId: reference.id,
      revision: reference.revision,
    },
  }
  await expect(
    planningApi.createDraft(scope, {
      ...input,
      origin: { ...input.origin, revision: reference.revision + 1 },
    }),
  ).rejects.toMatchObject({ code: 'STALE_REFERENCE' })
  await expect(
    planningApi.createDraft({ ...scope, storeIds: [store] }, input),
  ).rejects.toMatchObject({ code: 'REFERENCE_NOT_FOUND' })
  const result = await planningApi.createDraft(scope, input)
  expect(result.planogram).toMatchObject({ storeIds: [store], status: 'draft', category })
  expect(result.document.source).toEqual(input.origin)
  expect(result.document.equipment.assignmentId).toBeUndefined()
  expect(result.document.equipment.geometry.modules).toEqual(
    source.document.equipment.geometry.modules,
  )
  const [placement] = result.document.placements
  expect(placement.product).toEqual(source.document.placements[0].product)
  expect(placement.id).not.toBe(source.document.placements[0].id)

  const { dimensions, modules } = result.document.equipment.geometry
  const saved = await planningApi.saveDraft(scope, result.planogram.id, {
    revision: result.document.revision,
    geometry: { dimensions: { ...dimensions, width: dimensions.width + 20 }, modules },
    placements: [{ ...placement, facings: 1 }],
  })
  expect(saved.document.placements[0].facings).toBe(1)
  expect(await planningApi.draft(scope, reference.id)).toEqual(source)
})

it('começa com uma gôndola padrão e grava a estrutura alterada no editor', async () => {
  const fields = {
    name: 'Modelo vazio',
    category: 'Cafés',
    storeId: store,
    origin: { kind: 'blank' as const },
  }
  await expect(
    planningApi.createDraft(scope, { ...fields, category: 'Categoria avulsa' }),
  ).rejects.toMatchObject({ code: 'INVALID_DRAFT_CATEGORY' })
  const { planogram, document } = await planningApi.createDraft(scope, fields)
  expect(document.placements).toEqual([])
  expect(document.equipment.geometry.modules).toHaveLength(1)
  expect(document.equipment.geometry.modules[0]).toMatchObject({ name: 'Módulo 1', width: 1300 })
  expect(document.equipment.geometry.modules[0].shelves).toHaveLength(5)
  const dimensions = { width: 1000, height: 1800, depth: 450 }
  const modules: FixtureModule[] = [
    {
      ...dimensions,
      id: 'm1',
      name: 'Módulo 1',
      x: 0,
      shelves: [
        {
          id: 'p1',
          name: 'Prateleira 1',
          width: 1000,
          depth: 400,
          thickness: 20,
          capacityKg: null,
          x: 0,
          elevation: 300,
        },
      ],
    },
  ]
  const placements = [
    {
      id: 'exposicao',
      productId: 'horizonte-produto-201',
      shelfId: 'p1',
      rotation: 0 as const,
      x: 0,
      facings: 1,
      rows: 1,
      stacks: 1,
    },
  ]
  const saved = await planningApi.saveDraft(scope, planogram.id, {
    revision: document.revision,
    geometry: { dimensions, modules },
    placements,
  })
  expect(saved.document.equipment.geometry.modules).toEqual(modules)
  await expect(
    planningApi.saveDraft(scope, planogram.id, {
      revision: saved.document.revision,
      placements,
      geometry: { dimensions, modules: [] },
    }),
  ).rejects.toMatchObject({ code: 'INVALID_DRAFT_LAYOUT' })
  expect(await planningApi.draft(scope, planogram.id)).toEqual(saved)
})

it('duplica e exclui um planograma existente respeitando a loja e a revisão', async () => {
  const sourceId = 'horizonte-planograma-edicao'
  const source = await planningApi.draft(scope, sourceId)
  const input = { name: 'Cópia de Cafés', revision: source.document.revision }
  await expect(
    planningApi.duplicateDraft({ ...scope, storeIds: [otherStore] }, sourceId, input),
  ).rejects.toMatchObject({ status: 404 })
  await expect(
    planningApi.duplicateDraft(scope, sourceId, { ...input, revision: input.revision + 1 }),
  ).rejects.toMatchObject({ code: 'STALE_DRAFT' })
  const copy = await planningApi.duplicateDraft(scope, sourceId, input)
  expect(copy.planogram).toMatchObject({
    name: input.name,
    storeIds: [store],
    status: 'draft',
    version: 1,
  })
  expect(copy.document.placements[0]).toMatchObject({
    product: source.document.placements[0].product,
  })
  expect(copy.document.placements[0].id).not.toBe(source.document.placements[0].id)
  await expect(
    planningApi.deleteDraft(scope, copy.planogram.id, copy.document.revision + 1),
  ).rejects.toMatchObject({ code: 'STALE_DRAFT' })
  await planningApi.deleteDraft(scope, copy.planogram.id, copy.document.revision)
  await expect(planningApi.draft(scope, copy.planogram.id)).rejects.toMatchObject({ status: 404 })
  expect(await planningApi.draft(scope, sourceId)).toEqual(source)
  const next = await planningApi.duplicateDraft(scope, sourceId, input)
  expect(next.planogram.code).not.toBe(copy.planogram.code)
})

it('grava um planograma com 41 gôndolas e área calculada a partir da estrutura', async () => {
  const source = await planningApi.draft(scope, 'horizonte-planograma-edicao')
  const [model] = source.document.equipment.geometry.modules
  const modules = Array.from({ length: 41 }, (_, index) => ({
    ...model,
    id: `module-${index}`,
    x: index * model.width,
    shelves: model.shelves.map((shelf) => ({ ...shelf, id: `${shelf.id}-${index}` })),
  }))
  const geometry = { dimensions: draftBounds(modules), modules }
  const result = await planningApi.saveDraft(scope, source.planogram.id, {
    revision: source.document.revision,
    geometry,
    placements: [],
  })
  expect(result.document.equipment.geometry).toMatchObject(geometry)
  expect(result.document.equipment.geometry.dimensions.width).toBe(53300)
})

it('cadastra, filtra e versiona projetos usando referências da empresa', async () => {
  await expect(
    planningApi.createProject(scope, { ...project, dueDate: '2026-12-01' }),
  ).rejects.toMatchObject({ code: 'INVALID_PROJECT_DATES' })
  await expect(
    planningApi.createProject(scope, { ...project, storeIds: ['aurora-loja-1'] }),
  ).rejects.toMatchObject({ code: 'INVALID_PROJECT_REFERENCES' })
  const saved = await planningApi.createProject(scope, project)
  expect(saved.revision).toBe(1)
  expect(
    (await planningApi.projects(scope, { ...paging, search: 'exposicao sazonal' })).items,
  ).toEqual([saved])
  await expect(
    planningApi.project({ ...scope, storeIds: [otherStore] }, saved.id),
  ).rejects.toMatchObject({ status: 404 })
  const changed = await planningApi.updateProject(scope, saved.id, {
    ...saved,
    status: 'in_progress',
  })
  expect(changed.revision).toBe(2)
  await expect(planningApi.updateProject(scope, saved.id, saved)).rejects.toMatchObject({
    code: 'STALE_PROJECT',
  })
})

it('usa uma alocação ativa da loja e conserva a geometria original do rascunho', async () => {
  const { draft, equipment } = await newDraft()
  const create = {
    name: 'Outro rascunho',
    projectId,
    storeId: store,
    assignmentId: equipment.assignmentId,
  }
  const unconfigured = (await operationsApi.storeFixtures(scope, store, paging)).items.find(
    (item) => !item.geometryConfigured,
  )!
  await expect(
    planningApi.createDraft(scope, { ...create, assignmentId: unconfigured.assignmentId }),
  ).rejects.toMatchObject({ code: 'INVALID_DRAFT_EQUIPMENT' })
  await expect(
    planningApi.createDraft(scope, { ...create, storeId: otherStore }),
  ).rejects.toMatchObject({ code: 'INVALID_DRAFT_EQUIPMENT' })
  await expect(
    planningApi.createDraft({ ...scope, storeIds: [otherStore] }, create),
  ).rejects.toMatchObject({ code: 'INVALID_DRAFT_STORE' })
  expect((await workspaceApi.planograms(scope, { ...paging, projectId })).items).toEqual([
    draft.planogram,
  ])

  const original = draft.document.equipment.geometry
  const geometry = await operationsApi.fixtureGeometry(scope, equipment.id)
  await operationsApi.saveFixtureGeometry(scope, equipment.id, {
    ...geometry,
    modules: geometry.modules.map((module) => ({ ...module, name: 'Módulo renovado' })),
  })
  expect((await planningApi.draft(scope, draft.planogram.id)).document.equipment.geometry).toEqual(
    original,
  )
  const updated = await planningApi.saveDraft(scope, draft.planogram.id, {
    revision: draft.document.revision,
    placements: [],
    geometry: {
      dimensions: original.dimensions,
      modules: original.modules.map((module) => ({ ...module, name: 'Gôndola da exposição' })),
    },
  })
  expect(updated.document.equipment.assignmentId).toBe(equipment.assignmentId)
  expect(updated.document.equipment.geometry.modules[0].name).toBe('Gôndola da exposição')
  expect((await operationsApi.fixtureGeometry(scope, equipment.id)).modules[0].name).toBe(
    'Módulo renovado',
  )
  const current = await planningApi.project(scope, projectId)
  await expect(
    planningApi.updateProject(scope, projectId, { ...current, storeIds: [otherStore] }),
  ).rejects.toMatchObject({ code: 'PROJECT_STORE_IN_USE' })
  await planningApi.updateProject(scope, projectId, { ...current, status: 'archived' })
  await expect(
    planningApi.saveDraft(scope, draft.planogram.id, { revision: 1, placements: [] }),
  ).rejects.toMatchObject({ code: 'DRAFT_READ_ONLY' })
})

it('valida e salva exposições com revisão e dimensões de produto registradas', async () => {
  const { draft } = await newDraft()
  const product = await operationsApi.product(scope, 'horizonte-produto-101')
  const [shelf] = draft.document.equipment.geometry.modules[0].shelves
  const fields = {
    id: 'placement-a',
    productId: product.id,
    shelfId: shelf.id,
    x: 0,
    rotation: 0 as const,
    facings: 2,
    rows: 1,
    stacks: 1,
  }
  const invalid = { revision: 1, placements: [fields, { ...fields, id: 'placement-b', x: 1 }] }
  await expect(planningApi.saveDraft(scope, draft.planogram.id, invalid)).rejects.toMatchObject({
    code: 'INVALID_DRAFT_LAYOUT',
  })
  const first = await planningApi.saveDraft(scope, draft.planogram.id, {
    revision: 1,
    placements: [fields],
  })
  expect(first.document.placements[0].product.dimensions).toEqual(product.dimensions)
  await expect(
    planningApi.saveDraft(scope, draft.planogram.id, { revision: 1, placements: [] }),
  ).rejects.toMatchObject({ code: 'STALE_DRAFT' })
  await operationsApi.saveProduct(
    scope,
    { ...product, active: false, dimensions: { width: 900, height: 900, depth: 900 } },
    product.id,
  )
  const second = await planningApi.saveDraft(scope, draft.planogram.id, {
    revision: 2,
    placements: [{ ...fields, x: 10 }],
  })
  expect(second.document.placements[0].product.dimensions).toEqual(product.dimensions)
  expect(second.document.revision).toBe(3)
  expect(await planningApi.draft(scope, draft.planogram.id)).toEqual(second)
})

it('impede o acesso a rascunhos fora da loja selecionada e à operação sem permissão', async () => {
  const { draft } = await newDraft()
  await expect(
    planningApi.draft({ ...scope, storeIds: [otherStore] }, draft.planogram.id),
  ).rejects.toMatchObject({ status: 404 })
  await authApi.switchCompany('aurora')
  const aurora = { companyId: 'aurora' }
  await expect(planningApi.projects(aurora, paging)).rejects.toMatchObject({ status: 403 })
  await expect(
    planningApi.saveDraft(aurora, draft.planogram.id, { revision: 1, placements: [] }),
  ).rejects.toMatchObject({ status: 403 })
  await expect(planningApi.project(scope, projectId)).rejects.toMatchObject({ status: 403 })
})

it('calcula coordenadas, rotação, espaço livre e colisões com precisão decimal', () => {
  const shelf = {
    id: 'lower',
    name: 'Inferior',
    x: 5,
    elevation: 10,
    thickness: 2,
    depth: 50,
    width: 200,
    capacityKg: null,
  }
  const module: FixtureModule = {
    id: 'module',
    name: 'Módulo',
    x: 10,
    width: 240,
    height: 240,
    depth: 100,
    shelves: [shelf, { ...shelf, id: 'upper', x: 50, width: 150, elevation: 90 }],
  }
  const shelves = shelfIndex([module])
  const placement: Placement = {
    id: 'a',
    productId: 'product',
    shelfId: shelf.id,
    x: 0.1,
    facings: 1,
    rows: 1,
    stacks: 1,
    rotation: 0,
    product: { sku: 'P-01', name: 'Caixa', dimensions: { width: 30.2, height: 40, depth: 20.5 } },
  }
  expect(placementRectangle(placement, shelves.get(shelf.id)!)).toEqual({
    left: 15.1,
    bottom: 12,
    width: 30.2,
    height: 40,
    depth: 20.5,
  })
  expect(layoutIssue(shelves, [placement, { ...placement, id: 'b', x: 30.3 }])).toBeNull()
  expect(layoutIssue(shelves, [placement, { ...placement, id: 'b', x: 30.29 }])).toMatch(/sobrepõe/)
  expect(layoutIssue(shelves, [{ ...placement, x: 50, stacks: 2 }])).toMatch(/altura/)
  expect(layoutIssue(shelves, [{ ...placement, x: 190 }])).toMatch(/largura/)
  expect(layoutIssue(shelves, [{ ...placement, rotation: 90, rows: 2 }])).toMatch(/profundidade/)
  expect(nextFreePlacement(shelves, [placement], { ...placement, id: 'b' })?.x).toBe(30.3)
  expect(clampPlacementX(placement, shelf, -10)).toBe(0)
  expect(clampPlacementX(placement, shelf, 200)).toBe(169.8)
  expect(clampPlacementX({ ...placement, facings: 2, rotation: 90 }, shelf, 200)).toBe(159)
})

it('fecha os espaços da prateleira de origem ao excluir ou transferir exposições', () => {
  const left: Placement = {
    id: 'left',
    productId: 'product',
    shelfId: 'source',
    x: 8.1,
    facings: 2,
    rows: 1,
    stacks: 1,
    rotation: 0,
    product: { sku: 'P-01', name: 'Caixa', dimensions: { width: 30.2, height: 40, depth: 20.5 } },
  }
  const middle = { ...left, id: 'middle', x: 75, rotation: 90 as const, facings: 3 }
  const right = { ...left, id: 'right', x: 150, facings: 1, copiedFrom: 'saved-placement' }
  const last = { ...right, id: 'last', x: 210 }
  const otherShelf = { ...left, id: 'other', shelfId: 'destination', x: 0 }
  const previous = [last, middle, otherShelf, left, right]
  const original = structuredClone(previous)

  const removed = closePlacementGaps(
    previous,
    previous.filter((item) => item.id !== middle.id),
  )
  expect(removed).toEqual([{ ...last, x: 98.7 }, otherShelf, left, { ...right, x: 68.5 }])
  expect(removed[1]).toBe(otherShelf)
  expect(removed[2]).toBe(left)
  const moved = { ...middle, shelfId: 'destination', x: 60.4 }
  expect(
    closePlacementGaps(
      previous,
      previous.map((item) => (item.id === middle.id ? moved : item)),
    ),
  ).toEqual([removed[0], moved, otherShelf, left, removed[3]])

  const firstRemoved = closePlacementGaps(
    previous,
    previous.filter((item) => item.id !== left.id),
  )
  expect(firstRemoved.map((item) => [item.id, item.x])).toEqual([
    ['last', 91.7],
    ['middle', 0],
    ['other', 0],
    ['right', 61.5],
  ])
  const lastRemoved = previous.filter((item) => item.id !== last.id)
  expect(closePlacementGaps(previous, lastRemoved)).toEqual(lastRemoved)
  const shiftedOnSameShelf = previous.map((item) =>
    item.id === middle.id ? { ...item, x: 80 } : item,
  )
  expect(closePlacementGaps(previous, shiftedOnSameShelf)).toEqual(shiftedOnSameShelf)
  expect(previous).toEqual(original)
})

it('fecha vários vãos em várias prateleiras ao excluir um grupo e preserva os restantes', () => {
  const left: Placement = {
    id: 'left',
    productId: 'product',
    shelfId: 'source',
    x: 8.1,
    facings: 2,
    rows: 1,
    stacks: 1,
    rotation: 0,
    product: { sku: 'P-01', name: 'Caixa', dimensions: { width: 30.2, height: 40, depth: 20.5 } },
  }
  const middle = { ...left, id: 'middle', x: 75, rotation: 90 as const, facings: 3 }
  const right = { ...left, id: 'right', x: 150, facings: 1 }
  const last = { ...right, id: 'last', x: 210, copiedFrom: 'saved' }
  const upperLeft = { ...right, id: 'upper-left', shelfId: 'upper', x: 0 }
  const upperMiddle = { ...middle, id: 'upper-middle', shelfId: 'upper', x: 30.2 }
  const upperLast = { ...last, id: 'upper-last', shelfId: 'upper', x: 91.7 }
  const untouched = { ...right, id: 'untouched', shelfId: 'other', x: 15 }
  const previous = [last, upperLast, middle, untouched, upperMiddle, right, upperLeft, left]
  const snapshot = structuredClone(previous)
  const ids = new Set([left.id, right.id, upperLeft.id])
  const removed = closePlacementGaps(
    previous,
    previous.filter((item) => !ids.has(item.id)),
  )
  expect(removed).toEqual([
    { ...last, x: 61.5 },
    { ...upperLast, x: 61.5 },
    { ...middle, x: 0 },
    untouched,
    { ...upperMiddle, x: 0 },
  ])
  expect(removed[3]).toBe(untouched)
  expect(new Set(removed.map((item) => item.id)).size).toBe(previous.length - ids.size)
  expect(closePlacementGaps(previous, removed)).toEqual(removed)
  expect(closePlacementGaps(previous, [])).toEqual([])
  expect(previous).toEqual(snapshot)
})

it('define frentes preservando a posição e reajusta os vizinhos com precisão decimal', () => {
  const left: Placement = {
    id: 'left',
    productId: 'product',
    shelfId: 'source',
    x: 8.1,
    facings: 2,
    rows: 1,
    stacks: 1,
    rotation: 0,
    product: { sku: 'P-01', name: 'Caixa', dimensions: { width: 30.2, height: 40, depth: 20.5 } },
  }
  const middle = { ...left, id: 'middle', x: 75, rotation: 90 as const, facings: 3 }
  const right = { ...left, id: 'right', x: 150, facings: 1, copiedFrom: 'saved' }
  const last = { ...right, id: 'last', x: 210 }
  const other = { ...left, id: 'other', shelfId: 'other', x: 15 }
  const previous = [right, other, middle, last, left]
  const snapshot = structuredClone(previous)
  const enlarged = setPlacementFacings(previous, middle.id, 5)
  expect(enlarged).toEqual([
    { ...right, x: 177.5 },
    other,
    { ...middle, facings: 5 },
    { ...last, x: 207.7 },
    left,
  ])
  expect(enlarged[1]).toBe(other)
  expect(enlarged[4]).toBe(left)
  expect(setPlacementFacings(enlarged, middle.id, 1)).toEqual([
    { ...right, x: 95.5 },
    other,
    { ...middle, facings: 1 },
    { ...last, x: 125.7 },
    left,
  ])
  const shelf = {
    id: 'source',
    name: 'Base',
    x: 0,
    elevation: 0,
    thickness: 2,
    width: 250,
    depth: 80,
    capacityKg: null,
  }
  const module: FixtureModule = {
    id: 'module',
    name: 'Módulo',
    x: 0,
    width: 250,
    height: 200,
    depth: 80,
    shelves: [shelf],
  }
  const row = enlarged.filter((item) => item.shelfId === 'source')
  expect(layoutIssue(shelfIndex([module]), row)).toBeNull()
  expect(
    layoutIssue(shelfIndex([{ ...module, shelves: [{ ...shelf, width: 230 }] }]), row),
  ).toMatch(/largura/)
  for (const value of [0, 101, 1.5, Number.NaN])
    expect(setPlacementFacings(previous, middle.id, value)).toBe(previous)
  expect(setPlacementFacings(previous, middle.id, middle.facings)).toBe(previous)
  expect(setPlacementFacings(previous, 'missing', 3)).toBe(previous)
  expect(previous).toEqual(snapshot)
})

it('define frentes em grupo calculando a disposição final de todas as prateleiras', () => {
  const first: Placement = {
    id: 'first',
    productId: 'product',
    shelfId: 'source',
    x: 8.1,
    facings: 1,
    rows: 1,
    stacks: 1,
    rotation: 0,
    product: { sku: 'P-01', name: 'Caixa', dimensions: { width: 30.2, height: 40, depth: 20.5 } },
  }
  const middle = { ...first, id: 'middle', x: 38.3, facings: 2 }
  const rotated = {
    ...first,
    id: 'rotated',
    x: 98.7,
    facings: 9,
    rotation: 90 as const,
    copiedFrom: 'saved',
  }
  const last = { ...first, id: 'last', x: 283.2 }
  const prefix = { ...first, id: 'prefix', shelfId: 'upper', x: 5 }
  const upper = { ...first, id: 'upper-item', shelfId: 'upper', x: 40, facings: 2 }
  const upperLast = { ...first, id: 'upper-last', shelfId: 'upper', x: 100.4 }
  const untouched = { ...first, id: 'untouched', shelfId: 'other', x: 11 }
  const previous = [last, upperLast, rotated, untouched, prefix, first, upper, middle]
  const snapshot = structuredClone(previous)
  const ids = [upper.id, rotated.id, first.id]
  const next = setPlacementsFacings(previous, ids, 3)
  expect(next).toEqual([
    { ...last, x: 220.6 },
    { ...upperLast, x: 130.6 },
    { ...rotated, x: 159.1, facings: 3 },
    untouched,
    prefix,
    { ...first, facings: 3 },
    { ...upper, facings: 3 },
    { ...middle, x: 98.7 },
  ])
  expect(next[3]).toBe(untouched)
  expect(next[4]).toBe(prefix)
  expect(setPlacementsFacings(previous, [...ids].reverse(), 3)).toEqual(next)
  expect(setPlacementsFacings(next, ids, 3)).toBe(next)
  const shelf = {
    id: 'source',
    name: 'Base',
    x: 0,
    elevation: 0,
    thickness: 2,
    width: 320,
    depth: 80,
    capacityKg: null,
  }
  const module: FixtureModule = {
    id: 'module',
    name: 'Módulo',
    x: 0,
    width: 320,
    height: 300,
    depth: 80,
    shelves: [
      shelf,
      { ...shelf, id: 'upper', elevation: 100 },
      { ...shelf, id: 'other', elevation: 200 },
    ],
  }
  const shelves = shelfIndex([module])
  expect(layoutIssue(shelves, previous)).toBeNull()
  expect(layoutIssue(shelves, setPlacementFacings(previous, first.id, 3))).toMatch(/largura/)
  expect(layoutIssue(shelves, next)).toBeNull()
  expect(layoutIssue(shelves, setPlacementsFacings(previous, ids, 9))).toMatch(/largura/)
  expect(setPlacementsFacings(previous, [first.id, 'missing'], 3)).toBe(previous)
  expect(setPlacementsFacings(previous, [first.id, first.id], 3)).toBe(previous)
  expect(setPlacementsFacings(previous, [], 3)).toBe(previous)
  expect(new Set(next.map((item) => item.id)).size).toBe(previous.length)
  expect(previous).toEqual(snapshot)
})

it('ajusta frentes relativas por produto, conserva diferenças e respeita os limites', () => {
  const first: Placement = {
    id: 'first',
    productId: 'product',
    shelfId: 'source',
    x: 8.1,
    facings: 1,
    rows: 1,
    stacks: 1,
    rotation: 0,
    product: { sku: 'P-01', name: 'Caixa', dimensions: { width: 30.2, height: 40, depth: 20.5 } },
  }
  const middle = { ...first, id: 'middle', x: 38.3, facings: 2 }
  const rotated = {
    ...first,
    id: 'rotated',
    x: 98.7,
    facings: 3,
    rotation: 90 as const,
    copiedFrom: 'saved',
  }
  const last = { ...first, id: 'last', x: 160.2 }
  const upper = { ...first, id: 'upper-item', shelfId: 'upper', x: 0, facings: 2 }
  const upperLast = { ...first, id: 'upper-last', shelfId: 'upper', x: 60.4 }
  const untouched = { ...first, id: 'untouched', shelfId: 'other', x: 11 }
  const previous = [last, rotated, upperLast, untouched, first, upper, middle]
  const snapshot = structuredClone(previous)
  const ids = [upper.id, rotated.id, first.id]
  const enlarged = adjustPlacementsFacings(previous, ids, 1)
  expect(enlarged).toEqual([
    { ...last, x: 210.9 },
    { ...rotated, facings: 4, x: 128.9 },
    { ...upperLast, x: 90.6 },
    untouched,
    { ...first, facings: 2 },
    { ...upper, facings: 3 },
    { ...middle, x: 68.5 },
  ])
  expect(adjustPlacementsFacings(enlarged, ids, -1)).toEqual(previous)
  expect(adjustPlacementsFacings(previous, [...ids].reverse(), 1)).toEqual(enlarged)
  const reduced = adjustPlacementsFacings(previous, ids, -1)
  expect(reduced).toEqual([
    { ...last, x: 139.7 },
    { ...rotated, facings: 2 },
    { ...upperLast, x: 30.2 },
    untouched,
    first,
    { ...upper, facings: 1 },
    middle,
  ])
  expect(reduced[4]).toBe(first)
  expect(reduced[6]).toBe(middle)
  const tiny = {
    ...first,
    id: 'tiny',
    x: 0,
    facings: 100,
    product: { ...first.product, dimensions: { width: 1, height: 1, depth: 1 } },
  }
  const maximum = [tiny]
  expect(adjustPlacementsFacings(maximum, [tiny.id], 1)).toBe(maximum)
  expect(adjustPlacementsFacings([tiny], [tiny.id], -1)[0].facings).toBe(99)
  expect(adjustPlacementsFacings(previous, [first.id], -1)).toBe(previous)
  expect(adjustPlacementsFacings(previous, [first.id, 'missing'], 1)).toBe(previous)
  expect(adjustPlacementsFacings(previous, [first.id, first.id], 1)).toBe(previous)
  expect(previous).toEqual(snapshot)
})

it('reordena exposições com frentes e rotação em uma prateleira cheia', () => {
  const left: Placement = {
    id: 'left',
    productId: 'product',
    shelfId: 'source',
    x: 0,
    facings: 2,
    rows: 1,
    stacks: 1,
    rotation: 0,
    product: { sku: 'P-01', name: 'Caixa', dimensions: { width: 30.2, height: 40, depth: 20.5 } },
  }
  const middle = { ...left, id: 'middle', x: 60.4, rotation: 90 as const, facings: 3 }
  const right = { ...left, id: 'right', x: 121.9, facings: 1, copiedFrom: 'saved' }
  const other = { ...left, id: 'other', shelfId: 'destination', x: 15 }
  const placements = [right, other, left, middle]
  const original = structuredClone(placements)
  const first = reorderShelfPlacements(placements, middle.id, 0)
  expect(first).toEqual([{ ...right, x: 121.9 }, other, { ...left, x: 61.5 }, { ...middle, x: 0 }])
  expect(first[1]).toBe(other)
  const last = reorderShelfPlacements(placements, left.id, 2)
  expect(last).toEqual([{ ...right, x: 61.5 }, other, { ...left, x: 91.7 }, { ...middle, x: 0 }])
  expect(reorderShelfPlacements(placements, middle.id, 1)).toBe(placements)
  expect(reorderShelfPlacements(placements, 'missing', 0)).toBe(placements)
  expect(placements).toEqual(original)

  const shelf = {
    id: 'source',
    name: 'Base',
    x: 0,
    elevation: 0,
    thickness: 2,
    width: 152.1,
    depth: 80,
    capacityKg: null,
  }
  const module: FixtureModule = {
    id: 'module',
    name: 'Módulo',
    x: 0,
    width: 152.1,
    height: 200,
    depth: 80,
    shelves: [shelf],
  }
  const shelves = shelfIndex([module])
  expect(
    layoutIssue(
      shelves,
      first.filter((item) => item.shelfId === shelf.id),
    ),
  ).toBeNull()
  expect(
    layoutIssue(
      shelves,
      last.filter((item) => item.shelfId === shelf.id),
    ),
  ).toBeNull()

  const partialUpper = { ...shelf, id: 'upper', x: 40, width: 112.1, elevation: 80 }
  const tall = {
    ...left,
    facings: 1,
    product: { ...left.product, dimensions: { ...left.product.dimensions, height: 100 } },
  }
  const short = { ...right, x: 30.2 }
  const staggered = shelfIndex([{ ...module, shelves: [shelf, partialUpper] }])
  expect(layoutIssue(staggered, [tall, short])).toBeNull()
  expect(layoutIssue(staggered, reorderShelfPlacements([tall, short], tall.id, 1))).toMatch(
    /altura/,
  )
})

it('insere uma exposição entre vizinhos e valida o espaço de toda a prateleira', () => {
  const left: Placement = {
    id: 'left',
    productId: 'product',
    shelfId: 'target',
    x: 0,
    facings: 2,
    rows: 1,
    stacks: 1,
    rotation: 0,
    product: { sku: 'P-01', name: 'Caixa', dimensions: { width: 30.2, height: 40, depth: 20.5 } },
  }
  const right = { ...left, id: 'right', x: 60.4, facings: 1, copiedFrom: 'saved' }
  const other = { ...left, id: 'other', shelfId: 'other-shelf', x: 15 }
  const candidate = { ...left, id: 'new', facings: 1, rotation: 90 as const }
  const previous = [right, other, left]
  const snapshot = structuredClone(previous)
  const inserted = insertShelfPlacement(previous, candidate, 1)
  expect(inserted).toEqual([{ ...right, x: 80.9 }, other, left, { ...candidate, x: 60.4 }])
  expect(inserted[1]).toBe(other)
  expect(insertShelfPlacement(previous, candidate, 0)).toEqual([
    { ...right, x: 80.9 },
    other,
    { ...left, x: 20.5 },
    candidate,
  ])
  expect(insertShelfPlacement(previous, candidate, 2)).toEqual([
    right,
    other,
    left,
    { ...candidate, x: 90.6 },
  ])
  expect(insertShelfPlacement([other], candidate, 0)).toEqual([other, candidate])

  const shelf = {
    id: 'target',
    name: 'Base',
    x: 0,
    elevation: 0,
    thickness: 2,
    width: 111.1,
    depth: 80,
    capacityKg: null,
  }
  const module: FixtureModule = {
    id: 'module',
    name: 'Módulo',
    x: 0,
    width: 111.1,
    height: 200,
    depth: 80,
    shelves: [shelf],
  }
  const layout = inserted.filter((item) => item.shelfId === shelf.id)
  expect(layoutIssue(shelfIndex([module]), layout)).toBeNull()
  expect(
    layoutIssue(shelfIndex([{ ...module, shelves: [{ ...shelf, width: 100 }] }]), layout),
  ).toMatch(/largura/)
  expect(previous).toEqual(snapshot)
})

it('transfere entre vizinhos fechando a origem e preservando os dados das exposições', () => {
  const left: Placement = {
    id: 'left',
    productId: 'product',
    shelfId: 'source',
    x: 0,
    facings: 2,
    rows: 1,
    stacks: 1,
    rotation: 0,
    product: { sku: 'P-01', name: 'Caixa', dimensions: { width: 30.2, height: 40, depth: 20.5 } },
  }
  const middle = {
    ...left,
    id: 'middle',
    x: 60.4,
    facings: 3,
    rotation: 90 as const,
    copiedFrom: 'saved',
  }
  const right = { ...left, id: 'right', x: 121.9, facings: 1 }
  const targetLeft = { ...right, id: 'target-left', shelfId: 'target', x: 0 }
  const targetRight = { ...left, id: 'target-right', shelfId: 'target', x: 30.2 }
  const other = { ...left, id: 'other', shelfId: 'other-shelf', x: 15 }
  const previous = [targetRight, middle, other, right, left, targetLeft]
  const snapshot = structuredClone(previous)
  const moved = transferShelfPlacement(previous, middle.id, 'target', 1)
  expect(moved).toEqual([
    { ...targetRight, x: 91.7 },
    { ...middle, shelfId: 'target', x: 30.2 },
    other,
    { ...right, x: 60.4 },
    left,
    targetLeft,
  ])
  expect(moved[2]).toBe(other)
  expect(moved).toHaveLength(previous.length)
  expect(new Set(moved.map((item) => item.id)).size).toBe(previous.length)
  expect(closePlacementGaps(previous, moved)).toEqual(moved)
  expect(previous).toEqual(snapshot)

  const shelf = {
    id: 'source',
    name: 'Base',
    x: 0,
    elevation: 0,
    thickness: 2,
    width: 152.1,
    depth: 80,
    capacityKg: null,
  }
  const module: FixtureModule = {
    id: 'module',
    name: 'Módulo',
    x: 0,
    width: 152.1,
    height: 200,
    depth: 80,
    shelves: [shelf, { ...shelf, id: 'target', elevation: 70 }],
  }
  const layout = moved.filter((item) => item.id !== other.id)
  expect(layoutIssue(shelfIndex([module]), layout)).toBeNull()
  expect(
    layoutIssue(
      shelfIndex([
        { ...module, shelves: [shelf, { ...shelf, id: 'target', width: 100, elevation: 70 }] },
      ]),
      layout,
    ),
  ).toMatch(/largura/)
  expect(transferShelfPlacement(previous, 'missing', 'target', 0)).toBe(previous)
  expect(transferShelfPlacement(previous, middle.id, middle.shelfId, 0)).toBe(previous)
})

it('transfere um grupo em ordem sem duplicar exposições e fecha várias origens', () => {
  const left: Placement = {
    id: 'left',
    productId: 'product',
    shelfId: 'source',
    x: 0,
    facings: 2,
    rows: 1,
    stacks: 1,
    rotation: 0,
    product: { sku: 'P-01', name: 'Caixa', dimensions: { width: 30.2, height: 40, depth: 20.5 } },
  }
  const middle = { ...left, id: 'middle', x: 60.4, rotation: 90 as const, facings: 3 }
  const right = { ...left, id: 'right', x: 121.9, facings: 1, copiedFrom: 'saved' }
  const upper = {
    ...left,
    id: 'upper',
    shelfId: 'upper-source',
    x: 0,
    facings: 1,
    rotation: 90 as const,
  }
  const upperRight = { ...right, id: 'upper-right', shelfId: upper.shelfId, x: 20.5 }
  const targetLeft = { ...right, id: 'target-left', shelfId: 'target', x: 0 }
  const targetRight = { ...left, id: 'target-right', shelfId: 'target', x: 30.2 }
  const previous = [right, targetRight, upper, middle, targetLeft, upperRight, left]
  const snapshot = structuredClone(previous)
  const moved = transferShelfPlacements(previous, [upper.id, left.id, right.id], 'target', 1)
  expect(moved).toEqual([
    { ...right, shelfId: 'target', x: 111.1 },
    { ...targetRight, x: 141.3 },
    { ...upper, shelfId: 'target', x: 30.2 },
    { ...middle, x: 0 },
    targetLeft,
    { ...upperRight, x: 0 },
    { ...left, shelfId: 'target', x: 50.7 },
  ])
  expect(moved).toHaveLength(previous.length)
  expect(new Set(moved.map((item) => item.id)).size).toBe(previous.length)
  expect(closePlacementGaps(previous, moved)).toEqual(moved)
  expect(transferShelfPlacements(previous, [left.id, 'missing'], 'target', 0)).toBe(previous)
  expect(transferShelfPlacements(previous, [left.id, left.id], 'target', 0)).toBe(previous)
  expect(previous).toEqual(snapshot)
})

it('insere cópias em ordem visual com precisão decimal sem alterar as origens', () => {
  const shelf = {
    id: 'target',
    name: 'Base',
    x: 0,
    elevation: 0,
    thickness: 2,
    width: 300,
    depth: 80,
    capacityKg: null,
  }
  const module: FixtureModule = {
    id: 'module',
    name: 'Módulo',
    x: 0,
    width: 300,
    height: 400,
    depth: 80,
    shelves: [
      shelf,
      { ...shelf, id: 'lower', elevation: 100 },
      { ...shelf, id: 'upper', elevation: 200 },
    ],
  }
  const other = { ...module, id: 'other', x: 300, shelves: [{ ...shelf, id: 'other-shelf' }] }
  const shelves = shelfIndex([other, module])
  const lower: Placement = {
    id: 'lower-item',
    productId: 'product',
    shelfId: 'lower',
    x: 0,
    facings: 2,
    rows: 1,
    stacks: 1,
    rotation: 0,
    product: { sku: 'P-01', name: 'Caixa', dimensions: { width: 30.2, height: 40, depth: 20.5 } },
  }
  const upper = { ...lower, id: 'upper-item', shelfId: 'upper', rotation: 90 as const, facings: 3 }
  const otherItem = { ...lower, id: 'other-item', shelfId: 'other-shelf', facings: 1 }
  const left = { ...lower, id: 'left', shelfId: 'target', facings: 1 }
  const right = { ...lower, id: 'right', shelfId: 'target', x: 30.2 }
  const previous = [otherItem, right, lower, upper, left]
  const snapshot = structuredClone(previous)
  const ordered = orderPlacementsVisually([otherItem, lower, upper], shelves)
  expect(ordered).toEqual([upper, lower, otherItem])
  const copies = ordered.map((item) => ({
    ...item,
    id: `copy-${item.id}`,
    shelfId: 'target',
    copiedFrom: item.id,
  }))
  const inserted = insertShelfPlacements(previous, copies, 1)
  expect(inserted).toEqual([
    otherItem,
    { ...right, x: 182.3 },
    lower,
    upper,
    left,
    { ...copies[0], x: 30.2 },
    { ...copies[1], x: 91.7 },
    { ...copies[2], x: 152.1 },
  ])
  expect(new Set(inserted.map((item) => item.id)).size).toBe(previous.length + copies.length)
  expect(layoutIssue(shelves, inserted)).toBeNull()
  expect(
    layoutIssue(
      shelfIndex([{ ...module, shelves: [{ ...shelf, width: 200 }] }, other]),
      inserted.filter((item) => item.shelfId === 'target'),
    ),
  ).toMatch(/largura/)
  expect(insertShelfPlacements(previous, [], 0)).toBe(previous)
  expect(previous).toEqual(snapshot)
})
