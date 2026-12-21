import { z } from 'zod'
import { fixtureTypes, productUnits } from './operations'
import type { FixtureType, ProductUnit } from './operations'

const optionalCode = z
  .string()
  .trim()
  .transform((value) => value || null)

function validGtin(code: string) {
  if (!/^\d{8}$|^\d{12,14}$/.test(code)) return false
  const digits = [...code].map(Number)
  const check = digits.pop()
  const total = digits
    .reverse()
    .reduce((sum, digit, index) => sum + digit * (index % 2 === 0 ? 3 : 1), 0)
  return (10 - (total % 10)) % 10 === check
}

export const gtin = z
  .string()
  .trim()
  .refine(validGtin, 'Informe um GTIN válido, incluindo o dígito verificador.')
const label = z.string().trim().min(1, 'Preencha este campo.').max(120)
const millimeters = z.number().finite().positive('Informe uma dimensão maior que zero.').max(30000)
const dimensions = z.object({ width: millimeters, height: millimeters, depth: millimeters })

export const productFieldsSchema = z.object({
  sku: z.string().trim().min(1, 'Informe o SKU.').max(40),
  ean: gtin.nullable(),
  name: label,
  category: label,
  brand: label,
  supplier: label,
  unit: z.enum(Object.keys(productUnits) as ProductUnit[]),
  dimensions: dimensions.nullable(),
  imageId: z.string().min(1).nullable(),
  active: z.boolean(),
})

export const productEditorSchema = productFieldsSchema.extend({
  ean: optionalCode.pipe(gtin.nullable()),
})

export const fixtureFieldsSchema = z.object({
  code: z.string().trim().min(1, 'Informe o código.').max(30),
  name: label,
  type: z.enum(Object.keys(fixtureTypes) as FixtureType[]),
  dimensions,
  shelfCount: z.number().int('Informe um número inteiro.').min(0).max(200),
  active: z.boolean(),
})
