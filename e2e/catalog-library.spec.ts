import { expect, test } from './support'
import type { Page } from '@playwright/test'
import { readFile } from 'node:fs/promises'
import { PDFDict, PDFDocument, PDFName } from 'pdf-lib'

const png = Buffer.from(
  'iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR4nGPQSnP5DwADZgHU8mu8OwAAAABJRU5ErkJggg==',
  'base64',
)

async function uploadImage(page: Page, name: string, buffer = png) {
  await page
    .getByLabel('Arquivo de imagem')
    .setInputFiles({ name: 'embalagem.png', mimeType: 'image/png', buffer })
  await page.getByLabel('Nome da imagem').fill(name)
  await page.getByLabel('Texto alternativo').fill('Embalagem ilustrativa')
  await page.getByRole('button', { name: 'Enviar arquivo' }).click()
  await expect(page.getByRole('heading', { name, exact: true })).toBeVisible()
}

async function linkColaFront(page: Page) {
  await page.getByRole('button', { name: 'Vincular a produto' }).click()
  const dialog = page.getByRole('dialog', { name: 'Vincular imagem a produto' })
  // Pelo nome também acha: antes, só o SKU ou GTIN exato encontrava o produto.
  await dialog.getByLabel('SKU, GTIN ou nome').fill('cola original')
  await dialog.getByRole('button', { name: 'Buscar produto' }).click()
  await expect(dialog.getByRole('radio', { name: /Cola original 1,5 L/ })).toBeVisible()
  await dialog.getByLabel('SKU, GTIN ou nome').fill('010001')
  await dialog.getByRole('button', { name: 'Buscar produto' }).click()
  await expect(dialog.getByRole('radio').first()).toHaveAccessibleName(/Cola original 350 ml/)
  await dialog.getByRole('radio', { name: /Cola original 350 ml/ }).check()
  await dialog.getByRole('button', { name: 'Vincular imagem', exact: true }).click()
  await expect(page.getByText('Imagem vinculada ao produto.')).toBeVisible()
}

async function openReferencePlanogram(page: Page) {
  await page
    .getByRole('navigation', { name: 'Principal' })
    .getByRole('link', { name: 'Planogramas' })
    .click()
  await page.getByRole('combobox', { name: 'Loja', exact: true }).selectOption('horizonte-loja-2')
  await page
    .getByRole('link', { name: 'Refrigerantes – Modelo de referência', exact: true })
    .click()
  await page.getByRole('link', { name: 'Ver disposição' }).click()
}

test('cria, renomeia, inativa e reativa categorias', async ({ page }) => {
  await page.goto('/categorias')
  await page.getByRole('link', { name: 'Nova categoria' }).click()
  await page.getByLabel('Nome da categoria').fill('Bebidas especiais')
  await page.getByLabel('Descrição').fill('Produtos de edição limitada')
  await page.getByRole('button', { name: 'Salvar categoria' }).click()
  await expect(page.getByRole('heading', { name: 'Bebidas especiais' })).toBeVisible()

  await page.getByRole('button', { name: 'Editar categoria' }).click()
  await page.getByLabel('Nome da categoria').fill('Bebidas sazonais')
  await page.getByRole('checkbox', { name: 'Categoria ativa' }).uncheck()
  await page.getByRole('button', { name: 'Salvar categoria' }).click()
  await expect(page.getByRole('heading', { name: 'Bebidas sazonais' })).toBeVisible()
  await expect(page.getByText('Inativa', { exact: true })).toBeVisible()
  await page.getByRole('button', { name: 'Editar categoria' }).click()
  await page.getByRole('checkbox', { name: 'Categoria ativa' }).check()
  await page.getByRole('button', { name: 'Salvar categoria' }).click()
  await expect(page.getByText('Ativa', { exact: true })).toBeVisible()

  await page
    .getByRole('navigation', { name: 'Principal' })
    .getByRole('link', { name: 'Importação de produtos', exact: true })
    .click()
  await page.getByRole('link', { name: 'Consultar produtos' }).click()
  await page.getByRole('link', { name: 'Novo produto' }).click()
  await expect(
    page
      .getByRole('combobox', { name: 'Categoria', exact: true })
      .getByRole('option', { name: 'Bebidas sazonais' }),
  ).toHaveCount(1)
})

test('envia uma imagem, vincula por SKU e gerencia posições pelo produto', async ({ page }) => {
  await page.goto('/imagens')
  await page.getByRole('link', { name: 'Enviar imagem' }).click()
  await uploadImage(page, 'Frente da embalagem')
  const preview = page.getByRole('img', { name: 'Embalagem ilustrativa' })
  await expect
    .poll(() => preview.evaluate((element: HTMLImageElement) => element.naturalWidth))
    .toBeGreaterThan(0)
  // A imagem fica dentro da moldura: antes, ela crescia até a largura da moldura
  // e, se fosse mais alta que larga, cobria o conteúdo abaixo.
  const frame = await page.locator('.library-preview', { has: preview }).boundingBox()
  const shown = await preview.boundingBox()
  expect(shown && frame && shown.height <= frame.height + 1).toBe(true)

  await linkColaFront(page)
  await page
    .getByRole('region', { name: 'Produtos vinculados à imagem' })
    .getByRole('link', { name: 'Cola original 350 ml' })
    .click()
  const photos = page.getByRole('region', { name: 'Imagens do produto' })
  const front = photos
    .locator('article')
    .filter({ has: page.getByRole('heading', { name: 'Frontal' }) })
  await expect(front.getByText('Frente da embalagem')).toBeVisible()
  await photos.getByRole('button', { name: 'Vincular imagem lateral' }).click()
  await page
    .getByRole('dialog', { name: 'Selecionar imagem lateral' })
    .getByRole('button', { name: 'Selecionar Frente da embalagem' })
    .click()
  await expect(
    photos
      .locator('article')
      .filter({ has: page.getByRole('heading', { name: 'Lateral' }) })
      .getByText('Frente da embalagem'),
  ).toBeVisible()
  await front.getByRole('button', { name: 'Desvincular imagem frontal' }).click()
  await expect(front.getByText('Sem imagem')).toBeVisible()
  await openReferencePlanogram(page)
  const catalog = page.getByRole('region', { name: 'Produtos' })
  await expect(
    catalog
      .getByRole('listitem')
      .filter({ hasText: 'Cola original 350 ml' })
      .locator('.planogram-photo-content'),
  ).toHaveCSS('background-image', /blob:/)
  const placement = page
    .getByRole('region', { name: 'Vista frontal' })
    .getByRole('button', { name: /Cola original 350 ml, Módulo 1/ })
  await placement.scrollIntoViewIfNeeded()
  await expect(placement.locator('.planogram-photo-content')).toHaveCSS('background-image', /blob:/)
})

test('envia várias imagens e vincula cada uma ao produto do SKU do nome do arquivo', async ({
  page,
}) => {
  await page.goto('/planogramas')
  await page
    .getByRole('navigation', { name: 'Principal' })
    .getByRole('link', { name: 'Importação de produtos', exact: true })
    .click()
  await page.getByRole('link', { name: 'Imagens', exact: true }).click()
  await expect(page.getByRole('heading', { name: 'Biblioteca de imagens' })).toBeVisible()
  await page.getByRole('link', { name: 'Enviar várias' }).click()
  await page.getByLabel('Arquivos de imagem').setInputFiles([
    { name: '010001.png', mimeType: 'image/png', buffer: png },
    { name: '2000000001029.png', mimeType: 'image/png', buffer: png },
    { name: '999999.png', mimeType: 'image/png', buffer: png },
    { name: '010001.webp', mimeType: 'image/webp', buffer: png },
    { name: 'leia-me.txt', mimeType: 'text/plain', buffer: Buffer.from('texto') },
  ])
  const results = page.getByRole('table')
  const row = (file: string) => results.getByRole('row').filter({ hasText: file })
  await expect(row('010001.webp')).toContainText('Outro arquivo deste envio já usa este SKU.')
  await expect(row('leia-me.txt')).toContainText('Use um arquivo PNG, JPEG ou WebP.')

  await page.getByRole('button', { name: 'Enviar 3 imagens' }).click()
  await expect(page.getByText('5 arquivos · 2 vinculados · 3 com problema')).toBeVisible()
  await expect(row('2000000001029.png')).toContainText('010002 – Cola original 1,5 L')
  await expect(row('999999.png')).toContainText(
    'Nenhum produto com o SKU ou GTIN 999999 na empresa.',
  )
  await expect(page.getByRole('button', { name: 'Enviar 1 imagem' })).toBeEnabled()

  await row('010001.png').getByRole('link', { name: '010001 – Cola original 350 ml' }).click()
  await expect(
    page
      .getByRole('region', { name: 'Imagens do produto' })
      .locator('article')
      .filter({ has: page.getByRole('heading', { name: 'Frontal' }) })
      .getByText('010001', { exact: true }),
  ).toBeVisible()
})

test('exibe e exporta a foto do produto nas frentes de um planograma salvo', async ({
  page,
}, testInfo) => {
  await page.goto('/imagens/nova')
  const packaging = await page.evaluate(() => {
    const canvas = document.createElement('canvas')
    canvas.width = 80
    canvas.height = 155
    const context = canvas.getContext('2d')!
    context.fillStyle = '#c7cfce'
    context.fillRect(8, 0, 64, 155)
    context.fillStyle = '#8a2329'
    context.fillRect(1, 8, 78, 139)
    context.fillStyle = '#ec6159'
    context.fillRect(6, 12, 13, 131)
    context.fillStyle = '#f7ead9'
    context.font = 'bold 21px Arial'
    context.textAlign = 'center'
    context.fillText('COLA', 42, 84)
    return canvas.toDataURL('image/png').split(',')[1]
  })
  await uploadImage(page, 'Foto frontal da cola', Buffer.from(packaging, 'base64'))
  await linkColaFront(page)
  await openReferencePlanogram(page)

  const catalog = page.getByRole('region', { name: 'Produtos' })
  const thumbnail = catalog
    .getByRole('listitem')
    .filter({ hasText: 'Cola original 350 ml' })
    .locator('.planogram-photo-content')
  const other = catalog.getByRole('listitem').filter({ hasText: 'Cola original 1,5 L' })
  const placement = page
    .getByRole('region', { name: 'Vista frontal' })
    .getByRole('button', { name: /Cola original 350 ml, Módulo 1/ })
  const shelfPhoto = placement.locator('.planogram-photo-content')
  await expect(thumbnail).toHaveCSS('background-image', /blob:/)
  await placement.scrollIntoViewIfNeeded()
  await expect(shelfPhoto).toHaveCSS('background-image', /blob:/)
  await expect(shelfPhoto).toHaveCSS('background-size', '50% 100%')
  await expect(other.locator('.planogram-photo-content')).toHaveCount(0)

  await page.setViewportSize({ width: 390, height: 844 })
  await page.getByRole('button', { name: 'Tela cheia', exact: true }).click()
  await placement.scrollIntoViewIfNeeded()
  await expect(shelfPhoto).toBeVisible()
  await page.getByRole('button', { name: 'Produtos', exact: true }).click()
  await expect(thumbnail).toBeVisible()
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBe(390)

  const pending = page.waitForEvent('download')
  await page.getByRole('button', { name: 'Exportar PDF', exact: true }).click()
  const download = await pending
  expect(download.suggestedFilename()).toBe('pl-ref-01-refrigerantes-modelo-de-referencia.pdf')
  const file = testInfo.outputPath('referencia-com-foto.pdf')
  await download.saveAs(file)
  const pdf = await PDFDocument.load(await readFile(file))
  expect(pdf.getTitle()).toBe('Refrigerantes – Modelo de referência')
  expect(pdf.getSubject()).toContain('Horizonte Vila Madalena')
  expect(pdf.getPageCount()).toBe(2)
  const images = pdf.getPage(0).node.Resources()?.lookup(PDFName.of('XObject'), PDFDict)
  expect(images?.keys()).toHaveLength(2)
  expect(new Set(images?.values().map((reference) => reference.toString())).size).toBe(1)
})

test('exibe a biblioteca de imagens em grade e lista no celular', async ({ page }) => {
  await page.setViewportSize({ width: 390, height: 844 })
  await page.goto('/imagens/nova')
  await uploadImage(page, 'Embalagem no celular')
  await page.getByRole('link', { name: 'Imagens', exact: true }).click()
  const library = page.getByRole('region', { name: 'Biblioteca de imagens' })
  await expect(library.getByRole('link', { name: /Embalagem no celular/ })).toBeVisible()
  await library.getByRole('button', { name: 'Visualizar em lista' }).click()
  await expect(library.getByRole('table')).toBeVisible()
  await expect(library.getByRole('link', { name: 'Embalagem no celular' })).toBeVisible()
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBe(390)
})
