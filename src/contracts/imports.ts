import type { ProductFields } from './operations'

export const csvUploadLimit = 5 * 1024 * 1024

export const productImportFields = {
  sku: 'SKU',
  name: 'Nome do produto',
  category: 'Categoria',
  brand: 'Marca',
  supplier: 'Fornecedor',
  ean: 'Código de barras (GTIN)',
  unit: 'Unidade',
  width: 'Largura (mm)',
  height: 'Altura (mm)',
  depth: 'Profundidade (mm)',
  active: 'Produto ativo',
} as const

export type ProductImportField = keyof typeof productImportFields
export const requiredImportFields = ['sku', 'name', 'category', 'brand', 'supplier'] as const
export const dimensionImportFields = ['width', 'height', 'depth'] as const
export type ImportMapping = Partial<Record<ProductImportField, number>>

export function mappingProblem(mapping: ImportMapping, columnCount: number) {
  const missing = requiredImportFields.filter((field) => mapping[field] === undefined)
  if (missing.length)
    return `Mapeie os campos obrigatórios: ${missing.map((field) => productImportFields[field]).join(', ')}.`
  const indexes = Object.values(mapping)
  if (indexes.some((index) => !Number.isInteger(index) || index < 0 || index >= columnCount)) {
    return 'Selecione apenas colunas existentes no arquivo.'
  }
  if (new Set(indexes).size !== indexes.length)
    return 'Cada coluna pode ser mapeada para apenas um campo.'
  const dimensions = dimensionImportFields.filter((field) => mapping[field] !== undefined)
  if (dimensions.length > 0 && dimensions.length !== dimensionImportFields.length)
    return 'Mapeie largura, altura e profundidade juntas.'
  return null
}

export interface CsvOptions {
  delimiter: ';' | ','
  decimal: ',' | '.'
  encoding: 'utf-8' | 'windows-1252'
}

export const importStatuses = {
  uploaded: 'Aguardando mapeamento',
  validated: 'Validação concluída',
  processing: 'Processando',
  completed: 'Concluída',
  completed_with_errors: 'Concluída com erros',
  failed: 'Falhou',
} as const

export type ImportStatus = keyof typeof importStatuses

export interface ImportSummary {
  id: string
  type: 'products'
  fileName: string
  status: ImportStatus
  createdBy: string
  createdAt: string
  updatedAt: string
  finishedAt: string | null
  total: number
  result: { inserted: number; updated: number; skipped: number } | null
}

export interface CsvSample {
  line: number
  cells: string[]
}

export interface ImportValidation {
  revision: number
  inserted: number
  updated: number
  invalid: number
}

export interface ImportJob extends ImportSummary {
  options: CsvOptions
  columns: string[]
  sample: CsvSample[]
  suggestedMapping: ImportMapping
  mapping: ImportMapping | null
  validation: ImportValidation | null
  failure: string | null
  createCategories?: boolean
}

export interface ImportRowError {
  field: ProductImportField | null
  message: string
}

export interface ImportRow {
  line: number
  sku: string
  name: string
  category: string
  action: 'insert' | 'update' | 'invalid'
  errors: ImportRowError[]
  product: ProductFields | null
}
