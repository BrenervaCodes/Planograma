// @vitest-environment node
import { PDFArray, PDFDocument, PDFRawStream, decodePDFRawStream } from 'pdf-lib'
import type { PDFPage } from 'pdf-lib'
import { expect, it } from 'vitest'
import type { FixtureModule, FixtureShelf } from '../contracts/fixture-geometry'
import type { Placement } from '../contracts/planning'
import { createPlanogramPdf } from '../features/planning/planogram-pdf'

const dimensions = { width: 1300, height: 1800, depth: 450 }

function shelf(id: string, name: string, elevation: number): FixtureShelf {
  return {
    id,
    name,
    elevation,
    x: 0,
    width: dimensions.width,
    depth: dimensions.depth,
    thickness: 25,
    capacityKg: null,
  }
}

function moduleAt(id: string, name: string, x: number, shelves: FixtureShelf[]): FixtureModule {
  return { id, name, x, ...dimensions, shelves }
}

function placement(
  id: string,
  shelfId: string,
  x: number,
  facings: number,
  sku: string,
  name: string,
): Placement {
  return {
    id,
    productId: sku,
    shelfId,
    x,
    facings,
    rows: 2,
    stacks: 2,
    rotation: 0,
    product: { sku, name, dimensions: { width: 15, height: 80, depth: 50 } },
  }
}

async function buildPdf(modules: FixtureModule[], placements: Placement[]) {
  const width = Math.max(...modules.map((module) => module.x + module.width))
  const { blob } = await createPlanogramPdf(
    {
      name: 'Exposição de teste',
      code: 'PL-TESTE',
      store: 'Loja de teste',
      category: 'Bebidas',
      revisionLabel: 'v1 / Revisão 1',
      geometry: { dimensions: { ...dimensions, width }, modules },
      placements,
    },
    { companyId: 'demo' },
    false,
    new AbortController().signal,
  )
  return PDFDocument.load(await blob.arrayBuffer())
}

function pageText(page: PDFPage) {
  const content = page.node.Contents()
  const streams = (
    content instanceof PDFArray
      ? content.asArray().map((entry) => page.doc.context.lookup(entry))
      : [content]
  ).filter((entry): entry is PDFRawStream => entry instanceof PDFRawStream)
  const decoder = new TextDecoder('windows-1252')
  const operators = streams
    .map((stream) => decoder.decode(decodePDFRawStream(stream).decode()))
    .join('\n')
  return Array.from(operators.matchAll(/<([\dA-F]+)>\s+Tj/gi), ([, hex]) =>
    decoder.decode(Buffer.from(hex, 'hex')),
  )
}

it('ordena a lista pela posição no desenho e soma frentes do mesmo SKU por prateleira', async () => {
  const modules = [
    moduleAt('right', 'Gôndola direita', 1300, [shelf('middle', 'Prateleira central', 900)]),
    moduleAt('left', 'Gôndola esquerda', 0, [
      shelf('bottom', 'Prateleira inferior', 300),
      shelf('top', 'Prateleira superior', 1200),
    ]),
  ]
  const file = await buildPdf(modules, [
    placement('right', 'middle', 0, 3, '001003', 'Água'),
    placement('last', 'top', 280, 3, '001001', 'Café'),
    placement('bottom', 'bottom', 0, 4, '001001', 'Café'),
    placement('other', 'top', 120, 1, '001002', 'Chá'),
    placement('first', 'top', 0, 2, '001001', 'Café'),
  ])
  const text = pageText(file.getPages().at(-1)!)
  expect(text.slice(text.indexOf('Gôndola esquerda'), -1)).toEqual([
    'Gôndola esquerda',
    'Prateleira superior / 1.200 mm de altura',
    'Produto',
    'SKU',
    'Frentes',
    'Café',
    '001001',
    '5',
    'Chá',
    '001002',
    '1',
    'Prateleira inferior / 300 mm de altura',
    'Produto',
    'SKU',
    'Frentes',
    'Café',
    '001001',
    '4',
    'Gôndola direita',
    'Prateleira central / 900 mm de altura',
    'Produto',
    'SKU',
    'Frentes',
    'Água',
    '001003',
    '3',
  ])
  expect(text.at(-1)).toBe('Página 2 de 2')
})

it('mantém todos os itens e repete os cabeçalhos quando a prateleira ocupa várias páginas', async () => {
  const module = moduleAt('long', 'Gôndola de bebidas', 0, [
    shelf('stock', 'Prateleira principal', 500),
  ])
  const suffix = 'AROMÁTICO'.repeat(12)
  const items = Array.from({ length: 60 }, (_, index) =>
    placement(
      String(index),
      'stock',
      15 * index,
      1,
      `SKU-${index + 1}`,
      index === 0 ? `Café ${suffix}` : `Produto ${index + 1}`,
    ),
  )
  const pdf = await buildPdf([module], items)
  const appendix = pdf.getPages().slice(1).map(pageText)
  expect(appendix.length).toBeGreaterThan(1)
  for (const text of appendix) {
    expect(text).toContain('Gôndola de bebidas')
    expect(text).toContain('Prateleira principal / 500 mm de altura')
    expect(text).toContain('Frentes')
  }
  expect(appendix.flat().filter((label) => /^SKU-\d+$/.test(label))).toEqual(
    items.map((item) => item.product.sku),
  )
  const first = appendix[0]
  const title = first.slice(first.indexOf('Frentes') + 1, first.indexOf('SKU-1'))
  expect(title.length).toBeGreaterThan(1)
  expect(title.join('').replaceAll(' ', '')).toBe(`Café${suffix}`)
})
