import type { QueryOptions, QueryRequest, QueryRow, QuerySource } from '../../contracts/queries'
import type { Page } from '../../contracts/workspace'
import { request } from './client'
import type { CompanyScope } from './client'

export const queriesApi = {
  options: (scope: CompanyScope, source: QuerySource, signal?: AbortSignal) =>
    request<QueryOptions>('/queries/options', { scope, params: { source }, signal }),
  run: (scope: CompanyScope, body: QueryRequest, signal?: AbortSignal) =>
    request<Page<QueryRow>>('/queries/run', { scope, method: 'POST', body, signal }),
}
