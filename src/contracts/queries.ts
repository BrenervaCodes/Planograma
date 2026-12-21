export const querySources = { products: 'Produtos', assortment: 'Sortimento' } as const
export type QuerySource = keyof typeof querySources

export const queryColumnLabels = {
  sku: 'SKU',
  name: 'Produto',
  ean: 'GTIN',
  category: 'Categoria',
  brand: 'Marca',
  supplier: 'Fornecedor',
  unit: 'Unidade',
  active: 'Situação',
  width: 'Largura (mm)',
  height: 'Altura (mm)',
  depth: 'Profundidade (mm)',
  updatedAt: 'Atualizado em',
  storeName: 'Loja',
  storeCode: 'Código ERP da loja',
  price: 'Preço',
  stock: 'Estoque',
} as const
export type QueryColumn = keyof typeof queryColumnLabels
export type QueryDirection = 'asc' | 'desc'

export const queryColumns = {
  products: [
    'sku',
    'name',
    'ean',
    'category',
    'brand',
    'supplier',
    'unit',
    'active',
    'width',
    'height',
    'depth',
    'updatedAt',
  ],
  assortment: [
    'storeName',
    'storeCode',
    'sku',
    'name',
    'ean',
    'category',
    'brand',
    'unit',
    'stock',
    'price',
    'active',
  ],
} as const satisfies Record<QuerySource, readonly QueryColumn[]>

export const defaultQueryColumns = {
  products: ['sku', 'name', 'category', 'brand', 'supplier', 'active'],
  assortment: ['storeName', 'sku', 'name', 'category', 'stock', 'price', 'active'],
} as const satisfies Record<QuerySource, readonly QueryColumn[]>

export const queryPageSizes = [10, 25, 50, 100] as const

export interface QueryFilters {
  search?: string
  category?: string
  brand?: string
  status?: 'active' | 'inactive'
  supplier?: string
  dimensions?: 'complete' | 'missing'
  storeIds?: string[]
  stock?: 'in_stock' | 'out_of_stock'
  minPrice?: number
  maxPrice?: number
}

export interface QuerySort {
  column: QueryColumn
  direction: QueryDirection
}

export interface QueryRequest {
  source: QuerySource
  columns: QueryColumn[]
  filters: QueryFilters
  sort: QuerySort
  page: number
  pageSize: number
}

export interface QueryOptions {
  categories: string[]
  brands: string[]
  suppliers: string[]
  stores: { id: string; name: string; code: string }[]
}

export type QueryValue = string | number | boolean | null

export interface QueryRow {
  id: string
  productId: string
  storeId?: string
  values: Partial<Record<QueryColumn, QueryValue>>
}
