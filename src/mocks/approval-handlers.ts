import { http, HttpResponse } from 'msw'
import { z } from 'zod'
import { approvalPermissions } from '../contracts/approvals'
import type { Approval } from '../contracts/approvals'
import { draftViewPermissions } from '../contracts/planning'
import type { PlanogramDraft } from '../contracts/planning'
import type { Permission, PlanogramStatus } from '../contracts/workspace'
import { layoutIssue, shelfIndex } from '../engine/planogram'
import type { DemoTenant } from './data'
import { error, inStores, matches, page, route } from './http'
import { draftInScope } from './planning-handlers'

type ResolveCompany = (
  request: Request,
  permissions: readonly Permission[],
) => DemoTenant | Response

const submission = z.object({ revision: z.number().int().positive() })
const decision = z.object({
  decision: z.enum(['approved', 'returned']),
  comment: z.string().trim().max(500),
})

function advancePlanogram(
  tenant: DemoTenant,
  current: PlanogramDraft,
  approval: Approval,
  status: PlanogramStatus,
  updatedAt: string,
) {
  const planogram = {
    ...current.planogram,
    status,
    updatedAt,
    latestApproval: { id: approval.id, status: approval.status, comment: approval.comment },
  }
  tenant.planograms[tenant.planograms.indexOf(current.planogram)] = planogram
  tenant.drafts.set(planogram.id, { ...current.document, revision: current.document.revision + 1 })
}

function unavailable() {
  return error(404, 'APPROVAL_NOT_FOUND', 'Aprovação indisponível no contexto selecionado.')
}

export function approvalHandlers(company: ResolveCompany, currentUser: () => string) {
  async function submit(request: Request, id: string) {
    const body: unknown = await request.json().catch(() => null)
    const tenant = company(request, [...draftViewPermissions, 'PLANOGRAM_EDIT'])
    if (tenant instanceof Response) return tenant
    const current = draftInScope(tenant, id, request)
    if (!current) return unavailable()
    if (current.planogram.projectId && company(request, ['PROJECT_VIEW']) instanceof Response)
      return error(403, 'FORBIDDEN', 'Você não tem acesso ao projeto deste rascunho.')
    const parsed = submission.safeParse(body)
    if (!parsed.success)
      return error(422, 'INVALID_APPROVAL', 'Informe a revisão salva do rascunho.')
    const { document, planogram } = current
    if (parsed.data.revision !== document.revision)
      return error(409, 'STALE_DRAFT', 'O rascunho mudou. Reabra o editor antes de enviar.')
    if (planogram.status !== 'draft' || current.projectStatus === 'archived')
      return error(409, 'DRAFT_READ_ONLY', 'Este planograma está disponível para consulta.')
    if (!document.placements.length)
      return error(422, 'EMPTY_DRAFT', 'Adicione e salve pelo menos uma exposição antes de enviar.')
    const issue = layoutIssue(shelfIndex(document.equipment.geometry.modules), document.placements)
    if (issue) return error(422, 'INVALID_DRAFT_LAYOUT', issue)

    const store = tenant.workspace.stores.find((item) => item.id === document.storeId)
    if (!store) return unavailable()
    const submittedAt = new Date().toISOString()
    const approval: Approval = {
      id: crypto.randomUUID(),
      planogramId: id,
      name: planogram.name,
      code: planogram.code,
      storeId: store.id,
      storeName: store.name,
      draftRevision: document.revision,
      status: 'pending',
      submittedBy: currentUser(),
      submittedAt,
      decidedBy: null,
      decidedAt: null,
      comment: '',
    }
    tenant.approvals.unshift({ summary: approval, document: structuredClone(document) })
    advancePlanogram(tenant, current, approval, 'review', submittedAt)
    return HttpResponse.json(approval, { status: 201 })
  }

  async function decide(request: Request, id: string) {
    const body: unknown = await request.json().catch(() => null)
    const tenant = company(request, approvalPermissions)
    if (tenant instanceof Response) return tenant
    const index = tenant.approvals.findIndex(
      ({ summary: item }) => item.id === id && inStores([item.storeId], new URL(request.url)),
    )
    const entry = tenant.approvals[index]
    if (!entry) return unavailable()
    const item = entry.summary
    const parsed = decision.safeParse(body)
    if (!parsed.success || (parsed.data.decision === 'returned' && !parsed.data.comment))
      return error(422, 'INVALID_DECISION', 'Informe o motivo para devolver o planograma.')
    const current = draftInScope(tenant, item.planogramId, request)
    if (
      item.status !== 'pending' ||
      current?.planogram.status !== 'review' ||
      current.planogram.latestApproval?.id !== id ||
      current.document.revision !== item.draftRevision + 1
    )
      return error(409, 'APPROVAL_CLOSED', 'A solicitação mudou. Carregue a versão atual.')
    const decidedAt = new Date().toISOString()
    const result: Approval = {
      ...item,
      status: parsed.data.decision,
      comment: parsed.data.comment,
      decidedBy: currentUser(),
      decidedAt,
    }
    tenant.approvals[index] = { ...entry, summary: result }
    advancePlanogram(
      tenant,
      current,
      result,
      result.status === 'approved' ? 'approved' : 'draft',
      decidedAt,
    )
    return HttpResponse.json({ ...result, document: entry.document })
  }

  return [
    http.post(route('/planograms/:id/approvals'), ({ request, params }) =>
      submit(request, String(params.id)),
    ),
    http.get(route('/approvals'), ({ request }) => {
      const tenant = company(request, approvalPermissions)
      if (tenant instanceof Response) return tenant
      const url = new URL(request.url)
      const queue = url.searchParams.get('status') ?? 'pending'
      if (queue !== 'pending' && queue !== 'completed')
        return error(422, 'INVALID_APPROVAL_QUEUE', 'Selecione pendentes ou concluídas.')
      const items = tenant.approvals
        .map(({ summary }) => summary)
        .filter(
          (item) =>
            inStores([item.storeId], url) &&
            (queue === 'pending' ? item.status === 'pending' : item.status !== 'pending') &&
            matches(`${item.code} ${item.name} ${item.storeName} ${item.submittedBy}`, url),
        )
      if (queue === 'completed')
        items.sort((left, right) => (right.decidedAt ?? '').localeCompare(left.decidedAt ?? ''))
      return HttpResponse.json(page(items, url))
    }),
    http.get(route('/approvals/:id'), ({ request, params }) => {
      const tenant = company(request, approvalPermissions)
      if (tenant instanceof Response) return tenant
      const item = tenant.approvals.find(
        ({ summary: record }) =>
          record.id === params.id && inStores([record.storeId], new URL(request.url)),
      )
      return item ? HttpResponse.json({ ...item.summary, document: item.document }) : unavailable()
    }),
    http.patch(route('/approvals/:id'), ({ request, params }) =>
      decide(request, String(params.id)),
    ),
  ]
}
