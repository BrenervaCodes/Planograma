import { PDFDocument, PageSizes, StandardFonts, rgb } from 'pdf-lib'
import type { PDFFont, PDFImage, PDFPage } from 'pdf-lib'
import { productName } from '../../app/config/brand'
import { preferredProductImage } from '../../contracts/catalog-library'
import type { FixtureModule } from '../../contracts/fixture-geometry'
import type { DraftGeometry, Placement } from '../../contracts/planning'
import { placementRectangle, shelfIndex } from '../../engine/planogram'
import { libraryApi } from '../../services/api/catalog-library'
import type { CompanyScope } from '../../services/api/client'

export interface PlanogramPdfInput {
  name: string
  code: string
  store: string
  category: string
  revisionLabel: string
  geometry: DraftGeometry
  placements: Placement[]
}

const ink = rgb(0.09, 0.17, 0.13)
const muted = rgb(0.31, 0.38, 0.34)
const green = rgb(0.13, 0.4, 0.29)
const line = rgb(0.74, 0.8, 0.76)
const pale = rgb(0.96, 0.98, 0.97)
const white = rgb(1, 1, 1)
const margin = 36
const bottom = 69
const millimeters = new Intl.NumberFormat('pt-BR', { maximumFractionDigits: 2 })

interface PdfFonts {
  regular: PDFFont
  bold: PDFFont
}

function supportedText(value: string, font: PDFFont) {
  const characters = new Set(font.getCharacterSet())
  return Array.from(value.normalize('NFC'), (letter) =>
    characters.has(letter.codePointAt(0)!) ? letter : ' ',
  )
    .join('')
    .replace(/\s+/g, ' ')
    .trim()
}

function fitText(value: string, font: PDFFont, size: number, width: number) {
  const text = supportedText(value, font)
  if (font.widthOfTextAtSize(text, size) <= width) return text
  if (font.widthOfTextAtSize('…', size) > width) return ''
  let end = text.length - 1
  while (end > 0 && font.widthOfTextAtSize(text.slice(0, end) + '…', size) > width) end--
  return text.slice(0, end).trimEnd() + '…'
}

function wrapText(value: string, font: PDFFont, size: number, width: number) {
  const lines: string[] = []
  let line = ''
  for (const word of supportedText(value, font).split(' ')) {
    const combined = line ? `${line} ${word}` : word
    if (font.widthOfTextAtSize(combined, size) <= width) {
      line = combined
      continue
    }
    if (line) lines.push(line)
    line = ''
    for (const character of word) {
      if (font.widthOfTextAtSize(line + character, size) > width && line) {
        lines.push(line)
        line = ''
      }
      line += character
    }
  }
  if (line) lines.push(line)
  return lines.length ? lines : ['-']
}

function pageRule(page: PDFPage, y: number) {
  page.drawLine({
    start: { x: margin, y },
    end: { x: page.getWidth() - margin, y },
    thickness: 0.7,
    color: line,
  })
}

function pageHeader(page: PDFPage, input: PlanogramPdfInput, fonts: PdfFonts, section: string) {
  const top = page.getHeight()
  const width = page.getWidth() - 2 * margin
  const text = (label: string, y: number, size: number, font = fonts.regular, color = ink) =>
    page.drawText(fitText(label, font, size, width), { x: margin, y, size, font, color })

  text(`PRATELEIRA  /  ${section}`, top - 39, 9, fonts.bold, green)
  text(input.name, top - 70, 24, fonts.bold)
  text(`${input.store}  /  ${input.category}`, top - 88, 11)
  text(`${input.code}  /  ${input.revisionLabel}`, top - 105, 9, fonts.regular, muted)
  pageRule(page, top - 116)
}

interface AssemblyRow {
  name: string
  sku: string
  facings: number
}

function assemblySections(input: PlanogramPdfInput) {
  const placements = new Map<string, Placement[]>()
  for (const item of input.placements) {
    const shelf = placements.get(item.shelfId)
    if (shelf) shelf.push(item)
    else placements.set(item.shelfId, [item])
  }

  return [...input.geometry.modules]
    .sort((left, right) => left.x - right.x)
    .flatMap((module) =>
      [...module.shelves]
        .sort((left, right) => right.elevation - left.elevation || left.x - right.x)
        .flatMap((shelf) => {
          const items = placements.get(shelf.id)
          if (!items?.length) return []
          const rows = new Map<string, AssemblyRow>()
          for (const item of items.sort((left, right) => left.x - right.x)) {
            const key = JSON.stringify([item.productId, item.product.sku])
            const row = rows.get(key)
            if (row) row.facings += item.facings
            else
              rows.set(key, {
                name: item.product.name,
                sku: item.product.sku,
                facings: item.facings,
              })
          }
          return [{ module, shelf, rows: [...rows.values()] }]
        }),
    )
}

function drawAssemblyList(pdf: PDFDocument, input: PlanogramPdfInput, fonts: PdfFonts) {
  const sections = assemblySections(input)
  if (!sections.length) return

  const [width, height] = PageSizes.A4
  const tableWidth = width - 2 * margin
  const productWidth = tableWidth * 0.65
  const skuWidth = tableWidth * 0.21
  const facingRight = width - margin - 9
  const rowSize = 10
  const lineHeight = 13
  const columnHeaderHeight = 20
  const pageTop = height - 134

  function startPage() {
    const page = pdf.addPage(PageSizes.A4)
    pageHeader(page, input, fonts, 'LISTA DE MONTAGEM')
    pageRule(page, 53)
    page.drawText('Lista de montagem', {
      x: margin,
      y: 37,
      size: 9,
      font: fonts.bold,
      color: green,
    })
    return page
  }

  let page = startPage()
  let y = pageTop
  let currentModule = ''
  for (const { module, shelf, rows } of sections) {
    const moduleHeading = wrapText(module.name, fonts.bold, 13, tableWidth)
    const shelfLabel = `${shelf.name} / ${millimeters.format(shelf.elevation)} mm de altura`
    const shelfHeading = wrapText(shelfLabel, fonts.bold, 10, tableWidth - 18)
    const moduleHeaderHeight = moduleHeading.length * 17 + 6
    const shelfHeaderHeight = shelfHeading.length * 13 + 9
    let showHeaders = true
    for (const row of rows) {
      const name = wrapText(row.name, fonts.regular, rowSize, productWidth - 18)
      const sku = wrapText(row.sku, fonts.regular, rowSize, skuWidth - 18)
      const rowHeight = Math.max(name.length, sku.length) * lineHeight + 10
      const headerHeight =
        shelfHeaderHeight +
        columnHeaderHeight +
        (currentModule !== module.id ? moduleHeaderHeight : 0)
      if (y - rowHeight - (showHeaders ? headerHeight : 0) < bottom) {
        page = startPage()
        y = pageTop
        currentModule = ''
        showHeaders = true
      }
      if (showHeaders) {
        if (currentModule !== module.id) {
          moduleHeading.forEach((label, index) =>
            page.drawText(label, {
              x: margin,
              y: y - 12 - index * 17,
              size: 13,
              font: fonts.bold,
              color: green,
            }),
          )
          currentModule = module.id
          y -= moduleHeaderHeight
        }
        page.drawRectangle({
          x: margin,
          y: y - shelfHeaderHeight,
          width: tableWidth,
          height: shelfHeaderHeight,
          color: pale,
        })
        shelfHeading.forEach((label, index) =>
          page.drawText(label, {
            x: margin + 9,
            y: y - 15 - index * 13,
            size: 10,
            font: fonts.bold,
            color: ink,
          }),
        )
        y -= shelfHeaderHeight
        for (const [label, x] of [
          ['Produto', margin + 9],
          ['SKU', margin + productWidth + 9],
          ['Frentes', facingRight - fonts.bold.widthOfTextAtSize('Frentes', 9)],
        ] as const) {
          page.drawText(label, { x, y: y - 13, size: 9, font: fonts.bold, color: muted })
        }
        y -= columnHeaderHeight
        pageRule(page, y)
        showHeaders = false
      }

      const baseline = y - 15
      name.forEach((value, index) =>
        page.drawText(value, {
          x: margin + 9,
          y: baseline - index * lineHeight,
          size: rowSize,
          font: fonts.regular,
          color: ink,
        }),
      )
      sku.forEach((value, index) =>
        page.drawText(value, {
          x: margin + productWidth + 9,
          y: baseline - index * lineHeight,
          size: rowSize,
          font: fonts.regular,
          color: ink,
        }),
      )
      const facings = row.facings.toLocaleString('pt-BR')
      page.drawText(facings, {
        x: facingRight - fonts.bold.widthOfTextAtSize(facings, rowSize),
        y: baseline,
        size: rowSize,
        font: fonts.bold,
        color: ink,
      })
      y -= rowHeight
      pageRule(page, y)
    }
    y -= 12
  }
}

function groupModules(modules: FixtureModule[], availableWidth: number) {
  const ordered = [...modules].sort((left, right) => left.x - right.x)
  const groups: FixtureModule[][] = []
  for (const module of ordered) {
    const group = groups.at(-1)
    if (group && module.x + module.width - group[0].x <= availableWidth + 0.001) group.push(module)
    else groups.push([module])
  }
  return groups
}

async function embedThumbnail(pdf: PDFDocument, blob: Blob) {
  if (blob.type === 'image/jpeg') return pdf.embedJpg(await blob.arrayBuffer())
  if (blob.type === 'image/png') return pdf.embedPng(await blob.arrayBuffer())

  const url = URL.createObjectURL(blob)
  try {
    const image = new Image()
    image.src = url
    await image.decode()
    const scale = Math.min(1, 720 / Math.max(image.naturalWidth, image.naturalHeight))
    const canvas = document.createElement('canvas')
    canvas.width = Math.max(1, Math.round(image.naturalWidth * scale))
    canvas.height = Math.max(1, Math.round(image.naturalHeight * scale))
    const context = canvas.getContext('2d')
    if (!context) throw new Error('Conversão de imagem indisponível.')
    context.drawImage(image, 0, 0, canvas.width, canvas.height)
    return await pdf.embedPng(canvas.toDataURL('image/png'))
  } finally {
    URL.revokeObjectURL(url)
  }
}

async function loadPhotos(
  pdf: PDFDocument,
  placements: Placement[],
  scope: CompanyScope,
  signal: AbortSignal,
) {
  const ids = [...new Set(placements.map((item) => item.productId))]
  const photos = new Map<string, PDFImage>()
  const thumbnails = new Map<string, Promise<PDFImage>>()
  let unavailable = 0

  for (let offset = 0; offset < ids.length; offset += 6) {
    signal.throwIfAborted()
    await Promise.all(
      ids.slice(offset, offset + 6).map(async (id) => {
        try {
          const image = preferredProductImage(await libraryApi.productImages(scope, id, signal))
          if (!image) return
          let photo = thumbnails.get(image.id)
          if (!photo) {
            photo = libraryApi
              .content(scope, image.id, 'thumbnail', signal)
              .then((blob) => embedThumbnail(pdf, blob))
            thumbnails.set(image.id, photo)
          }
          photos.set(id, await photo)
        } catch {
          signal.throwIfAborted()
          unavailable++
        }
      }),
    )
  }
  return { photos, unavailable }
}

function drawProduct(
  page: PDFPage,
  item: Placement,
  bounds: { x: number; y: number; width: number; height: number },
  font: PDFFont,
  photo?: PDFImage,
) {
  const { x, y, width, height } = bounds
  const tileWidth = width / item.facings
  const tileHeight = height / item.stacks
  page.drawRectangle({ ...bounds, color: pale })
  if (photo) {
    if (tileWidth < 1.5 || tileHeight < 1.5) page.drawImage(photo, bounds)
    else
      for (let stack = 0; stack < item.stacks; stack++) {
        for (let face = 0; face < item.facings; face++) {
          page.drawImage(photo, {
            x: x + face * tileWidth,
            y: y + stack * tileHeight,
            width: tileWidth,
            height: tileHeight,
          })
        }
      }
  } else if (height > 2 && width > 3) {
    const sku = supportedText(item.product.sku, font)
    const size = Math.min(8, height * 0.57, (width - 2) / font.widthOfTextAtSize(sku, 1))
    page.drawText(sku, {
      x: x + (width - font.widthOfTextAtSize(sku, size)) / 2,
      y: y + (height - size) / 2,
      size,
      font,
      color: green,
    })
  }
  page.drawRectangle({
    ...bounds,
    borderColor: green,
    borderWidth: Math.min(0.45, width / 4, height / 4),
  })
}

export async function createPlanogramPdf(
  input: PlanogramPdfInput,
  scope: CompanyScope,
  includePhotos: boolean,
  signal: AbortSignal,
) {
  const { dimensions, modules } = input.geometry
  if (!modules.length) throw new Error('Adicione uma gôndola para exportar o planograma.')
  const [portraitWidth, portraitHeight] = PageSizes.A4
  const portrait = modules.length === 1 && modules[0].width / modules[0].height <= 0.95
  const [pageWidth, pageHeight] = portrait
    ? [portraitWidth, portraitHeight]
    : [portraitHeight, portraitWidth]
  const contentWidth = pageWidth - 2 * margin
  const drawingHeight = pageHeight - 146 - bottom
  const widest = modules.reduce((width, module) => Math.max(width, module.width), 0)
  const scale = Math.min(drawingHeight / dimensions.height, contentWidth / widest)
  const groups = groupModules(modules, contentWidth / scale)
  const shelves = shelfIndex(modules)
  const pdf = await PDFDocument.create()
  const regular = await pdf.embedFont(StandardFonts.Helvetica)
  const bold = await pdf.embedFont(StandardFonts.HelveticaBold)
  const fonts = { regular, bold }
  const { photos, unavailable } = includePhotos
    ? await loadPhotos(pdf, input.placements, scope, signal)
    : { photos: new Map<string, PDFImage>(), unavailable: 0 }
  signal.throwIfAborted()
  pdf.setTitle(input.name)
  pdf.setSubject(`${input.code} - ${input.store}`)
  pdf.setCreator(productName)
  pdf.setLanguage('pt-BR')

  let displayed = 0
  for (const group of groups) {
    const page = pdf.addPage([pageWidth, pageHeight])
    const end = group[group.length - 1]
    const groupStart = group[0].x
    const drawingWidth = (end.x + end.width - groupStart) * scale
    const groupLeft = margin + (contentWidth - drawingWidth) / 2
    const groupIds = new Set(group.map((module) => module.id))
    pageHeader(page, input, fonts, 'PLANOGRAMA')

    for (const module of group) {
      const x = groupLeft + (module.x - groupStart) * scale
      const width = module.width * scale
      const height = module.height * scale
      page.drawRectangle({
        x,
        y: bottom,
        width,
        height,
        color: white,
        borderColor: line,
        borderWidth: 0.7,
      })
      const name = fitText(
        `${module.name} / ${millimeters.format(module.width)} × ${millimeters.format(module.height)} mm`,
        bold,
        8,
        width,
      )
      page.drawText(name, { x, y: bottom + height + 7, size: 8, font: bold, color: green })
      for (const shelf of module.shelves) {
        page.drawRectangle({
          x: x + shelf.x * scale,
          y: bottom + shelf.elevation * scale,
          width: shelf.width * scale,
          height: shelf.thickness * scale,
          color: muted,
        })
      }
    }

    for (const item of input.placements) {
      const target = shelves.get(item.shelfId)
      if (!target || !groupIds.has(target.module.id)) continue
      const rect = placementRectangle(item, target)
      drawProduct(
        page,
        item,
        {
          x: groupLeft + (rect.left - groupStart) * scale,
          y: bottom + rect.bottom * scale,
          width: rect.width * scale,
          height: rect.height * scale,
        },
        bold,
        photos.get(item.productId),
      )
    }

    pageRule(page, 53)
    const range =
      group.length === 1 ? String(displayed + 1) : `${displayed + 1}-${displayed + group.length}`
    page.drawText(`Vista frontal  /  Gôndolas ${range} de ${modules.length}`, {
      x: margin,
      y: 37,
      size: 9,
      font: bold,
      color: green,
    })
    page.drawText('SKU nas exposições sem foto.', {
      x: margin,
      y: 23,
      size: 8,
      font: regular,
      color: muted,
    })
    displayed += group.length
  }

  drawAssemblyList(pdf, input, fonts)
  const pages = pdf.getPages()
  for (const [index, page] of pages.entries()) {
    const pageNumber = `Página ${index + 1} de ${pages.length}`
    page.drawText(pageNumber, {
      x: page.getWidth() - margin - regular.widthOfTextAtSize(pageNumber, 9),
      y: 37,
      size: 9,
      font: regular,
      color: muted,
    })
  }

  const bytes = await pdf.save()
  return { blob: new Blob([Uint8Array.from(bytes)], { type: 'application/pdf' }), unavailable }
}
