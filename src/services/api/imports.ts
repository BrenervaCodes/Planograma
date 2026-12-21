import type {
  CsvOptions,
  ImportJob,
  ImportMapping,
  ImportRow,
  ImportSummary,
} from '../../contracts/imports'
import type { ListFilters, Page } from '../../contracts/workspace'
import { request } from './client'
import type { CompanyScope } from './client'

const jobPath = (id: string) => `/imports/${encodeURIComponent(id)}`

export const importsApi = {
  list: (scope: CompanyScope, filters: ListFilters, signal?: AbortSignal) =>
    request<Page<ImportSummary>>('/imports', { scope, params: { ...filters }, signal }),
  detail: (scope: CompanyScope, id: string, signal?: AbortSignal) =>
    request<ImportJob>(jobPath(id), { scope, signal }),
  upload: (scope: CompanyScope, file: File, options: CsvOptions) => {
    const body = new FormData()
    body.set('type', 'products')
    body.set('file', file)
    body.set('delimiter', options.delimiter)
    body.set('decimal', options.decimal)
    body.set('encoding', options.encoding)
    return request<ImportJob>('/imports', { method: 'POST', scope, body })
  },
  validate: (scope: CompanyScope, id: string, mapping: ImportMapping, createCategories?: boolean) =>
    request<ImportJob>(`${jobPath(id)}/validate`, {
      method: 'POST',
      scope,
      body: { mapping, createCategories },
    }),
  rows: (
    scope: CompanyScope,
    id: string,
    filters: ListFilters & { revision: number },
    signal?: AbortSignal,
  ) => request<Page<ImportRow>>(`${jobPath(id)}/rows`, { scope, params: { ...filters }, signal }),
  execute: (scope: CompanyScope, id: string, revision: number) =>
    request<ImportJob>(`${jobPath(id)}/execute`, { method: 'POST', scope, body: { revision } }),
}
