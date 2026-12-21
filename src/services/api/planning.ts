import type {
  DraftCreate,
  DraftDuplicate,
  DraftRevision,
  DraftWrite,
  PlanogramDraft,
  PlanogramReference,
  Project,
  ProjectFields,
} from '../../contracts/planning'
import type { ListFilters, Page } from '../../contracts/workspace'
import type { CompanyScope } from './client'
import { request } from './client'

const projectPath = (id: string) => `/projects/${encodeURIComponent(id)}`
const planogramPath = (id: string) => `/planograms/${encodeURIComponent(id)}`
const draftPath = (id: string) => `${planogramPath(id)}/draft`

export const planningApi = {
  categories: (scope: CompanyScope, signal?: AbortSignal) =>
    request<string[]>('/planogram-categories', { scope, signal }),
  references: (
    scope: CompanyScope,
    storeId: string,
    category: string,
    filters: ListFilters,
    signal?: AbortSignal,
  ) =>
    request<Page<PlanogramReference>>(
      `/stores/${encodeURIComponent(storeId)}/planogram-references`,
      {
        scope,
        signal,
        params: { ...filters, category },
      },
    ),
  projects: (scope: CompanyScope, filters: ListFilters, signal?: AbortSignal) =>
    request<Page<Project>>('/projects', { scope, params: { ...filters }, signal }),
  project: (scope: CompanyScope, id: string, signal?: AbortSignal) =>
    request<Project>(projectPath(id), { scope, signal }),
  createProject: (scope: CompanyScope, body: ProjectFields) =>
    request<Project>('/projects', { scope, body, method: 'POST' }),
  updateProject: (scope: CompanyScope, id: string, body: ProjectFields & { revision: number }) =>
    request<Project>(projectPath(id), { scope, body, method: 'PATCH' }),
  createDraft: (scope: CompanyScope, body: DraftCreate) =>
    request<PlanogramDraft>('/planograms', { scope, body, method: 'POST' }),
  draft: (scope: CompanyScope, id: string, signal?: AbortSignal) =>
    request<PlanogramDraft>(draftPath(id), { scope, signal }),
  saveDraft: (scope: CompanyScope, id: string, body: DraftWrite) =>
    request<PlanogramDraft>(draftPath(id), { scope, body, method: 'PUT' }),
  duplicateDraft: (scope: CompanyScope, id: string, body: DraftDuplicate) =>
    request<PlanogramDraft>(`${planogramPath(id)}/duplicate`, { scope, body, method: 'POST' }),
  reopenDraft: (scope: CompanyScope, id: string, body: DraftRevision) =>
    request<PlanogramDraft>(`${planogramPath(id)}/reopen`, { scope, body, method: 'POST' }),
  deleteDraft: (scope: CompanyScope, id: string, revision: number) =>
    request<void>(planogramPath(id), { scope, params: { revision }, method: 'DELETE' }),
}
