import { http, HttpResponse } from 'msw'
import { z } from 'zod'
import { queryColumnLabels, queryColumns, querySources } from '../contracts/queries'
import type {
  QueryColumn,
  QueryFilters,
  QueryRequest,
  QueryRow,
  QuerySource,
  QueryValue,
} from '../contracts/queries'
import type { Product } from '../contracts/operations'
import type { Permission, Store } from '../contracts/workspace'
import type { DemoTenant } from './data'
import { error, normalize, route, selectedStores } from './http'
import { projectAssortmentItem } from './operations-data'

type ResolveCompany = (
  request: Request,
  permission?: Permission | readonly Permission[],
) => DemoTenant | Response

const sourceSchema = z.enum(Object.keys(querySources) as QuerySource[])
const columnSchema = z.enum(Object.keys(queryColumnLabels) as QueryColumn[])
const queryText = z.string().trim().min(1).max(200).optional()
const commonFilters = {
  search: queryText,
  category: queryText,
  brand: queryText,
  status: z.enum(['active', 'inactive']).optional(),
}
const productFilters = z.strictObject({
  ...commonFilters,
  supplier: queryText,
  dimensions: z.enum(['complete', 'missing']).optional(),
})
const priceFilter = z.number().finite().nonnegative().optional()
const assortmentFilters = z.strictObject({
  ...commonFilters,
  storeIds: z.array(z.string().min(1)).optional(),
  stock: z.enum(['in_stock', 'out_of_stock']).optional(),
  minPrice: priceFilter,
  maxPrice: priceFilter,
})
const paging = {
  columns: z.array(columnSchema).min(1).max(Object.keys(queryColumnLabels).length),
  sort: z.strictObject({ column: columnSchema, direction: z.enum(['asc', 'desc']) }),
  page: z.number().int().positive(),
  pageSize: z.number().int().min(1).max(100),
}
const querySchema = z.discriminatedUnion('source', [
  z.strictObject({ ...paging, source: z.literal('products'), filters: productFilters }),
  z.strictObject({ ...paging, source: z.literal('assortment'), filters: assortmentFilters }),
])

const collator = new Intl.Collator('pt-BR', { numeric: true, sensitivity: 'base' })
const ownPermissions = ['QUERY_VIEW', 'PRODUCT_VIEW'] as const
const assortmentPermissions = [...ownPermissions, 'STORE_VIEW'] as const

function catalogRecord(product: Product): QueryRow {
  const { id, sku, name, ean, category, brand, supplier, unit, active, updatedAt, dimensions } =
    product
  return {
    id,
    productId: id,
    values: {
      sku,
      name,
      ean,
      category,
      brand,
      supplier,
      unit,
      active,
      updatedAt,
      width: dimensions?.width ?? null,
      height: dimensions?.height ?? null,
      depth: dimensions?.depth ?? null,
    },
  }
}

function buildAssortment(tenant: DemoTenant, stores: Store[]): QueryRow[] {
  const catalog = new Map(tenant.products.map((product) => [product.id, product]))
  const directory = new Map(stores.map((store) => [store.id, store]))
  return tenant.assortment.flatMap((item) => {
    const store = directory.get(item.storeId)
    const product = catalog.get(item.productId)
    if (!store || !product) return []
    const { productId, sku, name, category, unit, stock, price, active } = projectAssortmentItem(
      item,
      product,
    )
    return [
      {
        id: `${store.id}:${productId}`,
        productId,
        storeId: store.id,
        values: {
          storeName: store.name,
          storeCode: store.code,
          sku,
          name,
          category,
          unit,
          stock,
          price,
          active,
          brand: product.brand,
          ean: product.ean,
        },
      },
    ]
  })
}

function visibleStores(tenant: DemoTenant, request: Request, explicitIds?: string[]) {
  const selected = new Set(selectedStores(new URL(request.url)))
  const explicit = new Set(explicitIds)
  return tenant.workspace.stores.filter(
    (store) =>
      (!selected.size || selected.has(store.id)) && (!explicit.size || explicit.has(store.id)),
  )
}

function matchRecord(row: QueryRow, filters: QueryFilters, search: string) {
  const v = row.values
  if (
    search &&
    ![v.sku, v.ean, v.name].some(
      (value) => typeof value === 'string' && normalize(value).includes(search),
    )
  )
    return false
  if (filters.category && v.category !== filters.category) return false
  if (filters.brand && v.brand !== filters.brand) return false
  if (filters.supplier && v.supplier !== filters.supplier) return false
  if (filters.status && v.active !== (filters.status === 'active')) return false
  if (filters.dimensions && (v.width !== null) !== (filters.dimensions === 'complete')) return false
  if (filters.stock && Number(v.stock) > 0 !== (filters.stock === 'in_stock')) return false
  if (filters.minPrice !== undefined && Number(v.price) < filters.minPrice) return false
  if (filters.maxPrice !== undefined && Number(v.price) > filters.maxPrice) return false
  return true
}

function orderRecords(left: QueryRow, right: QueryRow, sort: QueryRequest['sort']) {
  const a = left.values[sort.column]
  const b = right.values[sort.column]
  const tie = left.id < right.id ? -1 : left.id > right.id ? 1 : 0
  if (a == null) return b == null ? tie : 1
  if (b == null) return -1
  const order =
    sort.column === 'updatedAt'
      ? Date.parse(String(a)) - Date.parse(String(b))
      : typeof a === 'number' || typeof a === 'boolean'
        ? Number(a) - Number(b)
        : collator.compare(String(a), String(b))
  return order ? (sort.direction === 'asc' ? order : -order) : tie
}

function distinctLabels(values: (QueryValue | undefined)[]) {
  return [...new Set(values.filter((value): value is string => typeof value === 'string'))].sort(
    collator.compare,
  )
}

export function queryHandlers(company: ResolveCompany) {
  return [
    http.get(route('/queries/options'), ({ request }) => {
      const source = sourceSchema.safeParse(new URL(request.url).searchParams.get('source'))
      if (!source.success)
        return error(422, 'INVALID_QUERY_SOURCE', 'Selecione Produtos ou Sortimento.')
      const assortment = source.data === 'assortment'
      const tenant = company(request, assortment ? assortmentPermissions : ownPermissions)
      if (tenant instanceof Response) return tenant
      const stores = assortment ? visibleStores(tenant, request) : []
      const records = assortment
        ? buildAssortment(tenant, stores)
        : tenant.products.map(catalogRecord)
      return HttpResponse.json({
        categories: distinctLabels(records.map((item) => item.values.category)),
        brands: distinctLabels(records.map((item) => item.values.brand)),
        suppliers: distinctLabels(records.map((item) => item.values.supplier)),
        stores: stores
          .map(({ id, name, code }) => ({ id, name, code }))
          .sort((a, b) => collator.compare(a.name, b.name)),
      })
    }),
    http.post(route('/queries/run'), async ({ request }) => {
      const tenant = company(request, ownPermissions)
      if (tenant instanceof Response) return tenant
      const parsed = querySchema.safeParse(await request.json().catch(() => null))
      if (!parsed.success)
        return error(422, 'INVALID_QUERY', 'Revise a fonte, os filtros e a paginação da consulta.')
      const { source, columns, sort, filters, page, pageSize } = parsed.data
      if (source === 'assortment') {
        const authorized = company(request, assortmentPermissions)
        if (authorized instanceof Response) return authorized
      }
      const available = new Set<QueryColumn>(queryColumns[source])
      if (
        !available.has(sort.column) ||
        columns.some((column) => !available.has(column)) ||
        new Set(columns).size !== columns.length
      ) {
        return error(
          422,
          'INVALID_QUERY_COLUMNS',
          'Selecione colunas válidas e sem repetição para esta fonte.',
        )
      }
      const stores = source === 'assortment' ? parsed.data.filters.storeIds : undefined
      if (stores?.some((id) => !tenant.workspace.stores.some((store) => store.id === id))) {
        return error(
          422,
          'INVALID_QUERY_STORES',
          'Selecione apenas lojas disponíveis na empresa ativa.',
        )
      }
      if (source === 'assortment') {
        const { minPrice, maxPrice } = parsed.data.filters
        if (minPrice !== undefined && maxPrice !== undefined && minPrice > maxPrice)
          return error(
            422,
            'INVALID_QUERY_PRICE',
            'O preço mínimo deve ser menor ou igual ao máximo.',
          )
      }
      const records =
        source === 'assortment'
          ? buildAssortment(tenant, visibleStores(tenant, request, stores))
          : tenant.products.map(catalogRecord)
      const search = normalize(filters.search ?? '')
      const filtered = records
        .filter((item) => matchRecord(item, filters, search))
        .sort((a, b) => orderRecords(a, b, sort))
      const currentPage = Math.min(page, Math.max(1, Math.ceil(filtered.length / pageSize)))
      return HttpResponse.json({
        total: filtered.length,
        page: currentPage,
        pageSize,
        items: filtered
          .slice((currentPage - 1) * pageSize, currentPage * pageSize)
          .map(({ values, ...row }) => ({
            ...row,
            values: Object.fromEntries(columns.map((column) => [column, values[column] ?? null])),
          })),
      })
    }),
  ]
}
