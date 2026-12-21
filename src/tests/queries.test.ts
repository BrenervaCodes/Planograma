import { setupServer } from 'msw/node'
import { afterAll, beforeAll, beforeEach, describe, expect, it } from 'vitest'
import type { QueryRequest } from '../contracts/queries'
import { handlers, resetDemo } from '../mocks/handlers'
import { authApi } from '../services/api/auth'
import { operationsApi } from '../services/api/operations'
import { queriesApi } from '../services/api/queries'

const server = setupServer(...handlers)
const scope = { companyId: 'horizonte' }
const productQuery: QueryRequest = {
  source: 'products',
  columns: ['sku', 'name'],
  filters: {},
  page: 1,
  pageSize: 10,
  sort: { column: 'sku', direction: 'asc' },
}
const assortmentQuery: QueryRequest = {
  source: 'assortment',
  columns: ['storeName', 'sku', 'stock', 'price'],
  filters: {},
  page: 1,
  pageSize: 10,
  sort: { column: 'price', direction: 'desc' },
}

beforeAll(() => server.listen({ onUnhandledRequest: 'error' }))
beforeEach(() => resetDemo(true))
afterAll(() => server.close())

describe('API da central de consultas', () => {
  it('combina filtros de produto e retorna somente as colunas selecionadas', async () => {
    const response = await queriesApi.run(scope, {
      ...productQuery,
      filters: {
        search: 'cola zero',
        category: 'Refrigerantes',
        brand: 'Boa Fonte',
        supplier: 'Distribuidora Boa Fonte',
        status: 'inactive',
        dimensions: 'missing',
      },
    })
    expect(response.total).toBe(1)
    expect(response.items[0].values).toEqual({ sku: '010033', name: 'Cola zero 2 L' })
    const gtin = (await operationsApi.product(scope, response.items[0].productId)).ean
    expect(gtin).toBeTruthy()
    const byGtin = await queriesApi.run(scope, {
      ...productQuery,
      columns: ['ean'],
      filters: { search: gtin ?? '' },
    })
    expect(byGtin.items.map((item) => item.values)).toEqual([{ ean: gtin }])
  })

  it('ordena antes de projetar e paginar, com desempate estável e valores ausentes no fim', async () => {
    const request: QueryRequest = {
      ...productQuery,
      columns: ['sku', 'width'],
      sort: { column: 'width', direction: 'desc' },
      pageSize: 5,
    }
    const full = await queriesApi.run(scope, { ...request, pageSize: 100 })
    const numeric = full.items.flatMap(({ values }) =>
      typeof values.width === 'number' ? [values.width] : [],
    )
    expect(numeric).toEqual([...numeric].sort((a, b) => b - a))
    expect(full.items.at(-1)?.values.width).toBeNull()
    const second = await queriesApi.run(scope, { ...request, columns: ['sku'], page: 2 })
    expect(second.total).toBe(full.total)
    expect(second.items.map((item) => item.id)).toEqual(
      full.items.slice(5, 10).map((item) => item.id),
    )
    expect(second.items.every((item) => !Object.hasOwn(item.values, 'width'))).toBe(true)
    const last = await queriesApi.run(scope, { ...request, page: 500 })
    expect(last.page).toBe(Math.ceil(full.total / 5))
  })

  it('respeita a interseção de lojas e aplica estoque, faixa de preço e ordem numérica', async () => {
    const restricted = { ...scope, storeIds: ['horizonte-loja-1', 'horizonte-loja-2'] }
    const options = await queriesApi.options(restricted, 'assortment')
    expect(options.stores.map((store) => store.id).sort()).toEqual([
      'horizonte-loja-1',
      'horizonte-loja-2',
    ])
    const result = await queriesApi.run(restricted, {
      ...assortmentQuery,
      filters: {
        storeIds: ['horizonte-loja-2', 'horizonte-loja-3'],
        minPrice: 5,
        maxPrice: 45,
        stock: 'in_stock',
      },
      pageSize: 100,
    })
    expect(result.total).toBeGreaterThan(1)
    expect(
      result.items.every(
        (item) => item.storeId === 'horizonte-loja-2' && Number(item.values.stock) > 0,
      ),
    ).toBe(true)
    const prices = result.items.map((item) => Number(item.values.price))
    expect(prices.every((price) => price >= 5 && price <= 45)).toBe(true)
    expect(prices).toEqual([...prices].sort((a, b) => b - a))
    const empty = await queriesApi.run(restricted, {
      ...assortmentQuery,
      filters: { storeIds: ['horizonte-loja-3'] },
    })
    expect(empty).toMatchObject({ total: 0, items: [], page: 1 })
    expect((await queriesApi.run(restricted, productQuery)).total).toBe(
      (await queriesApi.run(scope, productQuery)).total,
    )
  })

  it('rejeita campos e filtros de outra fonte, preços invertidos e lojas fora da empresa', async () => {
    await expect(
      queriesApi.run(scope, { ...productQuery, columns: ['price'] }),
    ).rejects.toMatchObject({ status: 422, code: 'INVALID_QUERY_COLUMNS' })
    await expect(
      queriesApi.run(scope, { ...productQuery, filters: { stock: 'in_stock' } }),
    ).rejects.toMatchObject({ status: 422, code: 'INVALID_QUERY' })
    await expect(
      queriesApi.run(scope, { ...assortmentQuery, filters: { minPrice: 20, maxPrice: 10 } }),
    ).rejects.toMatchObject({ status: 422, code: 'INVALID_QUERY_PRICE' })
    await expect(
      queriesApi.run(scope, { ...assortmentQuery, filters: { storeIds: ['aurora-loja-1'] } }),
    ).rejects.toMatchObject({ status: 422, code: 'INVALID_QUERY_STORES' })
  })

  it('reflete o catálogo compartilhado e aplica a autorização por empresa e perfil', async () => {
    const product = await operationsApi.saveProduct(scope, {
      sku: '000071',
      name: 'SKU de consulta',
      ean: null,
      category: 'Cafés',
      brand: 'Safra nova',
      supplier: 'Fazenda',
      unit: 'un',
      dimensions: null,
      active: true,
      imageId: null,
    })
    expect((await queriesApi.options(scope, 'products')).brands).toContain('Safra nova')
    expect(
      (await queriesApi.run(scope, { ...productQuery, filters: { brand: 'Safra nova' } })).items[0]
        .productId,
    ).toBe(product.id)
    await authApi.switchCompany('aurora')
    await expect(queriesApi.run(scope, productQuery)).rejects.toMatchObject({ status: 403 })
    await expect(queriesApi.options({ companyId: 'aurora' }, 'assortment')).rejects.toMatchObject({
      status: 403,
    })
  })
})
