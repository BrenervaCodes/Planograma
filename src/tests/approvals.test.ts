import { afterAll, beforeAll, beforeEach, expect, it } from 'vitest'
import { setupServer } from 'msw/node'
import { demoPassword } from '../mocks/data'
import { handlers, resetDemo } from '../mocks/handlers'
import { approvalsApi } from '../services/api/approvals'
import { authApi } from '../services/api/auth'
import { operationsApi } from '../services/api/operations'
import { planningApi } from '../services/api/planning'
import { workspaceApi } from '../services/api/workspace'

const server = setupServer(...handlers)
const scope = { companyId: 'horizonte' }
const storeId = 'horizonte-loja-1'
const paging = { page: 1, pageSize: 10 }
const planner = 'planogramador@demo.prateleira.test'
const reviewer = 'aprovador@demo.prateleira.test'

beforeAll(() => server.listen({ onUnhandledRequest: 'error' }))
beforeEach(() => resetDemo(true))
afterAll(() => server.close())

async function createPlanogram() {
  const { items } = await operationsApi.storeFixtures(scope, storeId, {
    ...paging,
    status: 'active',
    geometry: 'configured',
  })
  return planningApi.createDraft(scope, {
    name: 'Exposição de refrigerantes',
    storeId,
    assignmentId: items[0].assignmentId,
  })
}

it('envia uma revisão salva, devolve para edição e conserva as duas decisões na fila', async () => {
  await authApi.login(planner, demoPassword)
  const { planogram, document } = await createPlanogram()
  expect(planogram).toMatchObject({ hasDocument: true, owner: 'Planogramador Demo' })
  expect(planogram.projectId).toBeUndefined()
  const placement = {
    id: 'fronts',
    shelfId: document.equipment.geometry.modules[0].shelves[0].id,
    productId: 'horizonte-produto-101',
    x: 0,
    rotation: 0 as const,
    facings: 1,
    rows: 1,
    stacks: 1,
  }
  const saved = await planningApi.saveDraft(scope, planogram.id, {
    revision: document.revision,
    placements: [placement],
  })
  const submitted = await approvalsApi.submit(scope, planogram.id, saved.document.revision)
  expect(submitted.status).toBe('pending')
  await expect(
    planningApi.deleteDraft(scope, planogram.id, saved.document.revision + 1),
  ).rejects.toMatchObject({ code: 'DRAFT_READ_ONLY' })
  await expect(approvalsApi.list(scope, { ...paging, status: 'pending' })).rejects.toMatchObject({
    status: 403,
  })
  await expect(
    planningApi.saveDraft(scope, planogram.id, {
      revision: saved.document.revision + 1,
      placements: [],
    }),
  ).rejects.toMatchObject({ code: 'DRAFT_READ_ONLY' })

  await authApi.login(reviewer, demoPassword)
  expect((await approvalsApi.list(scope, { ...paging, status: 'pending' })).items).toEqual([
    submitted,
  ])
  await expect(
    approvalsApi.detail({ ...scope, storeIds: ['horizonte-loja-2'] }, submitted.id),
  ).rejects.toMatchObject({ status: 404 })
  const review = await approvalsApi.detail(scope, submitted.id)
  expect(review.document).toEqual(saved.document)
  await expect(
    approvalsApi.decide(scope, submitted.id, { decision: 'returned', comment: ' ' }),
  ).rejects.toMatchObject({ code: 'INVALID_DECISION' })
  await approvalsApi.decide(scope, submitted.id, {
    decision: 'returned',
    comment: 'Use duas frentes.',
  })
  await expect(
    approvalsApi.decide(scope, submitted.id, { decision: 'approved', comment: '' }),
  ).rejects.toMatchObject({ code: 'APPROVAL_CLOSED' })

  await authApi.login(planner, demoPassword)
  const reopened = await planningApi.draft(scope, planogram.id)
  expect(reopened.planogram).toMatchObject({
    status: 'draft',
    latestApproval: { status: 'returned', comment: 'Use duas frentes.' },
  })
  await expect(
    planningApi.saveDraft(scope, planogram.id, {
      revision: saved.document.revision,
      placements: [placement],
    }),
  ).rejects.toMatchObject({ code: 'STALE_DRAFT' })
  const amended = await planningApi.saveDraft(scope, planogram.id, {
    revision: reopened.document.revision,
    placements: [{ ...placement, facings: 2 }],
  })
  const resubmitted = await approvalsApi.submit(scope, planogram.id, amended.document.revision)
  expect(resubmitted.id).not.toBe(submitted.id)

  await authApi.login(reviewer, demoPassword)
  const approved = await approvalsApi.decide(scope, resubmitted.id, {
    decision: 'approved',
    comment: '',
  })
  expect(approved.decidedBy).toBe('Aprovadora Demo')
  expect(approved.document.placements[0].facings).toBe(2)
  expect((await approvalsApi.detail(scope, submitted.id)).document.placements[0].facings).toBe(1)
  expect(
    (await approvalsApi.list(scope, { ...paging, status: 'completed' })).items.map(
      (item) => item.status,
    ),
  ).toEqual(['approved', 'returned'])
  expect((await approvalsApi.list(scope, { ...paging, status: 'pending' })).total).toBe(0)
  expect((await workspaceApi.planogram(scope, planogram.id)).status).toBe('approved')

  const finished = await approvalsApi.detail(scope, resubmitted.id)
  await expect(
    planningApi.deleteDraft(scope, planogram.id, finished.draftRevision + 2),
  ).rejects.toMatchObject({ status: 403 })
  await authApi.login(planner, demoPassword)
  const reopenedApproved = await planningApi.reopenDraft(scope, planogram.id, {
    revision: finished.draftRevision + 2,
  })
  expect(reopenedApproved.planogram).toMatchObject({
    id: planogram.id,
    status: 'draft',
    version: 2,
  })
  await planningApi.deleteDraft(scope, planogram.id, reopenedApproved.document.revision)
  await expect(workspaceApi.planogram(scope, planogram.id)).rejects.toMatchObject({ status: 404 })
  await authApi.login(reviewer, demoPassword)
  expect(await approvalsApi.detail(scope, resubmitted.id)).toEqual(finished)
})

it('rejeita rascunho vazio, revisão divergente e envio por perfil de aprovação', async () => {
  const { planogram, document } = await createPlanogram()
  await expect(
    approvalsApi.submit(scope, planogram.id, document.revision + 1),
  ).rejects.toMatchObject({ code: 'STALE_DRAFT' })
  await expect(approvalsApi.submit(scope, planogram.id, document.revision)).rejects.toMatchObject({
    code: 'EMPTY_DRAFT',
  })
  await authApi.login(reviewer, demoPassword)
  await expect(approvalsApi.submit(scope, planogram.id, document.revision)).rejects.toMatchObject({
    status: 403,
  })
})
