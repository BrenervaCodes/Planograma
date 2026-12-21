import { productFieldsSchema } from '../../contracts/catalog-validation'
import { dimensionImportFields, productImportFields } from '../../contracts/imports'
import type {
  CsvOptions,
  CsvSample,
  ImportMapping,
  ImportRow,
  ImportRowError,
  ProductImportField,
} from '../../contracts/imports'
import type { Product } from '../../contracts/operations'
import { normalize } from '../http'
import { allowsCategory } from '../catalog-library-data'
import type { StoredCategory } from '../catalog-library-data'

const aliases: Record<ProductImportField, string[]> = {
  sku: ['sku', 'codigo', 'codprod', 'codigoproduto', 'codigodoproduto', 'codigoerp'],
  name: ['nome', 'produto', 'nomeproduto', 'nomedoproduto', 'descricao', 'descprod'],
  category: ['categoria', 'secao', 'category'],
  brand: ['marca', 'brand'],
  supplier: ['fornecedor', 'supplier'],
  ean: ['ean', 'gtin', 'codigodebarras', 'codbarras', 'codigodebarrasgtin'],
  unit: ['unidade', 'un', 'unit'],
  width: ['largura', 'larguramm', 'largmm', 'width'],
  height: ['altura', 'alturamm', 'altmm', 'height'],
  depth: ['profundidade', 'profundidademm', 'profmm', 'depth'],
  active: ['ativo', 'produtoativo', 'status', 'situacao'],
}

export function suggestMapping(columns: string[]) {
  const headers = columns.map((column) => normalize(column).replace(/[^a-z0-9]/g, ''))
  const mapping: ImportMapping = {}
  for (const field of Object.keys(aliases) as ProductImportField[]) {
    const index = headers.findIndex((header) => aliases[field].includes(header))
    if (index !== -1) mapping[field] = index
  }
  return mapping
}

export interface CheckedRow {
  view: ImportRow
  existing?: { id: string; updatedAt: string }
}

const unitValues = new Map([
  ['un', 'un'],
  ['unidade', 'un'],
  ['kg', 'kg'],
  ['quilograma', 'kg'],
  ['l', 'l'],
  ['litro', 'l'],
])
const activeValues = new Map([
  ['sim', true],
  ['1', true],
  ['true', true],
  ['ativo', true],
  ['nao', false],
  ['0', false],
  ['false', false],
  ['inativo', false],
])

function duplicateKeys(values: (string | undefined)[]) {
  const duplicates = new Set<string>()
  const seen = new Set<string>()
  for (const value of values) {
    if (!value) continue
    if (seen.has(value)) duplicates.add(value)
    else seen.add(value)
  }
  return duplicates
}

export function validateProductRows({
  rows,
  columns,
  mapping,
  options,
  products,
  categories,
  createCategories = false,
}: {
  rows: CsvSample[]
  columns: string[]
  mapping: ImportMapping
  options: CsvOptions
  products: Product[]
  categories: StoredCategory[]
  createCategories?: boolean
}): CheckedRow[] {
  const catalog = new Map(products.map((product) => [normalize(product.sku), product]))
  const gtins = new Map(
    products.filter((product) => product.ean).map((product) => [product.ean, product.id]),
  )
  const categoryNames = new Map(categories.map((category) => [normalize(category.name), category]))
  const newCategories = new Map<string, string>()
  const cell = (row: CsvSample, field: ProductImportField) => {
    const index = mapping[field]
    return index === undefined ? undefined : row.cells[index]?.trim()
  }
  const matchedSkus = rows.map((row) => normalize(cell(row, 'sku') ?? ''))
  const duplicateSkus = duplicateKeys(matchedSkus)
  const duplicateGtins = duplicateKeys(rows.map((row) => cell(row, 'ean')))
  const decimalPattern = options.decimal === ',' ? /^\d+(?:,\d+)?$/ : /^\d+(?:\.\d+)?$/

  return rows.map((row, index) => {
    const sku = cell(row, 'sku') ?? ''
    const name = cell(row, 'name') ?? ''
    const inputCategory = cell(row, 'category') ?? ''
    const categoryKey = normalize(inputCategory)
    const matchedCategory = categoryNames.get(categoryKey)
    if (createCategories && categoryKey && !matchedCategory && !newCategories.has(categoryKey))
      newCategories.set(categoryKey, inputCategory)
    const category = matchedCategory?.name ?? newCategories.get(categoryKey)
    const current = catalog.get(matchedSkus[index])
    const mappedGtin = cell(row, 'ean')
    const ean = mappedGtin === undefined ? (current?.ean ?? null) : mappedGtin || null
    const inputUnit = cell(row, 'unit')
    const inputActive = cell(row, 'active')
    const errors: ImportRowError[] = []
    const issue = (field: ProductImportField | null, message: string) =>
      errors.push({ field, message })

    if (row.cells.length !== columns.length)
      issue(null, `A linha tem ${row.cells.length} colunas e o cabeçalho tem ${columns.length}.`)
    if (duplicateSkus.has(matchedSkus[index])) issue('sku', 'SKU repetido no arquivo.')
    if (mappedGtin && duplicateGtins.has(mappedGtin)) issue('ean', 'GTIN repetido no arquivo.')
    if (ean && gtins.has(ean) && gtins.get(ean) !== current?.id)
      issue('ean', 'Este GTIN já pertence a outro SKU no catálogo.')
    if (!category)
      issue(
        'category',
        inputCategory ? 'Categoria não encontrada na empresa.' : 'Informe a categoria.',
      )
    else if (matchedCategory && !allowsCategory(matchedCategory, current?.category))
      issue('category', 'Categoria inativa para novos vínculos.')

    const unit = inputUnit ? unitValues.get(normalize(inputUnit)) : (current?.unit ?? 'un')
    if (!unit) issue('unit', 'Use un, kg ou l para a unidade.')
    const active = inputActive
      ? activeValues.get(normalize(inputActive))
      : (current?.active ?? true)
    if (active === undefined) issue('active', 'Use sim ou não para a situação do produto.')

    let dimensions = current?.dimensions ?? null
    if (mapping.width !== undefined) {
      const values = dimensionImportFields.map((field) => cell(row, field) ?? '')
      if (values.every((value) => !value)) dimensions = null
      else {
        const measurements = values.map((value, position) => {
          if (decimalPattern.test(value)) return Number(value.replace(',', '.'))
          issue(
            dimensionImportFields[position],
            `Informe a dimensão em milímetros com separador decimal ${options.decimal}.`,
          )
          return 0
        })
        dimensions = { width: measurements[0], height: measurements[1], depth: measurements[2] }
      }
    }

    const parsed = productFieldsSchema.safeParse({
      sku,
      name,
      category: category ?? inputCategory,
      ean,
      unit,
      active,
      dimensions,
      brand: cell(row, 'brand') ?? '',
      supplier: cell(row, 'supplier') ?? '',
      imageId: current?.imageId ?? null,
    })
    if (!parsed.success)
      for (const detail of parsed.error.issues) {
        const key = (
          detail.path[0] === 'dimensions' ? detail.path[1] : detail.path[0]
        ) as ProductImportField
        const field = Object.hasOwn(productImportFields, key) ? key : null
        if (errors.some((item) => item.field === field)) continue
        issue(
          field,
          detail.code === 'too_big'
            ? `Valor acima do limite permitido (${detail.maximum}).`
            : detail.message,
        )
      }

    const product = parsed.success && !errors.length ? parsed.data : null
    return {
      view: {
        line: row.line,
        sku,
        name,
        category: category ?? inputCategory,
        errors,
        product,
        action: product ? (current ? 'update' : 'insert') : 'invalid',
      },
      existing: current && { id: current.id, updatedAt: current.updatedAt },
    }
  })
}
