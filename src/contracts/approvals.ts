import type { DraftDocument } from './planning'

export const approvalPermissions = ['PLANOGRAM_VIEW', 'STORE_VIEW', 'PLANOGRAM_APPROVE'] as const

export type ApprovalStatus = 'pending' | 'approved' | 'returned'
export type ApprovalQueue = 'pending' | 'completed'

export const approvalStatusLabels: Record<ApprovalStatus, string> = {
  pending: 'Pendente',
  approved: 'Aprovado',
  returned: 'Devolvido para ajustes',
}

export interface ApprovalDecision {
  decision: Exclude<ApprovalStatus, 'pending'>
  comment: string
}

export interface Approval {
  id: string
  planogramId: string
  name: string
  code: string
  storeId: string
  storeName: string
  draftRevision: number
  status: ApprovalStatus
  submittedBy: string
  submittedAt: string
  decidedBy: string | null
  decidedAt: string | null
  comment: string
}

export interface ApprovalDetail extends Approval {
  document: DraftDocument
}
