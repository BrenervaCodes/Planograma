import type { CsvSample, ImportJob, ImportSummary } from '../../contracts/imports'
import type { Product, ProductFields } from '../../contracts/operations'
import type { DemoTenant } from '../data'
import { normalize } from '../http'
import { validateProductRows } from './validation'
import type { CheckedRow } from './validation'

export interface MockImport {
  job: ImportJob
  rows: CsvSample[]
  checked: CheckedRow[]
  dueAt: number | null
}

export function importSummary({
  id,
  type,
  fileName,
  status,
  createdBy,
  createdAt,
  updatedAt,
  finishedAt,
  total,
  result,
}: ImportJob): ImportSummary {
  return { id, type, fileName, status, createdBy, createdAt, updatedAt, finishedAt, total, result }
}

function writes(rows: CheckedRow[]) {
  return rows.flatMap(({ existing, view }) =>
    view.product ? [{ line: view.line, existing, fields: view.product }] : [],
  )
}

export function advanceImports(tenant: DemoTenant) {
  const now = Date.now()
  for (const record of tenant.imports) {
    const { job, dueAt } = record
    if (job.status !== 'processing' || dueAt === null || dueAt > now || !job.mapping) continue

    const timestamp = new Date(now).toISOString()
    const planned = writes(record.checked)
    const current = writes(
      validateProductRows({
        rows: record.rows,
        columns: job.columns,
        mapping: job.mapping,
        options: job.options,
        products: tenant.products,
        categories: tenant.categories,
        createCategories: job.createCategories,
      }),
    )
    record.dueAt = null
    job.updatedAt = timestamp
    job.finishedAt = timestamp

    if (JSON.stringify(planned) !== JSON.stringify(current)) {
      job.status = 'failed'
      job.failure =
        'O catálogo mudou após a validação. Revise o mapeamento e valide o arquivo novamente.'
      continue
    }

    const inserted: Product[] = []
    const updated = new Map<string, ProductFields>()
    const knownCategories = new Set(tenant.categories.map((item) => normalize(item.name)))
    const categories = new Set<string>()
    for (const row of planned) {
      const key = normalize(row.fields.category)
      if (job.createCategories && !knownCategories.has(key)) {
        knownCategories.add(key)
        categories.add(row.fields.category)
      }
      if (row.existing) updated.set(row.existing.id, row.fields)
      else inserted.push({ ...row.fields, id: crypto.randomUUID(), updatedAt: timestamp })
    }
    tenant.categories.unshift(
      ...[...categories].map((name) => ({
        id: crypto.randomUUID(),
        name,
        description: '',
        active: true,
        updatedAt: timestamp,
      })),
    )
    tenant.products = [
      ...inserted,
      ...tenant.products.map((product) => {
        const fields = updated.get(product.id)
        return fields ? { ...product, ...fields, updatedAt: timestamp } : product
      }),
    ]
    const skipped = job.total - inserted.length - updated.size
    job.result = { inserted: inserted.length, updated: updated.size, skipped }
    job.status = skipped ? 'completed_with_errors' : 'completed'
  }
}
