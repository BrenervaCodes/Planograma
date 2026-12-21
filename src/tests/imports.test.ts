// @vitest-environment node
import { setupServer } from 'msw/node'
import { afterAll, beforeAll, beforeEach, describe, expect, it, vi } from 'vitest'
import type { CsvOptions } from '../contracts/imports'
import { handlers, resetDemo } from '../mocks/handlers'
import { authApi } from '../services/api/auth'
import { importsApi } from '../services/api/imports'
import { operationsApi } from '../services/api/operations'

const server = setupServer(...handlers)
const scope = { companyId: 'horizonte' }
const options: CsvOptions = { delimiter: ';', decimal: ',', encoding: 'utf-8' }
const filters = { page: 1, pageSize: 10 }
const head = 'SKU;NOME;CATEGORIA;MARCA;FORNECEDOR'
const file = (csv: string, name = 'catalogo.csv') => new File([csv], name, { type: 'text/csv' })

beforeAll(() => {
  vi.stubGlobal('window', { location: { origin: 'http://localhost' } })
  server.listen({ onUnhandledRequest: 'error' })
})
beforeEach(() => resetDemo(true))
afterAll(() => {
  server.close()
  vi.unstubAllGlobals()
})

describe('importação de produtos pelo cliente e MSW', () => {
  it('pré-valida, publica apenas os registros válidos por SKU e guarda o resultado no histórico', async () => {
    const csv = `${head};LARGURA_MM;ALTURA_MM;PROFUNDIDADE_MM\n000091;Novo café;Cafés;Serra;Origem;72,5;130;45\n010001;Produto revisado;Refrigerantes;Marca;Origem;81;120;40\n000092;Produto inválido;Desconhecida;Serra;Origem;;;`
    const job = await importsApi.upload(scope, file(csv), options)
    expect(job.sample[0].cells[0]).toBe('000091')
    const checked = await importsApi.validate(scope, job.id, job.suggestedMapping)
    expect(checked.validation).toEqual({ revision: 1, inserted: 1, updated: 1, invalid: 1 })
    const errors = await importsApi.rows(scope, job.id, {
      ...filters,
      status: 'invalid',
      revision: 1,
    })
    expect(errors.items[0]).toMatchObject({
      sku: '000092',
      line: 4,
      errors: [{ field: 'category', message: 'Categoria não encontrada na empresa.' }],
    })
    expect(
      (await operationsApi.products(scope, { ...filters, search: '000091' })).items.some(
        (item) => item.sku === '000091',
      ),
    ).toBe(false)
    expect((await importsApi.execute(scope, job.id, 1)).status).toBe('processing')
    await importsApi.execute(scope, job.id, 1)
    await expect
      .poll(async () => (await importsApi.detail(scope, job.id)).status, { timeout: 3500 })
      .toBe('completed_with_errors')
    const history = await importsApi.list(scope, filters)
    expect(history.items[0]).toMatchObject({
      status: 'completed_with_errors',
      result: { inserted: 1, updated: 1, skipped: 1 },
    })
    expect(
      (await operationsApi.products(scope, { ...filters, search: '000091' })).items.find(
        (item) => item.sku === '000091',
      ),
    ).toMatchObject({ sku: '000091', dimensions: { width: 72.5, height: 130, depth: 45 } })
    expect(
      (await operationsApi.products(scope, { ...filters, search: '010001' })).items.find(
        (item) => item.sku === '010001',
      )?.name,
    ).toBe('Produto revisado')
    expect(
      (await operationsApi.products(scope, { ...filters, search: '000092' })).items.some(
        (item) => item.sku === '000092',
      ),
    ).toBe(false)
    expect(await importsApi.execute(scope, job.id, 1)).toMatchObject({
      status: 'completed_with_errors',
      result: { inserted: 1, updated: 1, skipped: 1 },
    })
  })

  it('bloqueia mapeamento duplicado, revisão antiga e arquivo sem linhas válidas', async () => {
    const job = await importsApi.upload(
      scope,
      file(`${head}\n000099;Produto A;Cafés;Marca;Origem\n000099;Produto B;Cafés;Marca;Origem`),
      options,
    )
    await expect(
      importsApi.validate(scope, job.id, {
        ...job.suggestedMapping,
        brand: job.suggestedMapping.name,
      }),
    ).rejects.toMatchObject({ status: 422, code: 'INVALID_IMPORT_MAPPING' })
    await importsApi.validate(scope, job.id, job.suggestedMapping)
    await importsApi.validate(scope, job.id, job.suggestedMapping)
    await expect(importsApi.rows(scope, job.id, { ...filters, revision: 1 })).rejects.toMatchObject(
      { status: 409 },
    )
    await expect(importsApi.execute(scope, job.id, 1)).rejects.toMatchObject({ status: 409 })
    await expect(importsApi.execute(scope, job.id, 2)).rejects.toMatchObject({
      status: 422,
      code: 'IMPORT_NO_VALID_ROWS',
    })
    const rows = await importsApi.rows(scope, job.id, { ...filters, revision: 2 })
    expect(
      rows.items.every(
        (row) => row.action === 'invalid' && row.errors.some((issue) => issue.field === 'sku'),
      ),
    ).toBe(true)
  })

  it('detecta edição concorrente do catálogo e preserva o produto existente', async () => {
    const job = await importsApi.upload(
      scope,
      file(`${head}\n010001;Nome do CSV;Refrigerantes;Importada;Origem`),
      options,
    )
    await importsApi.validate(scope, job.id, job.suggestedMapping)
    const product = (
      await operationsApi.products(scope, { ...filters, search: '010001' })
    ).items.find((item) => item.sku === '010001')
    if (!product) throw new Error('Produto de demonstração indisponível.')
    await operationsApi.saveProduct(scope, { ...product, name: 'Edição em paralelo' }, product.id)
    await importsApi.execute(scope, job.id, 1)
    await expect
      .poll(async () => (await importsApi.detail(scope, job.id)).status, { timeout: 3500 })
      .toBe('failed')
    expect((await operationsApi.product(scope, product.id)).name).toBe('Edição em paralelo')
    expect(
      (await importsApi.validate(scope, job.id, job.suggestedMapping)).validation,
    ).toMatchObject({ revision: 2, updated: 1 })
  })

  it('rejeita extensões não suportadas, CSV malformado e acesso fora da empresa', async () => {
    await expect(
      importsApi.upload(
        scope,
        file(`${head}\n1;Produto;Cafés;Marca;Origem`, 'arquivo.xlsx'),
        options,
      ),
    ).rejects.toMatchObject({ status: 415 })
    await expect(
      importsApi.upload(scope, file(`${head}\n1;"Produto`), options),
    ).rejects.toMatchObject({ status: 422, code: 'INVALID_CSV' })
    const job = await importsApi.upload(
      scope,
      file(`${head}\n1;Produto;Cafés;Marca;Origem`),
      options,
    )
    await authApi.switchCompany('aurora')
    await expect(importsApi.detail(scope, job.id)).rejects.toMatchObject({ status: 403 })
    await expect(importsApi.list({ companyId: 'aurora' }, filters)).rejects.toMatchObject({
      status: 403,
    })
  })
})
