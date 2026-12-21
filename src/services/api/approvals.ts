import type {
  Approval,
  ApprovalDecision,
  ApprovalDetail,
  ApprovalQueue,
} from '../../contracts/approvals'
import type { ListFilters, Page } from '../../contracts/workspace'
import type { CompanyScope } from './client'
import { request } from './client'

const detailPath = (id: string) => `/approvals/${encodeURIComponent(id)}`

export const approvalsApi = {
  list: (
    scope: CompanyScope,
    filters: ListFilters & { status: ApprovalQueue },
    signal?: AbortSignal,
  ) => request<Page<Approval>>('/approvals', { scope, params: { ...filters }, signal }),
  detail: (scope: CompanyScope, id: string, signal?: AbortSignal) =>
    request<ApprovalDetail>(detailPath(id), { scope, signal }),
  submit: (scope: CompanyScope, planogramId: string, revision: number) =>
    request<Approval>(`/planograms/${encodeURIComponent(planogramId)}/approvals`, {
      scope,
      method: 'POST',
      body: { revision },
    }),
  decide: (scope: CompanyScope, id: string, body: ApprovalDecision) =>
    request<ApprovalDetail>(detailPath(id), { scope, method: 'PATCH', body }),
}
