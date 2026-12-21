import type {
  Activity,
  Dashboard,
  DashboardFilters,
  ListFilters,
  Page,
  Planogram,
  Publication,
  Store,
  StoreFields,
  StoreFilters,
  Workspace,
} from '../../contracts/workspace'
import { request } from './client'
import type { CompanyScope } from './client'

export const workspaceApi = {
  context: (scope: CompanyScope, signal?: AbortSignal) =>
    request<Workspace>('/workspace', { scope, signal }),
  dashboard: (scope: CompanyScope, filters: DashboardFilters, signal?: AbortSignal) =>
    request<Dashboard>('/dashboard', { scope, params: { ...filters }, signal }),
  planograms: (
    scope: CompanyScope,
    filters: ListFilters & { clusterId?: string; projectId?: string },
    signal?: AbortSignal,
  ) => request<Page<Planogram>>('/planograms', { scope, params: { ...filters }, signal }),
  planogram: (scope: CompanyScope, id: string, signal?: AbortSignal) =>
    request<Planogram>(`/planograms/${encodeURIComponent(id)}`, { scope, signal }),
  publications: (scope: CompanyScope, filters: ListFilters, signal?: AbortSignal) =>
    request<Page<Publication>>('/publications', { scope, params: { ...filters }, signal }),
  stores: (scope: CompanyScope, filters: StoreFilters, signal?: AbortSignal) =>
    request<Page<Store>>('/stores', { scope, params: { ...filters }, signal }),
  store: (scope: CompanyScope, id: string, signal?: AbortSignal) =>
    request<Store>(`/stores/${encodeURIComponent(id)}`, { scope, signal }),
  saveStore: (scope: CompanyScope, store: StoreFields, id?: string) =>
    request<Store>(id ? `/stores/${encodeURIComponent(id)}` : '/stores', {
      scope,
      method: id ? 'PATCH' : 'POST',
      body: store,
    }),
  notifications: (scope: CompanyScope, signal?: AbortSignal) =>
    request<Activity[]>('/notifications', { scope, signal }),
  readNotification: (scope: CompanyScope, id: string) =>
    request<void>(`/notifications/${encodeURIComponent(id)}/read`, { scope, method: 'PATCH' }),
  readAllNotifications: (scope: CompanyScope) =>
    request<void>('/notifications/read-all', { scope, method: 'PATCH' }),
}
