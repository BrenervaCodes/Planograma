import { http, HttpResponse } from 'msw'
import { z } from 'zod'
import { csvUploadLimit, mappingProblem, productImportFields } from '../../contracts/imports'
import type { ProductImportField } from '../../contracts/imports'
import type { Permission } from '../../contracts/workspace'
import type { DemoTenant } from '../data'
import { error, matches, page, route, statusMatches } from '../http'
import { CsvFormatError, readCsv } from './csv'
import { importSummary } from './model'
import type { MockImport } from './model'
import { suggestMapping, validateProductRows } from './validation'

type ResolveCompany = (
  request: Request,
  permission?: Permission | readonly Permission[],
) => DemoTenant | Response

const optionsSchema = z.object({
  delimiter: z.enum([';', ',']),
  decimal: z.enum([',', '.']),
  encoding: z.enum(['utf-8', 'windows-1252']),
})
const importFields = z.enum(Object.keys(productImportFields) as ProductImportField[])
const mappingSchema = z.object({
  mapping: z.partialRecord(importFields, z.number().int().nonnegative()),
  createCategories: z.boolean().default(false),
})
const executeSchema = z.object({ revision: z.number().int().positive() })

export function importHandlers(company: ResolveCompany, userName: () => string) {
  function findJob(tenant: DemoTenant, id: string) {
    return (
      tenant.imports.find((record) => record.job.id === id) ??
      error(404, 'IMPORT_NOT_FOUND', 'Importação não encontrada.')
    )
  }

  return [
    http.post(route('/imports'), async ({ request }) => {
      const tenant = company(request, ['IMPORT_VIEW', 'IMPORT_CREATE'])
      if (tenant instanceof Response) return tenant
      const createdBy = userName()
      const form = await request.formData().catch(() => null)
      const file = form?.get('file')
      if (
        !file ||
        typeof file === 'string' ||
        !file.name.toLowerCase().endsWith('.csv') ||
        form?.get('type') !== 'products'
      ) {
        return error(
          415,
          'UNSUPPORTED_IMPORT_FILE',
          'Selecione um arquivo CSV para importar produtos.',
        )
      }
      if (file.size > csvUploadLimit)
        return error(413, 'IMPORT_FILE_TOO_LARGE', 'O CSV pode ter até 5 MB neste fluxo.')
      const options = optionsSchema.safeParse({
        delimiter: form.get('delimiter'),
        decimal: form.get('decimal'),
        encoding: form.get('encoding'),
      })
      if (!options.success)
        return error(
          422,
          'INVALID_CSV_OPTIONS',
          'Revise a codificação, o separador de colunas e o separador decimal.',
        )

      try {
        const { columns, rows } = readCsv(await file.arrayBuffer(), options.data)
        const timestamp = new Date().toISOString()
        const record: MockImport = {
          rows,
          checked: [],
          dueAt: null,
          job: {
            id: crypto.randomUUID(),
            type: 'products',
            fileName: file.name,
            status: 'uploaded',
            createdBy,
            createdAt: timestamp,
            updatedAt: timestamp,
            finishedAt: null,
            total: rows.length,
            result: null,
            columns,
            sample: rows.slice(0, 5),
            options: options.data,
            suggestedMapping: suggestMapping(columns),
            mapping: null,
            validation: null,
            failure: null,
          },
        }
        tenant.imports.unshift(record)
        return HttpResponse.json(record.job, { status: 201 })
      } catch (cause) {
        if (cause instanceof CsvFormatError) return error(422, 'INVALID_CSV', cause.message)
        throw cause
      }
    }),

    http.get(route('/imports'), ({ request }) => {
      const tenant = company(request, 'IMPORT_VIEW')
      if (tenant instanceof Response) return tenant
      const url = new URL(request.url)
      const records = tenant.imports
        .map(({ job }) => importSummary(job))
        .filter(
          (item) =>
            statusMatches(item.status, url) && matches(`${item.fileName} ${item.createdBy}`, url),
        )
      return HttpResponse.json(page(records, url))
    }),

    http.get(route('/imports/:id'), ({ request, params }) => {
      const tenant = company(request, 'IMPORT_VIEW')
      if (tenant instanceof Response) return tenant
      const record = findJob(tenant, String(params.id))
      return record instanceof Response ? record : HttpResponse.json(record.job)
    }),

    http.post(route('/imports/:id/validate'), async ({ request, params }) => {
      const tenant = company(request, ['IMPORT_VIEW', 'IMPORT_CREATE'])
      if (tenant instanceof Response) return tenant
      const record = findJob(tenant, String(params.id))
      if (record instanceof Response) return record
      const body = mappingSchema.safeParse(await request.json().catch(() => null))
      if (!body.success)
        return error(422, 'INVALID_IMPORT_MAPPING', 'Revise o mapeamento do arquivo.')
      const { job } = record
      if (!['uploaded', 'validated', 'failed'].includes(job.status))
        return error(409, 'IMPORT_NOT_EDITABLE', 'A importação já foi enviada para processamento.')
      const { mapping, createCategories } = body.data
      if (createCategories && company(request, 'CATEGORY_MANAGE') instanceof Response)
        return error(403, 'FORBIDDEN', 'Você não tem permissão para cadastrar categorias.')
      const problem = mappingProblem(mapping, job.columns.length)
      if (problem) return error(422, 'INVALID_IMPORT_MAPPING', problem)

      record.checked = validateProductRows({
        rows: record.rows,
        columns: job.columns,
        options: job.options,
        mapping,
        products: tenant.products,
        categories: tenant.categories,
        createCategories,
      })
      job.validation = {
        revision: (job.validation?.revision ?? 0) + 1,
        inserted: record.checked.filter(({ view }) => view.action === 'insert').length,
        updated: record.checked.filter(({ view }) => view.action === 'update').length,
        invalid: record.checked.filter(({ view }) => view.action === 'invalid').length,
      }
      job.mapping = mapping
      job.createCategories = createCategories
      job.status = 'validated'
      job.updatedAt = new Date().toISOString()
      job.finishedAt = null
      job.failure = null
      job.result = null
      return HttpResponse.json(job)
    }),

    http.get(route('/imports/:id/rows'), ({ request, params }) => {
      const tenant = company(request, 'IMPORT_VIEW')
      if (tenant instanceof Response) return tenant
      const record = findJob(tenant, String(params.id))
      if (record instanceof Response) return record
      const url = new URL(request.url)
      if (
        !record.job.validation ||
        Number(url.searchParams.get('revision')) !== record.job.validation.revision
      ) {
        return error(
          409,
          'STALE_IMPORT_VALIDATION',
          'Abra a validação mais recente para consultar as linhas.',
        )
      }
      const rows = record.checked
        .map(({ view }) => view)
        .filter(
          (row) =>
            statusMatches(row.action === 'invalid' ? 'invalid' : 'valid', url) &&
            matches(`${row.sku} ${row.name} ${row.category} ${row.line}`, url),
        )
      return HttpResponse.json(page(rows, url))
    }),

    http.post(route('/imports/:id/execute'), async ({ request, params }) => {
      const tenant = company(request, ['IMPORT_VIEW', 'IMPORT_EXECUTE', 'PRODUCT_EDIT'])
      if (tenant instanceof Response) return tenant
      const record = findJob(tenant, String(params.id))
      if (record instanceof Response) return record
      const body = executeSchema.safeParse(await request.json().catch(() => null))
      const { job } = record
      const validation = job.validation
      if (!body.success || !validation || validation.revision !== body.data.revision)
        return error(
          409,
          'STALE_IMPORT_VALIDATION',
          'Valide a versão atual do mapeamento antes de importar.',
        )
      if (job.status === 'processing') return HttpResponse.json(job, { status: 202 })
      if (job.status === 'completed' || job.status === 'completed_with_errors')
        return HttpResponse.json(job)
      if (job.status !== 'validated')
        return error(409, 'IMPORT_NOT_READY', 'Valide o arquivo antes de iniciar a importação.')
      if (job.createCategories && company(request, 'CATEGORY_MANAGE') instanceof Response)
        return error(403, 'FORBIDDEN', 'Você não tem permissão para cadastrar categorias.')
      if (validation.inserted + validation.updated === 0)
        return error(422, 'IMPORT_NO_VALID_ROWS', 'O arquivo não tem linhas válidas para importar.')

      const timestamp = Date.now()
      job.status = 'processing'
      job.updatedAt = new Date(timestamp).toISOString()
      record.dueAt = timestamp + 900
      return HttpResponse.json(job, { status: 202 })
    }),
  ]
}
