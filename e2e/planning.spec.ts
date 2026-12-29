import { expect, realApi, test } from './support'
import type { Locator, Page } from '@playwright/test'
import { readFile } from 'node:fs/promises'
import { PDFDocument } from 'pdf-lib'
import type { DraftWrite } from '../src/contracts/planning'

async function dragBetween(page: Page, from: Locator, to: Locator) {
  await from.scrollIntoViewIfNeeded()
  await to.scrollIntoViewIfNeeded()
  const source = (await from.boundingBox())!
  const target = (await to.boundingBox())!
  await page.mouse.move(source.x + source.width / 2, source.y + source.height / 2)
  await page.mouse.down()
  await page.mouse.move(target.x + target.width / 2, target.y + target.height / 2, { steps: 8 })
  await page.mouse.up()
}

test('mantém o zoom ao adicionar gôndolas, fecha o vão ao excluir e compacta a busca', async ({
  page,
}) => {
  await page.setViewportSize({ width: 1280, height: 900 })
  await page.goto('/planogramas/horizonte-planograma-edicao/editor')
  const stage = page.getByRole('region', { name: 'Vista frontal' })
  const viewport = stage.getByLabel('Área gráfica do planograma')
  const handle = (number: number) =>
    stage.getByRole('button', { name: `Gôndola Módulo ${number}`, exact: true })
  const bounds = (number: number) =>
    handle(number).evaluate((element) => {
      const box = element.closest('.fixture-drawing__module')!.getBoundingClientRect()
      return { width: box.width, height: box.height, left: box.left, right: box.right }
    })
  const initial = await bounds(1)
  const add = stage.getByRole('button', { name: 'Adicionar gôndola', exact: true })
  await add.click()
  await add.click()
  const expanded = await bounds(1)
  expect(expanded.width).toBeCloseTo(initial.width, 0)
  expect(expanded.height).toBeCloseTo(initial.height, 0)
  expect(await viewport.evaluate((element) => element.scrollWidth > element.clientWidth)).toBe(true)

  const catalog = page.getByRole('region', { name: 'Produtos' })
  await catalog
    .getByRole('combobox', { name: 'Prateleira de destino' })
    .selectOption({ label: 'Módulo 3 · Prateleira 2 (600 mm)' })
  await catalog.getByRole('button', { name: 'Adicionar Café torrado e moído 500 g' }).click()
  await handle(2).click()
  await page.getByRole('button', { name: 'Propriedades', exact: true }).click()
  await page.getByRole('button', { name: 'Excluir gôndola', exact: true }).click()
  await expect(handle(2)).toHaveCount(0)
  const right = await bounds(3)
  expect(right.left).toBeCloseTo((await bounds(1)).right, 0)
  await expect(
    stage.getByRole('button', {
      name: /Café torrado e moído 500 g, Módulo 3, Prateleira 2, posição 0 mm/,
    }),
  ).toBeVisible()

  await page.getByRole('button', { name: 'Desfazer', exact: true }).click()
  await expect(handle(2)).toBeVisible()
  await page.getByRole('button', { name: 'Refazer', exact: true }).click()
  const saved = page.waitForResponse(
    (response) =>
      new URL(response.url()).pathname.endsWith('/horizonte-planograma-edicao/draft') &&
      response.request().method() === 'PUT',
  )
  await page.getByRole('button', { name: 'Salvar rascunho' }).click()
  const result = await (await saved).json()
  expect(
    result.document.equipment.geometry.modules.map((module: { x: number }) => module.x),
  ).toEqual([0, 1300])

  const search = catalog.getByRole('searchbox', { name: 'Pesquisar produtos' })
  await expect(search).toHaveAttribute('placeholder', 'Pesquisar produtos…')
  expect(
    await search.evaluate((input) => {
      const field = input.getBoundingClientRect()
      const icon = input.closest('label')!.querySelector('svg')!.getBoundingClientRect()
      return (
        Math.abs(field.top + field.bottom - (icon.top + icon.bottom)) < 2 &&
        icon.right <= field.left
      )
    }),
  ).toBe(true)
  await search.fill('café extraforte 250 g')
  const row = catalog.getByRole('listitem').filter({ hasText: 'Café extraforte 250 g' })
  await expect(catalog.getByRole('listitem')).toHaveCount(1)
  await expect(row).toHaveText('Café extraforte 250 g')

  await page.setViewportSize({ width: 390, height: 844 })
  expect((await bounds(1)).width).toBeCloseTo(initial.width, 0)
  await page.getByRole('combobox', { name: 'Zoom do planograma' }).selectOption('150')
  expect((await bounds(1)).width).toBeCloseTo(initial.width * 1.5, 0)
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBe(390)
})

test('navega com a rodinha e arrasta o fundo em modo normal e em tela cheia', async ({ page }) => {
  await page.setViewportSize({ width: 1280, height: 800 })
  await page.goto('/planogramas/horizonte-planograma-edicao/editor')
  const stage = page.getByRole('region', { name: 'Vista frontal' })
  const drawing = stage.getByLabel('Área gráfica do planograma')
  const canvas = drawing.locator('.planogram-canvas')
  const zoom = page.getByRole('combobox', { name: 'Zoom do planograma' })
  const addModule = stage.getByRole('button', { name: 'Adicionar gôndola' })
  const modules = stage.getByRole('button', { name: /^Gôndola Módulo/ })
  const save = page.getByRole('button', { name: 'Salvar rascunho' })
  const original = stage.getByRole('button', { name: /Café torrado.*Módulo 1, Prateleira 1/ })

  for (let i = 0; i < 4; i++) await addModule.click()
  await save.click()
  await expect(page.getByText('Rascunho salvo com sucesso.')).toBeVisible()
  const moduleOrder = await modules.allTextContents()
  const originalPosition = await original.getAttribute('aria-label')

  for (const fullScreen of [false, true]) {
    if (fullScreen) await page.getByRole('button', { name: 'Tela cheia', exact: true }).click()
    await zoom.selectOption('150')
    await drawing.scrollIntoViewIfNeeded()
    await drawing.evaluate((node) => node.scrollTo(160, 40))
    const view = (await drawing.boundingBox())!
    const before = (await canvas.boundingBox())!
    const cursor = { x: view.x + view.width * 0.53, y: view.y + view.height * 0.42 }
    await page.mouse.move(cursor.x, cursor.y)
    await page.mouse.wheel(0, -120)
    await expect.poll(async () => Number(await zoom.inputValue())).toBeGreaterThan(150)
    const after = (await canvas.boundingBox())!
    const scale = after.width / before.width
    expect(Math.abs(after.x + (cursor.x - before.x) * scale - cursor.x)).toBeLessThan(2)
    expect(Math.abs(after.y + (cursor.y - before.y) * scale - cursor.y)).toBeLessThan(2)

    const start = (await drawing.evaluate((node) => {
      const box = node.getBoundingClientRect()
      const x = Math.round(box.left + box.width * 0.65)
      for (const portion of [0.4, 0.5, 0.6]) {
        const y = Math.round(box.top + box.height * portion)
        const hit = document.elementFromPoint(x, y)
        if (hit && node.contains(hit) && !hit.closest('button')) return { x, y }
      }
      return null
    }))!
    const scroll = () => drawing.evaluate((node) => [node.scrollLeft, node.scrollTop])
    const [left, top] = await scroll()
    const closer = Number(await zoom.inputValue())
    await page.mouse.move(start.x, start.y)
    await page.mouse.down()
    await expect(drawing).toHaveAttribute('data-panning', 'true')
    await page.mouse.move(start.x - 85, start.y - 60, { steps: 6 })
    await page.mouse.up()
    await expect(drawing).toHaveAttribute('data-panning', 'false')
    expect(await scroll()).toEqual([left + 85, top + 60])
    await page.mouse.wheel(0, 120)
    await expect.poll(async () => Number(await zoom.inputValue())).toBeLessThan(closer)
    await expect(save).toBeDisabled()
    await expect(original).toHaveAttribute('aria-label', originalPosition!)
    expect(await modules.allTextContents()).toEqual(moduleOrder)
  }

  await page.setViewportSize({ width: 390, height: 844 })
  await drawing.scrollIntoViewIfNeeded()
  const narrow = (await drawing.boundingBox())!
  const previousZoom = Number(await zoom.inputValue())
  await page.mouse.move(narrow.x + narrow.width / 2, narrow.y + narrow.height / 2)
  await page.mouse.wheel(0, -90)
  await expect.poll(async () => Number(await zoom.inputValue())).toBeGreaterThan(previousZoom)
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBe(390)
  expect(await drawing.evaluate((node) => node.scrollWidth > node.clientWidth)).toBe(true)
})

test('usa o mesmo editor nos dois modos e centraliza as gôndolas em tela cheia', async ({
  page,
}) => {
  await page.setViewportSize({ width: 1440, height: 900 })
  await page.goto('/planogramas/horizonte-planograma-edicao/editor')
  const drawing = page.getByLabel('Área gráfica do planograma')
  const catalog = page.getByRole('region', { name: 'Produtos' })
  const properties = page.getByRole('button', { name: 'Propriedades', exact: true })
  const closeProperties = page.getByRole('button', { name: 'Fechar propriedades' })
  const focus = page.getByRole('button', { name: 'Modo foco' })
  const zoom = page.getByRole('combobox', { name: 'Zoom do planograma' })
  const module = drawing.getByRole('button', { name: 'Gôndola Módulo 1', exact: true })
  const fit = page.getByRole('button', { name: 'Ajustar à tela' })
  const enter = page.getByRole('button', { name: 'Tela cheia', exact: true })
  const exit = page.getByRole('button', { name: 'Sair da tela cheia' })
  await expect(module).toBeVisible()
  await expect(page.getByRole('button', { name: 'Validar disposição' })).toHaveCount(0)
  await expect(catalog).toBeVisible()
  await expect(fit).toBeVisible()
  const initial = (await drawing.boundingBox())!
  expect(initial.width).toBeGreaterThan(1440 * 0.65)
  await properties.click()
  await expect(closeProperties).toBeVisible()
  expect((await drawing.boundingBox())!.width).toBe(initial.width)
  await closeProperties.click()
  await focus.click()
  await expect(catalog).toBeHidden()
  expect((await drawing.boundingBox())!.width).toBeGreaterThan(initial.width)
  await focus.click()

  await enter.click()
  await expect(page.getByRole('button', { name: 'Validar disposição' })).toHaveCount(0)
  await expect(catalog).toBeVisible()
  await expect(properties).toHaveAttribute('aria-expanded', 'false')
  const work = (await drawing.boundingBox())!
  expect(work.width).toBeGreaterThan(1440 * 0.77)
  expect(work.width).toBeGreaterThan(initial.width)
  expect(work.height).toBeGreaterThan(initial.height)
  const canvas = (await drawing.locator('.planogram-canvas').boundingBox())!
  expect(canvas.x + canvas.width / 2).toBeCloseTo(work.x + work.width / 2, 0)
  expect(canvas.y + canvas.height / 2).toBeCloseTo(work.y + work.height / 2, 0)
  await module.click()
  await expect(closeProperties).toBeHidden()
  await properties.click()
  await expect(page.getByLabel('Largura do módulo (mm)')).toHaveValue('1300')
  await expect(closeProperties).toBeFocused()
  expect((await drawing.boundingBox())!.width).toBe(work.width)

  await focus.click()
  await expect(focus).toHaveAttribute('aria-pressed', 'true')
  await expect(catalog).toBeHidden()
  await expect(closeProperties).toBeHidden()
  expect((await drawing.boundingBox())!.width).toBeGreaterThan(1440 * 0.94)
  await expect(zoom).toHaveValue('100')
  await focus.click()
  await expect(catalog).toBeVisible()
  await expect(closeProperties).toBeVisible()
  await closeProperties.click()
  await expect(properties).toBeFocused()
  await expect(closeProperties).toBeHidden()

  await fit.click()
  expect(Number(await zoom.inputValue())).toBeGreaterThan(100)
  const fittedWidth = (await module.boundingBox())!.width
  const fittedZoom = await zoom.inputValue()
  for (let i = 0; i < 3; i++) {
    await page.getByRole('button', { name: 'Adicionar gôndola' }).click()
  }
  await expect(zoom).toHaveValue(fittedZoom)
  expect((await module.boundingBox())!.width).toBeCloseTo(fittedWidth, 0)
  await fit.click()
  expect(Number(await zoom.inputValue())).toBeLessThan(Number(fittedZoom))
  expect(await drawing.evaluate((node) => node.scrollWidth)).toBe(
    await drawing.evaluate((node) => node.clientWidth),
  )

  await exit.click()
  await page.setViewportSize({ width: 390, height: 844 })
  await enter.click()
  const products = page.getByRole('button', { name: 'Produtos', exact: true })
  await expect(catalog).toBeHidden()
  await products.click()
  await expect(catalog).toBeVisible()
  await expect(catalog.getByRole('searchbox')).toBeFocused()
  expect((await drawing.boundingBox())!.width).toBeGreaterThan(340)
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBe(390)
})

test('baixa o desenho atual em várias páginas A4 quando há muitas gôndolas', async ({
  page,
}, testInfo) => {
  await page.goto('/planogramas/horizonte-planograma-edicao/editor')
  const add = page.getByRole('button', { name: 'Adicionar gôndola', exact: true })
  for (let number = 2; number <= 5; number++) {
    await add.click()
    await expect(
      page.getByRole('button', { name: `Gôndola Módulo ${number}`, exact: true }),
    ).toBeAttached()
  }
  const catalog = page.getByRole('region', { name: 'Produtos' })
  const shelf = catalog.getByRole('combobox', { name: 'Prateleira de destino' })
  await shelf.selectOption({ label: 'Módulo 1 · Prateleira 3 (900 mm)' })
  await catalog.getByRole('button', { name: 'Adicionar Café torrado e moído 500 g' }).click()
  await catalog.getByRole('button', { name: 'Adicionar Café torrado e moído 1 kg' }).click()
  await shelf.selectOption({ label: 'Módulo 3 · Prateleira 5 (1500 mm)' })
  await catalog.getByRole('button', { name: 'Adicionar Café extraforte 250 g' }).click()
  await shelf.selectOption({ label: 'Módulo 4 · Prateleira 3 (900 mm)' })
  await catalog.getByRole('button', { name: 'Adicionar Café torrado e moído 1 kg' }).click()
  await expect(page.getByText('Alterações pendentes')).toBeVisible()
  const pending = page.waitForEvent('download')
  await page.getByRole('button', { name: 'Exportar PDF', exact: true }).click()
  const download = await pending
  const file = testInfo.outputPath('cafes-cinco-gondolas.pdf')
  await download.saveAs(file)
  const pdf = await PDFDocument.load(await readFile(file))
  expect(pdf.getPageCount()).toBe(4)
  const [first, second, third, assembly] = pdf.getPages()
  expect([first, second, third].every((pdfPage) => pdfPage.getWidth() > pdfPage.getHeight())).toBe(
    true,
  )
  expect(assembly.getHeight()).toBeGreaterThan(assembly.getWidth())
  await expect(page.getByText('Alterações pendentes')).toBeVisible()
})

test('ajusta frentes com as setas preservando diferenças e espaços nos dois modos', async ({
  page,
}, testInfo) => {
  await page.setViewportSize({ width: 1440, height: 900 })
  await page.goto('/planogramas/novo?loja=horizonte-loja-1')
  await page.getByLabel('Nome do planograma').fill('Frentes com setas')
  await page.getByLabel('Categoria do planograma').selectOption('Refrigerantes')
  await page.getByRole('button', { name: 'Criar rascunho' }).click()
  const stage = page.getByRole('region', { name: 'Vista frontal' })
  const catalog = page.getByRole('region', { name: 'Produtos' })
  await expect(catalog.getByText(/Página 1 de/)).toBeVisible()
  await expect(catalog.getByText(/registros/)).toHaveCount(0)
  const viewport = stage.locator('.planogram-viewport')
  const canvas = stage.locator('.planogram-canvas')
  const save = page.getByRole('button', { name: 'Salvar rascunho' })
  const properties = page.getByRole('button', { name: 'Propriedades', exact: true })
  const products = stage.locator('.planogram-placement:not(.planogram-placement--preview)')
  const product = (name: string, shelf: number) =>
    stage.getByRole('button', {
      name: new RegExp(`^${name}, Módulo 1, Prateleira ${shelf}, posição`),
    })
  async function add(name: string, facings = 1, rotation = '0', rows = 1) {
    await catalog.getByRole('button', { name: `Adicionar ${name}`, exact: true }).click()
    if (facings === 1 && rotation === '0' && rows === 1) return
    await properties.click()
    await page.getByRole('spinbutton', { name: 'Frentes', exact: true }).fill(String(facings))
    await page.getByRole('combobox', { name: 'Orientação', exact: true }).selectOption(rotation)
    await page.getByLabel('Fileiras em profundidade').fill(String(rows))
    await page.getByRole('button', { name: 'Aplicar alterações' }).click()
    await page.getByRole('button', { name: 'Fechar propriedades' }).click()
  }
  await add('Cola original 350 ml', 1, '0', 2)
  await add('Cola original 1,5 L')
  await add('Cola original 2 L', 2, '90')
  await add('Guaraná 350 ml')
  await catalog
    .getByLabel('Prateleira de destino')
    .selectOption({ label: 'Módulo 1 · Prateleira 2 (600 mm)' })
  await add('Guaraná 1,5 L', 13)
  await add('Cola original 350 ml', 2)
  await add('Guaraná 350 ml')
  await catalog
    .getByLabel('Prateleira de destino')
    .selectOption({ label: 'Módulo 1 · Prateleira 3 (900 mm)' })
  await add('Guaraná 350 ml')
  await add('Cola original 1,5 L')
  const first = product('Cola original 350 ml', 1)
  const middle = product('Cola original 1,5 L', 1)
  const rotated = product('Cola original 2 L', 1)
  const last = product('Guaraná 350 ml', 1)
  const upper = product('Cola original 350 ml', 2)
  const upperLast = product('Guaraná 350 ml', 2)
  const lower = product('Guaraná 350 ml', 3)
  const lowerLast = product('Cola original 1,5 L', 3)
  const firstId = await first.getAttribute('data-placement-id')
  const rotatedId = await rotated.getAttribute('data-placement-id')
  const ids = await products.evaluateAll((nodes) =>
    nodes.map((node) => node.getAttribute('data-placement-id')!),
  )
  await save.click()
  await expect(page.getByText('Rascunho salvo com sucesso.')).toBeVisible()
  await first.click()
  await rotated.click({ modifiers: ['Control'] })
  await upper.click({ modifiers: ['Control'] })
  await viewport.press('ArrowRight')
  await expect(first).toHaveAttribute('title', / · 2 frentes$/)
  await expect(page.getByText(/Frentes aumentadas/)).toHaveCount(0)
  for (const item of [rotated, upper]) await expect(item).toHaveAttribute('title', / · 3 frentes$/)
  await expect(middle).toHaveAccessibleName(/posição 116 mm$/)
  await expect(rotated).toHaveAccessibleName(/posição 196 mm$/)
  await expect(last).toHaveAccessibleName(/posição 484 mm$/)
  await expect(upperLast).toHaveAccessibleName(/posição 1214 mm$/)
  await viewport.press('Control+z')
  await expect(first).toHaveAttribute('title', / · 1 frentes$/)
  for (const item of [rotated, upper]) await expect(item).toHaveAttribute('title', / · 2 frentes$/)
  await expect(last).toHaveAccessibleName(/posição 330 mm$/)
  await expect(upperLast).toHaveAccessibleName(/posição 1156 mm$/)
  await expect(save).toBeDisabled()
  await viewport.press('Control+y')
  await save.click()
  await expect(page.getByText('Rascunho salvo com sucesso.')).toBeVisible()
  await properties.click()
  const field = page.getByRole('spinbutton', { name: 'Frentes', exact: true })
  await field.fill('7')
  await field.press('ArrowRight')
  await field.press('ArrowLeft')
  await expect(first).toHaveAttribute('title', / · 2 frentes$/)
  await expect(upper).toHaveAttribute('title', / · 3 frentes$/)
  await expect(save).toBeDisabled()
  await page.getByRole('button', { name: 'Fechar propriedades' }).click()
  await viewport.press('ArrowRight')
  await expect(stage.getByRole('alert')).toContainText('largura da prateleira')
  await expect(first).toHaveAttribute('title', / · 2 frentes$/)
  for (const item of [rotated, upper]) await expect(item).toHaveAttribute('title', / · 3 frentes$/)
  await expect(middle).toHaveAccessibleName(/posição 116 mm$/)
  await expect(upperLast).toHaveAccessibleName(/posição 1214 mm$/)
  await expect(save).toBeDisabled()
  await lower.click()
  await lowerLast.click({ modifiers: ['Shift'] })
  await viewport.press('ArrowLeft')
  await expect(save).toBeDisabled()
  await viewport.press('ArrowRight')
  for (const item of [lower, lowerLast])
    await expect(item).toHaveAttribute('title', / · 2 frentes$/)
  await expect(lowerLast).toHaveAccessibleName(/posição 116 mm$/)
  await viewport.press('ArrowLeft')
  await viewport.press('ArrowLeft')
  for (const item of [lower, lowerLast])
    await expect(item).toHaveAttribute('title', / · 1 frentes$/)
  await expect(lowerLast).toHaveAccessibleName(/posição 58 mm$/)
  await expect(save).toBeDisabled()
  await viewport.press('Control+z')
  for (const item of [lower, lowerLast])
    await expect(item).toHaveAttribute('title', / · 2 frentes$/)
  await viewport.press('Control+y')
  await page.getByRole('button', { name: 'Tela cheia', exact: true }).click()
  await first.click()
  await rotated.click({ modifiers: ['Control'] })
  await lower.click({ modifiers: ['Control'] })
  await viewport.press('ArrowLeft')
  for (const item of [first, lower]) await expect(item).toHaveAttribute('title', / · 1 frentes$/)
  await expect(rotated).toHaveAttribute('title', / · 2 frentes$/)
  await viewport.press('ArrowRight')
  await page.keyboard.down('ArrowRight')
  await page.keyboard.down('ArrowRight')
  await page.keyboard.up('ArrowRight')
  for (const item of [first, lower]) await expect(item).toHaveAttribute('title', / · 4 frentes$/)
  await expect(rotated).toHaveAttribute('title', / · 5 frentes$/)
  await expect(stage.getByRole('status')).toHaveText('3 produtos selecionados')
  await first.click()
  await first.press('ArrowLeft')
  await expect(first).toHaveAttribute('title', / · 3 frentes$/)
  await expect(page.getByText(/Frentes reduzidas/)).toHaveCount(0)
  await expect(first).toHaveAccessibleName(/Prateleira 1, posição 0 mm$/)
  await first.press('ArrowRight')
  await expect(first).toHaveAttribute('title', / · 4 frentes$/)
  await rotated.click({ modifiers: ['Control'] })
  await lower.click({ modifiers: ['Control'] })
  const origin = (await first.boundingBox())!
  const target = (await stage
    .getByRole('button', { name: 'Módulo 1, Prateleira 4', exact: true })
    .boundingBox())!
  await page.mouse.move(origin.x + origin.width / 2, origin.y + origin.height / 2)
  await page.mouse.down()
  await page.mouse.move(target.x + target.width / 2, target.y + target.height / 2, { steps: 8 })
  await expect(canvas).toHaveAttribute('data-reordering', 'true')
  await page.keyboard.press('ArrowLeft')
  await page.mouse.up()
  await expect(canvas).toHaveAttribute('data-reordering', 'false')
  for (const item of [first, lower]) await expect(item).toHaveAttribute('title', / · 3 frentes$/)
  await expect(rotated).toHaveAttribute('title', / · 4 frentes$/)
  await expect(first).toHaveAccessibleName(/Prateleira 1, posição 0 mm$/)
  await expect(lower).toHaveAccessibleName(/Prateleira 3, posição 0 mm$/)
  await page.setViewportSize({ width: 390, height: 844 })
  await first.click()
  await rotated.click({ modifiers: ['Control'] })
  await upper.click({ modifiers: ['Control'] })
  await viewport.press('ArrowLeft')
  for (const item of [first, upper]) await expect(item).toHaveAttribute('title', / · 2 frentes$/)
  await expect(rotated).toHaveAttribute('title', / · 3 frentes$/)
  await expect(middle).toHaveAccessibleName(/posição 116 mm$/)
  await expect(rotated).toHaveAccessibleName(/posição 196 mm$/)
  await expect(last).toHaveAccessibleName(/posição 484 mm$/)
  await expect(upperLast).toHaveAccessibleName(/posição 1156 mm$/)
  await expect(products).toHaveCount(9)
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBe(390)
  await page
    .getByRole('heading', { name: 'Frentes com setas', exact: true })
    .scrollIntoViewIfNeeded()
  await page.screenshot({ path: testInfo.outputPath('frentes-setas-mobile.png'), fullPage: true })
  const saving = page.waitForRequest(
    (request) => request.method() === 'PUT' && new URL(request.url()).pathname.endsWith('/draft'),
  )
  await save.click()
  const body = (await saving).postDataJSON() as DraftWrite
  expect(new Set(body.placements.map((item) => item.id))).toEqual(new Set(ids))
  expect(body.placements.find((item) => item.id === firstId)).toMatchObject({
    facings: 2,
    rows: 2,
    x: 0,
  })
  expect(body.placements.find((item) => item.id === rotatedId)).toMatchObject({
    facings: 3,
    rotation: 90,
    x: 196,
  })
  await expect(page.getByText('Rascunho salvo com sucesso.')).toBeVisible()
  await page.getByRole('button', { name: 'Sair da tela cheia' }).click()
  await page.getByRole('main').getByRole('link', { name: 'Planogramas', exact: true }).click()
  await page.getByRole('link', { name: 'Frentes com setas', exact: true }).click()
  await page.getByRole('link', { name: 'Editar planograma' }).click()
  for (const item of [first, upper]) await expect(item).toHaveAttribute('title', / · 2 frentes$/)
  await expect(rotated).toHaveAttribute('title', / · 3 frentes$/)
  await expect(last).toHaveAccessibleName(/posição 484 mm$/)
  await expect(upperLast).toHaveAccessibleName(/posição 1156 mm$/)
})

test('define frentes para o grupo inteiro com ajuste de espaços e confirmação conjunta', async ({
  page,
}, testInfo) => {
  await page.setViewportSize({ width: 1440, height: 900 })
  await page.goto('/planogramas/novo?loja=horizonte-loja-1')
  await page.getByLabel('Nome do planograma').fill('Frentes em grupo')
  await page.getByLabel('Categoria do planograma').selectOption('Refrigerantes')
  await page.getByRole('button', { name: 'Criar rascunho' }).click()
  const stage = page.getByRole('region', { name: 'Vista frontal' })
  const catalog = page.getByRole('region', { name: 'Produtos' })
  const viewport = stage.locator('.planogram-viewport')
  const canvas = stage.locator('.planogram-canvas')
  const save = page.getByRole('button', { name: 'Salvar rascunho' })
  const properties = page.getByRole('button', { name: 'Propriedades', exact: true })
  const products = stage.locator('.planogram-placement:not(.planogram-placement--preview)')
  const product = (name: string, shelf: number) =>
    stage.getByRole('button', {
      name: new RegExp(`^${name}, Módulo 1, Prateleira ${shelf}, posição`),
    })
  async function add(name: string, facings = 1, rotation = '0', rows = 1) {
    await catalog.getByRole('button', { name: `Adicionar ${name}`, exact: true }).click()
    if (facings === 1 && rotation === '0' && rows === 1) return
    await properties.click()
    await page.getByRole('spinbutton', { name: 'Frentes', exact: true }).fill(String(facings))
    await page.getByRole('combobox', { name: 'Orientação', exact: true }).selectOption(rotation)
    await page.getByLabel('Fileiras em profundidade').fill(String(rows))
    await page.getByRole('button', { name: 'Aplicar alterações' }).click()
    await page.getByRole('button', { name: 'Fechar propriedades' }).click()
  }
  await add('Cola original 350 ml', 1, '0', 2)
  await add('Cola original 1,5 L')
  await add('Cola original 2 L', 5, '90')
  await add('Guaraná 350 ml')
  await catalog
    .getByLabel('Prateleira de destino')
    .selectOption({ label: 'Módulo 1 · Prateleira 2 (600 mm)' })
  await add('Guaraná 1,5 L', 13)
  await add('Cola original 350 ml')
  await add('Guaraná 350 ml')
  await catalog
    .getByLabel('Prateleira de destino')
    .selectOption({ label: 'Módulo 1 · Prateleira 3 (900 mm)' })
  await add('Guaraná 350 ml')
  await add('Cola original 1,5 L')
  const first = product('Cola original 350 ml', 1)
  const middle = product('Cola original 1,5 L', 1)
  const rotated = product('Cola original 2 L', 1)
  const last = product('Guaraná 350 ml', 1)
  const upper = product('Cola original 350 ml', 2)
  const upperLast = product('Guaraná 350 ml', 2)
  const prefix = product('Guaraná 1,5 L', 2)
  const lower = product('Guaraná 350 ml', 3)
  const lowerLast = product('Cola original 1,5 L', 3)
  const firstId = await first.getAttribute('data-placement-id')
  const rotatedId = await rotated.getAttribute('data-placement-id')
  const ids = await products.evaluateAll((nodes) =>
    nodes.map((node) => node.getAttribute('data-placement-id')!),
  )
  await save.click()
  await expect(page.getByText('Rascunho salvo com sucesso.')).toBeVisible()
  await rotated.click()
  await first.click({ modifiers: ['Control'] })
  await upper.click({ modifiers: ['Control'] })
  await viewport.press('3')
  for (const item of [first, rotated, upper])
    await expect(item).toHaveAttribute('title', / · 3 frentes$/)
  await expect(page.getByText(/3 frentes definidas/)).toHaveCount(0)
  await expect(middle).toHaveAccessibleName(/posição 174 mm$/)
  await expect(rotated).toHaveAccessibleName(/posição 254 mm$/)
  await expect(last).toHaveAccessibleName(/posição 542 mm$/)
  await expect(upper).toHaveAccessibleName(/posição 1040 mm$/)
  await expect(upperLast).toHaveAccessibleName(/posição 1214 mm$/)
  await expect(prefix).toHaveAttribute('title', / · 13 frentes$/)
  await expect(lower).toHaveAttribute('title', / · 1 frentes$/)
  await expect(stage.getByRole('status')).toHaveText('3 produtos selecionados')
  await viewport.press('Control+z')
  await expect(first).toHaveAttribute('title', / · 1 frentes$/)
  await expect(rotated).toHaveAttribute('title', / · 5 frentes$/)
  await expect(upper).toHaveAttribute('title', / · 1 frentes$/)
  await expect(last).toHaveAccessibleName(/posição 618 mm$/)
  await expect(upperLast).toHaveAccessibleName(/posição 1098 mm$/)
  await expect(save).toBeDisabled()
  await viewport.press('Control+y')
  await save.click()
  await expect(page.getByText('Rascunho salvo com sucesso.')).toBeVisible()
  await properties.click()
  const field = page.getByRole('spinbutton', { name: 'Frentes', exact: true })
  await field.fill('')
  await field.press('9')
  for (const item of [first, rotated, upper])
    await expect(item).toHaveAttribute('title', / · 3 frentes$/)
  await expect(save).toBeDisabled()
  await page.getByRole('button', { name: 'Fechar propriedades' }).click()
  await viewport.press('4')
  await expect(stage.getByRole('alert')).toContainText('largura da prateleira')
  for (const item of [first, rotated, upper])
    await expect(item).toHaveAttribute('title', / · 3 frentes$/)
  await expect(middle).toHaveAccessibleName(/posição 174 mm$/)
  await expect(last).toHaveAccessibleName(/posição 542 mm$/)
  await expect(upperLast).toHaveAccessibleName(/posição 1214 mm$/)
  await expect(save).toBeDisabled()
  await page.getByRole('button', { name: 'Tela cheia', exact: true }).click()
  await first.click()
  await lower.click({ modifiers: ['Control'] })
  for (let facings = 1; facings <= 9; facings++) {
    await viewport.press(String(facings))
    for (const item of [first, lower])
      await expect(item).toHaveAttribute('title', new RegExp(` · ${facings} frentes$`))
    await expect(middle).toHaveAccessibleName(new RegExp(`posição ${facings * 58} mm$`))
    await expect(lowerLast).toHaveAccessibleName(new RegExp(`posição ${facings * 58} mm$`))
    await expect(rotated).toHaveAttribute('title', / · 3 frentes$/)
  }
  await lower.click()
  await lowerLast.click({ modifiers: ['Shift'] })
  await viewport.press('2')
  await expect(lower).toHaveAttribute('title', / · 2 frentes$/)
  await expect(lowerLast).toHaveAttribute('title', / · 2 frentes$/)
  await expect(lowerLast).toHaveAccessibleName(/posição 116 mm$/)
  await first.click()
  await lower.click({ modifiers: ['Control'] })
  const origin = (await first.boundingBox())!
  const target = (await stage
    .getByRole('button', { name: 'Módulo 1, Prateleira 4', exact: true })
    .boundingBox())!
  await page.mouse.move(origin.x + origin.width / 2, origin.y + origin.height / 2)
  await page.mouse.down()
  await page.mouse.move(target.x + target.width / 2, target.y + target.height / 2, { steps: 8 })
  await expect(canvas).toHaveAttribute('data-reordering', 'true')
  await page.keyboard.press('5')
  await page.mouse.up()
  await expect(canvas).toHaveAttribute('data-reordering', 'false')
  for (const item of [first, lower]) await expect(item).toHaveAttribute('title', / · 5 frentes$/)
  await expect(first).toHaveAccessibleName(/Prateleira 1, posição 0 mm$/)
  await expect(lower).toHaveAccessibleName(/Prateleira 3, posição 0 mm$/)
  await expect(stage.getByRole('status')).toHaveText('2 produtos selecionados')
  await viewport.press('Control+z')
  await expect(first).toHaveAttribute('title', / · 9 frentes$/)
  await expect(lower).toHaveAttribute('title', / · 2 frentes$/)
  await viewport.press('Control+y')
  await page.setViewportSize({ width: 390, height: 844 })
  await first.click()
  await rotated.click({ modifiers: ['Control'] })
  await upper.click({ modifiers: ['Control'] })
  await viewport.press('2')
  for (const item of [first, rotated, upper])
    await expect(item).toHaveAttribute('title', / · 2 frentes$/)
  await expect(middle).toHaveAccessibleName(/posição 116 mm$/)
  await expect(rotated).toHaveAccessibleName(/posição 196 mm$/)
  await expect(last).toHaveAccessibleName(/posição 388 mm$/)
  await expect(upperLast).toHaveAccessibleName(/posição 1156 mm$/)
  await expect(lower).toHaveAttribute('title', / · 5 frentes$/)
  await expect(products).toHaveCount(9)
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBe(390)
  await page
    .getByRole('heading', { name: 'Frentes em grupo', exact: true })
    .scrollIntoViewIfNeeded()
  await page.screenshot({ path: testInfo.outputPath('frentes-grupo-mobile.png'), fullPage: true })
  const saving = page.waitForRequest(
    (request) => request.method() === 'PUT' && new URL(request.url()).pathname.endsWith('/draft'),
  )
  await save.click()
  const body = (await saving).postDataJSON() as DraftWrite
  expect(new Set(body.placements.map((item) => item.id))).toEqual(new Set(ids))
  expect(body.placements.find((item) => item.id === firstId)).toMatchObject({
    facings: 2,
    rows: 2,
    x: 0,
  })
  expect(body.placements.find((item) => item.id === rotatedId)).toMatchObject({
    facings: 2,
    rotation: 90,
    x: 196,
  })
  await expect(page.getByText('Rascunho salvo com sucesso.')).toBeVisible()
  await page.getByRole('button', { name: 'Sair da tela cheia' }).click()
  await page.getByRole('main').getByRole('link', { name: 'Planogramas', exact: true }).click()
  await page.getByRole('link', { name: 'Frentes em grupo', exact: true }).click()
  await page.getByRole('link', { name: 'Editar planograma' }).click()
  for (const item of [first, rotated, upper])
    await expect(item).toHaveAttribute('title', / · 2 frentes$/)
  await expect(last).toHaveAccessibleName(/posição 388 mm$/)
  await expect(upperLast).toHaveAccessibleName(/posição 1156 mm$/)
})

test('define frentes com as teclas de 1 a 9 e reajusta os vizinhos nos dois modos', async ({
  page,
}, testInfo) => {
  await page.setViewportSize({ width: 1440, height: 900 })
  await page.goto('/planogramas/novo?loja=horizonte-loja-1')
  await page.getByLabel('Nome do planograma').fill('Frentes pelo teclado')
  await page.getByLabel('Categoria do planograma').selectOption('Refrigerantes')
  await page.getByRole('button', { name: 'Criar rascunho' }).click()
  const stage = page.getByRole('region', { name: 'Vista frontal' })
  const catalog = page.getByRole('region', { name: 'Produtos' })
  const save = page.getByRole('button', { name: 'Salvar rascunho' })
  const properties = page.getByRole('button', { name: 'Propriedades', exact: true })
  const viewport = stage.locator('.planogram-viewport')
  const product = (name: string, shelf: number) =>
    stage.getByRole('button', {
      name: new RegExp(`^${name}, Módulo 1, Prateleira ${shelf}, posição`),
    })
  const products = stage.locator('.planogram-placement:not(.planogram-placement--preview)')
  for (const name of ['Cola original 350 ml', 'Cola original 1,5 L', 'Cola original 2 L']) {
    await catalog.getByRole('button', { name: `Adicionar ${name}`, exact: true }).click()
  }
  await catalog
    .getByLabel('Prateleira de destino')
    .selectOption({ label: 'Módulo 1 · Prateleira 2 (600 mm)' })
  await catalog.getByRole('button', { name: 'Adicionar Guaraná 350 ml', exact: true }).click()
  await catalog
    .getByLabel('Prateleira de destino')
    .selectOption({ label: 'Módulo 1 · Prateleira 3 (900 mm)' })
  await catalog.getByRole('button', { name: 'Adicionar Guaraná 1,5 L', exact: true }).click()
  await properties.click()
  await page.getByRole('spinbutton', { name: 'Frentes', exact: true }).fill('15')
  await page.getByRole('button', { name: 'Aplicar alterações' }).click()
  await page.getByRole('button', { name: 'Fechar propriedades' }).click()
  await catalog.getByRole('button', { name: 'Adicionar Cola original 350 ml', exact: true }).click()
  const first = product('Cola original 350 ml', 1)
  const second = product('Cola original 1,5 L', 1)
  const third = product('Cola original 2 L', 1)
  const nearWall = product('Cola original 350 ml', 3)
  const untouched = product('Guaraná 350 ml', 2)
  const firstId = await first.getAttribute('data-placement-id')
  const ids = await products.evaluateAll((nodes) =>
    nodes.map((node) => node.getAttribute('data-placement-id')!),
  )
  await save.click()
  await expect(page.getByText('Rascunho salvo com sucesso.')).toBeVisible()
  await first.click()
  for (let facings = 1; facings <= 9; facings++) {
    await first.press(String(facings))
    await expect(first).toHaveAttribute('title', `Cola original 350 ml · ${facings} frentes`)
    await expect(second).toHaveAccessibleName(new RegExp(`posição ${58 * facings} mm$`))
    await expect(third).toHaveAccessibleName(new RegExp(`posição ${58 * facings + 80} mm$`))
    await expect(first).toHaveAccessibleName(/Prateleira 1, posição 0 mm$/)
  }
  await first.press('3')
  await expect(second).toHaveAccessibleName(/posição 174 mm$/)
  await expect(third).toHaveAccessibleName(/posição 254 mm$/)
  await second.click()
  await second.press('4')
  await expect(second).toHaveAccessibleName(/posição 174 mm$/)
  await expect(third).toHaveAccessibleName(/posição 494 mm$/)
  await viewport.press('Control+z')
  await expect(second).toHaveAttribute('title', 'Cola original 1,5 L · 1 frentes')
  await expect(third).toHaveAccessibleName(/posição 254 mm$/)
  await properties.click()
  const facingsField = page.getByRole('spinbutton', { name: 'Frentes', exact: true })
  await facingsField.fill('')
  await facingsField.press('8')
  await expect(facingsField).toHaveValue('8')
  await expect(second).toHaveAttribute('title', 'Cola original 1,5 L · 1 frentes')
  await page.getByRole('button', { name: 'Fechar propriedades' }).click()
  await first.click()
  await second.click({ modifiers: ['Control'] })
  await viewport.press('9')
  await expect(stage.getByRole('alert')).toContainText('largura da prateleira')
  await expect(first).toHaveAttribute('title', 'Cola original 350 ml · 3 frentes')
  await expect(second).toHaveAttribute('title', 'Cola original 1,5 L · 1 frentes')
  await nearWall.click()
  await nearWall.press('3')
  await expect(stage.getByRole('alert')).toContainText('largura da prateleira')
  await expect(nearWall).toHaveAttribute('title', 'Cola original 350 ml · 1 frentes')
  await expect(nearWall).toHaveAccessibleName(/posição 1200 mm$/)
  await viewport.press('Control+z')
  await expect(first).toHaveAttribute('title', 'Cola original 350 ml · 9 frentes')
  await viewport.press('Control+y')
  await expect(first).toHaveAttribute('title', 'Cola original 350 ml · 3 frentes')
  await page.getByRole('button', { name: 'Tela cheia', exact: true }).click()
  await first.click()
  await first.press('7')
  await expect(second).toHaveAccessibleName(/posição 406 mm$/)
  await expect(third).toHaveAccessibleName(/posição 486 mm$/)
  await first.dispatchEvent('keydown', { key: '2', code: 'Numpad2', location: 3, bubbles: true })
  await expect(first).toHaveAttribute('title', 'Cola original 350 ml · 2 frentes')
  await expect(second).toHaveAccessibleName(/posição 116 mm$/)
  await page.setViewportSize({ width: 390, height: 844 })
  await first.press('4')
  await first.press('0')
  await expect(first).toHaveAttribute('title', 'Cola original 350 ml · 4 frentes')
  await expect(second).toHaveAccessibleName(/posição 232 mm$/)
  await expect(third).toHaveAccessibleName(/posição 312 mm$/)
  await expect(untouched).toHaveAccessibleName(/posição 0 mm$/)
  await expect(products).toHaveCount(6)
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBe(390)
  await page
    .getByRole('heading', { name: 'Frentes pelo teclado', exact: true })
    .scrollIntoViewIfNeeded()
  await page.screenshot({ path: testInfo.outputPath('frentes-teclado-mobile.png'), fullPage: true })
  const saving = page.waitForRequest(
    (request) => request.method() === 'PUT' && new URL(request.url()).pathname.endsWith('/draft'),
  )
  await save.click()
  const body = (await saving).postDataJSON() as DraftWrite
  expect(new Set(body.placements.map((item) => item.id))).toEqual(new Set(ids))
  expect(body.placements.find((item) => item.id === firstId)).toMatchObject({ facings: 4, x: 0 })
  await expect(page.getByText('Rascunho salvo com sucesso.')).toBeVisible()
  await page.getByRole('button', { name: 'Sair da tela cheia' }).click()
  await page.getByRole('main').getByRole('link', { name: 'Planogramas', exact: true }).click()
  await page.getByRole('link', { name: 'Frentes pelo teclado', exact: true }).click()
  await page.getByRole('link', { name: 'Editar planograma' }).click()
  await expect(first).toHaveAttribute('title', 'Cola original 350 ml · 4 frentes')
  await expect(second).toHaveAccessibleName(/posição 232 mm$/)
  await expect(third).toHaveAccessibleName(/posição 312 mm$/)
})

test('seleciona intervalos com Shift e mantém Ctrl e as ações em grupo nos dois modos', async ({
  page,
}, testInfo) => {
  await page.setViewportSize({ width: 1440, height: 900 })
  await page.goto('/planogramas/novo?loja=horizonte-loja-1')
  await page.getByLabel('Nome do planograma').fill('Seleção por intervalo')
  await page.getByLabel('Categoria do planograma').selectOption('Refrigerantes')
  await page.getByRole('button', { name: 'Criar rascunho' }).click()
  const stage = page.getByRole('region', { name: 'Vista frontal' })
  const catalog = page.getByRole('region', { name: 'Produtos' })
  const viewport = stage.locator('.planogram-viewport')
  const products = stage.locator('.planogram-placement:not(.planogram-placement--preview)')
  const save = page.getByRole('button', { name: 'Salvar rascunho' })
  const product = (name: string, shelf: number) =>
    stage.getByRole('button', {
      name: new RegExp(`^${name}, Módulo 1, Prateleira ${shelf}, posição`),
    })
  const shelf = (number: number) =>
    stage.getByRole('button', { name: `Módulo 1, Prateleira ${number}`, exact: true })
  for (const name of [
    'Cola original 350 ml',
    'Cola original 1,5 L',
    'Cola original 2 L',
    'Guaraná 350 ml',
  ]) {
    await catalog.getByRole('button', { name: `Adicionar ${name}`, exact: true }).click()
  }
  await catalog
    .getByLabel('Prateleira de destino')
    .selectOption({ label: 'Módulo 1 · Prateleira 2 (600 mm)' })
  for (const name of ['Guaraná 1,5 L', 'Cola original 350 ml']) {
    await catalog.getByRole('button', { name: `Adicionar ${name}`, exact: true }).click()
  }
  await catalog
    .getByLabel('Prateleira de destino')
    .selectOption({ label: 'Módulo 1 · Prateleira 3 (900 mm)' })
  await catalog.getByRole('button', { name: 'Adicionar Cola original 1,5 L', exact: true }).click()
  const first = product('Cola original 350 ml', 1)
  const second = product('Cola original 1,5 L', 1)
  const third = product('Cola original 2 L', 1)
  const last = product('Guaraná 350 ml', 1)
  const upper = product('Guaraná 1,5 L', 2)
  const untouched = product('Cola original 1,5 L', 3)
  await save.click()
  await expect(page.getByText('Rascunho salvo com sucesso.')).toBeVisible()
  await first.click()
  await third.click({ modifiers: ['Control'] })
  await expect(stage.getByRole('status')).toHaveText('2 produtos selecionados')
  await expect(second).toHaveAttribute('aria-pressed', 'false')
  await third.click({ modifiers: ['Control'] })
  await expect(third).toHaveAttribute('aria-pressed', 'false')
  await first.click()
  await last.click({ modifiers: ['Shift'] })
  await expect(stage.getByRole('status')).toHaveText('4 produtos selecionados')
  await expect(second).toHaveAttribute('aria-pressed', 'true')
  await expect(third).toHaveAttribute('aria-pressed', 'true')
  await second.click({ modifiers: ['Shift'] })
  await expect(stage.getByRole('status')).toHaveText('2 produtos selecionados')
  await expect(first).toHaveAttribute('aria-pressed', 'true')
  await expect(last).toHaveAttribute('aria-pressed', 'false')
  await last.click()
  await first.click({ modifiers: ['Shift'] })
  await expect(stage.getByRole('status')).toHaveText('4 produtos selecionados')
  await third.click({ modifiers: ['Shift'] })
  await expect(stage.getByRole('status')).toHaveText('2 produtos selecionados')
  await expect(first).toHaveAttribute('aria-pressed', 'false')
  await expect(last).toHaveAttribute('aria-pressed', 'true')
  await first.click()
  await last.click({ modifiers: ['Control'] })
  await second.click({ modifiers: ['Control', 'Shift'] })
  await expect(stage.getByRole('status')).toHaveText('4 produtos selecionados')
  await expect(first).toHaveAttribute('aria-pressed', 'true')
  await expect(third).toHaveAttribute('aria-pressed', 'true')
  await expect(save).toBeDisabled()
  await viewport.press('Delete')
  await expect(products).toHaveCount(3)
  await viewport.press('Control+z')
  await expect(products).toHaveCount(7)
  await expect(save).toBeDisabled()
  await page.getByRole('button', { name: 'Tela cheia', exact: true }).click()
  await upper.click()
  await last.click({ modifiers: ['Shift'] })
  await expect(stage.getByRole('status')).toHaveText('6 produtos selecionados')
  await expect(untouched).toHaveAttribute('aria-pressed', 'false')
  await page.keyboard.press('Control+c')
  await shelf(4).click()
  await page.keyboard.press('Control+v')
  await expect(products).toHaveCount(13)
  const copies = stage.getByRole('button', { name: /, Módulo 1, Prateleira 4, posição/ })
  expect(
    await copies.evaluateAll((nodes) =>
      nodes
        .map((node) => ({
          name: node.getAttribute('title'),
          x: Number(node.getAttribute('aria-label')!.split('posição ')[1].replace(' mm', '')),
        }))
        .sort((a, b) => a.x - b.x),
    ),
  ).toEqual([
    { name: 'Guaraná 1,5 L · 1 frentes', x: 0 },
    { name: 'Cola original 350 ml · 1 frentes', x: 80 },
    { name: 'Cola original 350 ml · 1 frentes', x: 138 },
    { name: 'Cola original 1,5 L · 1 frentes', x: 196 },
    { name: 'Cola original 2 L · 1 frentes', x: 276 },
    { name: 'Guaraná 350 ml · 1 frentes', x: 378 },
  ])
  await viewport.press('Control+z')
  await expect(products).toHaveCount(7)
  await first.click()
  await last.click({ modifiers: ['Shift'] })
  await dragBetween(page, third, shelf(4))
  await expect(product('Cola original 2 L', 4)).toHaveAccessibleName(/posição 138 mm$/)
  await expect(product('Guaraná 350 ml', 4)).toHaveAccessibleName(/posição 240 mm$/)
  await expect(first).toHaveCount(0)
  await expect(products).toHaveCount(7)
  await viewport.press('Control+z')
  await expect(first).toHaveAccessibleName(/posição 0 mm$/)
  await page.setViewportSize({ width: 390, height: 844 })
  await upper.click()
  await last.click({ modifiers: ['Shift'] })
  await expect(stage.getByRole('status')).toHaveText('6 produtos selecionados')
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBe(390)
  await page
    .getByRole('heading', { name: 'Seleção por intervalo', exact: true })
    .scrollIntoViewIfNeeded()
  await page.screenshot({ path: testInfo.outputPath('intervalo-shift-mobile.png'), fullPage: true })
  await viewport.press('Delete')
  await expect(products).toHaveCount(1)
  await expect(untouched).toHaveAccessibleName(/posição 0 mm$/)
  await save.click()
  await expect(page.getByText('Rascunho salvo com sucesso.')).toBeVisible()
  await page.getByRole('button', { name: 'Sair da tela cheia' }).click()
  await page.getByRole('main').getByRole('link', { name: 'Planogramas', exact: true }).click()
  await page.getByRole('link', { name: 'Seleção por intervalo', exact: true }).click()
  await page.getByRole('link', { name: 'Editar planograma' }).click()
  await expect(products).toHaveCount(1)
  await expect(untouched).toHaveAccessibleName(/posição 0 mm$/)
})

test('recorta e cola a seleção em ordem ajustando as duas pontas nos dois modos', async ({
  page,
}, testInfo) => {
  await page.setViewportSize({ width: 1440, height: 900 })
  await page.goto('/planogramas/novo?loja=horizonte-loja-1')
  await page.getByLabel('Nome do planograma').fill('Recorte de grupo')
  await page.getByLabel('Categoria do planograma').selectOption('Refrigerantes')
  await page.getByRole('button', { name: 'Criar rascunho' }).click()
  const stage = page.getByRole('region', { name: 'Vista frontal' })
  const catalog = page.getByRole('region', { name: 'Produtos' })
  const destination = catalog.getByLabel('Prateleira de destino')
  const save = page.getByRole('button', { name: 'Salvar rascunho' })
  const properties = page.getByRole('button', { name: 'Propriedades', exact: true })
  const viewport = stage.locator('.planogram-viewport')
  const products = stage.locator('.planogram-placement:not(.planogram-placement--preview)')
  const marked = stage.locator('.planogram-placement[data-cut="true"]')
  const product = (name: string, shelf: number) =>
    stage.getByRole('button', {
      name: new RegExp(`^${name}, Módulo 1, Prateleira ${shelf}, posição`),
    })
  const shelf = (number: number) =>
    stage.getByRole('button', { name: `Módulo 1, Prateleira ${number}`, exact: true })
  async function add(name: string, facings: number, rows = 1, rotation = '0') {
    await catalog.getByRole('button', { name: `Adicionar ${name}`, exact: true }).click()
    await properties.click()
    await page.getByRole('spinbutton', { name: 'Frentes', exact: true }).fill(String(facings))
    await page.getByLabel('Fileiras em profundidade').fill(String(rows))
    await page.getByRole('combobox', { name: 'Orientação', exact: true }).selectOption(rotation)
    await page.getByRole('button', { name: 'Aplicar alterações' }).click()
    await page.getByRole('button', { name: 'Fechar propriedades' }).click()
  }
  await add('Cola original 350 ml', 2, 2)
  await add('Cola original 1,5 L', 2)
  await add('Cola original 2 L', 1, 1, '90')
  await add('Guaraná 350 ml', 1)
  await destination.selectOption({ label: 'Módulo 1 · Prateleira 2 (600 mm)' })
  await add('Guaraná 1,5 L', 2)
  await add('Cola original 350 ml', 1)
  await destination.selectOption({ label: 'Módulo 1 · Prateleira 3 (900 mm)' })
  await add('Guaraná 1,5 L', 3)
  await add('Cola original 350 ml', 2)
  await destination.selectOption({ label: 'Módulo 1 · Prateleira 4 (1200 mm)' })
  await add('Guaraná 1,5 L', 16)
  await destination.selectOption({ label: 'Módulo 1 · Prateleira 5 (1500 mm)' })
  await add('Cola original 1,5 L', 1)
  const firstId = await product('Cola original 350 ml', 1).getAttribute('data-placement-id')
  const thirdId = await product('Cola original 2 L', 1).getAttribute('data-placement-id')
  const upperId = await product('Guaraná 1,5 L', 2).getAttribute('data-placement-id')
  const targetId = await product('Cola original 350 ml', 3).getAttribute('data-placement-id')
  const byId = (id: string | null) => stage.locator(`[data-placement-id="${id}"]`)
  const first = byId(firstId)
  const third = byId(thirdId)
  const upper = byId(upperId)
  const target = byId(targetId)
  const middle = product('Cola original 1,5 L', 1)
  const last = product('Guaraná 350 ml', 1)
  const upperLast = byId(await product('Cola original 350 ml', 2).getAttribute('data-placement-id'))
  const untouched = product('Cola original 1,5 L', 5)
  const allIds = await products.evaluateAll((nodes) =>
    nodes.map((node) => node.getAttribute('data-placement-id')!),
  )
  await save.click()
  await expect(page.getByText('Rascunho salvo com sucesso.')).toBeVisible()
  await third.click()
  await first.click({ modifiers: ['Control'] })
  await upper.click({ modifiers: ['Control'] })
  await page.keyboard.press('Control+x')
  await expect(marked).toHaveCount(3)
  await expect(stage.getByRole('status')).toHaveText('Recorte pendente: 3 exposições')
  await expect(save).toBeDisabled()
  await expect(middle).toHaveAccessibleName(/posição 116 mm$/)
  await viewport.press('Escape')
  await expect(marked).toHaveCount(0)
  await expect(stage.getByRole('status')).toHaveText('3 produtos selecionados')
  await viewport.press('Control+x')
  await stage.getByRole('button', { name: 'Cancelar recorte' }).click()
  await expect(marked).toHaveCount(0)
  await expect(save).toBeDisabled()
  await viewport.press('Control+x')
  await stage.getByRole('button', { name: 'Gôndola Módulo 1', exact: true }).click()
  await page.keyboard.press('Control+v')
  await expect(page.getByText('Selecione a prateleira de destino.', { exact: true })).toBeVisible()
  await expect(marked).toHaveCount(3)
  await shelf(4).click()
  await page.keyboard.press('Control+v')
  await expect(stage.getByRole('alert')).toContainText('largura da prateleira')
  await expect(marked).toHaveCount(3)
  await expect(first).toHaveAccessibleName(/Prateleira 1, posição 0 mm$/)
  await expect(third).toHaveAccessibleName(/Prateleira 1, posição 276 mm$/)
  await expect(upperLast).toHaveAccessibleName(/posição 160 mm$/)
  await expect(save).toBeDisabled()
  async function expectMoved() {
    await expect(upper).toHaveAccessibleName(/Prateleira 3, posição 240 mm$/)
    await expect(first).toHaveAccessibleName(/Prateleira 3, posição 400 mm$/)
    await expect(third).toHaveAccessibleName(/Prateleira 3, posição 516 mm$/)
    await expect(target).toHaveAccessibleName(/posição 612 mm$/)
    await expect(middle).toHaveAccessibleName(/posição 0 mm$/)
    await expect(last).toHaveAccessibleName(/posição 160 mm$/)
    await expect(upperLast).toHaveAccessibleName(/posição 0 mm$/)
    await expect(untouched).toHaveAccessibleName(/posição 0 mm$/)
    await expect(products).toHaveCount(10)
    await expect(marked).toHaveCount(0)
  }
  await target.click()
  await page.keyboard.press('Control+v')
  await expect(page.getByText('3 exposições movidas.', { exact: true })).toBeVisible()
  await expectMoved()
  await viewport.press('Control+v')
  await expectMoved()
  await viewport.press('Control+z')
  await expect(first).toHaveAccessibleName(/Prateleira 1, posição 0 mm$/)
  await expect(third).toHaveAccessibleName(/Prateleira 1, posição 276 mm$/)
  await expect(upperLast).toHaveAccessibleName(/posição 160 mm$/)
  await expect(target).toHaveAccessibleName(/posição 240 mm$/)
  await expect(save).toBeDisabled()
  await viewport.press('Control+y')
  await expectMoved()
  await page.getByRole('button', { name: 'Tela cheia', exact: true }).click()
  await viewport.press('Control+x')
  await shelf(2).click()
  await page.keyboard.press('Control+v')
  await expect(upper).toHaveAccessibleName(/Prateleira 2, posição 0 mm$/)
  await expect(first).toHaveAccessibleName(/Prateleira 2, posição 160 mm$/)
  await expect(third).toHaveAccessibleName(/Prateleira 2, posição 276 mm$/)
  await expect(upperLast).toHaveAccessibleName(/posição 372 mm$/)
  await expect(target).toHaveAccessibleName(/posição 240 mm$/)
  await page.setViewportSize({ width: 390, height: 844 })
  await page.getByRole('combobox', { name: 'Zoom do planograma' }).selectOption('50')
  await viewport.press('Control+x')
  await expect(stage.getByRole('status')).toHaveText('Recorte pendente: 3 exposições')
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBe(390)
  await page
    .getByRole('heading', { name: 'Recorte de grupo', exact: true })
    .scrollIntoViewIfNeeded()
  await page.screenshot({
    path: testInfo.outputPath('recorte-pendente-mobile.png'),
    fullPage: true,
  })
  await target.click()
  await page.keyboard.press('Control+v')
  await expectMoved()
  const saving = page.waitForRequest(
    (request) => request.method() === 'PUT' && new URL(request.url()).pathname.endsWith('/draft'),
  )
  await save.click()
  const body = (await saving).postDataJSON() as DraftWrite
  expect(new Set(body.placements.map((item) => item.id))).toEqual(new Set(allIds))
  expect(body.placements.find((item) => item.id === firstId)).toMatchObject({
    x: 400,
    facings: 2,
    rows: 2,
    rotation: 0,
  })
  expect(body.placements.find((item) => item.id === thirdId)).toMatchObject({
    x: 516,
    rotation: 90,
  })
  await expect(page.getByText('Rascunho salvo com sucesso.')).toBeVisible()
  await page.getByRole('button', { name: 'Sair da tela cheia' }).click()
  await page.getByRole('main').getByRole('link', { name: 'Planogramas', exact: true }).click()
  await page.getByRole('link', { name: 'Recorte de grupo', exact: true }).click()
  await page.getByRole('link', { name: 'Editar planograma' }).click()
  await expectMoved()
})

test('preserva o recorte nos campos, permite copiar e rejeita origens que desapareceram', async ({
  page,
}) => {
  await page.goto('/planogramas/novo?loja=horizonte-loja-1')
  await page.getByLabel('Nome do planograma').fill('Recorte seguro')
  await page.getByLabel('Categoria do planograma').selectOption('Refrigerantes')
  await page.getByRole('button', { name: 'Criar rascunho' }).click()
  const stage = page.getByRole('region', { name: 'Vista frontal' })
  const catalog = page.getByRole('region', { name: 'Produtos' })
  const viewport = stage.locator('.planogram-viewport')
  const products = stage.locator('.planogram-placement:not(.planogram-placement--preview)')
  const marked = stage.locator('.planogram-placement[data-cut="true"]')
  const product = (name: string, shelf: number) =>
    stage.getByRole('button', {
      name: new RegExp(`^${name}, Módulo 1, Prateleira ${shelf}, posição`),
    })
  const shelf = (number: number) =>
    stage.getByRole('button', { name: `Módulo 1, Prateleira ${number}`, exact: true })
  for (const name of ['Cola original 350 ml', 'Cola original 1,5 L']) {
    await catalog.getByRole('button', { name: `Adicionar ${name}`, exact: true }).click()
  }
  await catalog
    .getByLabel('Prateleira de destino')
    .selectOption({ label: 'Módulo 1 · Prateleira 2 (600 mm)' })
  await catalog.getByRole('button', { name: 'Adicionar Guaraná 1,5 L', exact: true }).click()
  const first = product('Cola original 350 ml', 1)
  const second = product('Cola original 1,5 L', 1)
  const firstId = await first.getAttribute('data-placement-id')
  await first.click()
  await second.click({ modifiers: ['Control'] })
  await page.keyboard.press('Control+x')
  const search = catalog.getByRole('searchbox', { name: 'Pesquisar produtos' })
  await search.fill('Cola')
  await search.press('Control+x')
  await expect(marked).toHaveCount(2)
  await expect(products).toHaveCount(3)
  await search.fill('')
  await viewport.press('Control+c')
  await expect(marked).toHaveCount(0)
  await expect(stage.getByRole('button', { name: 'Cancelar recorte' })).toHaveCount(0)
  await shelf(2).click()
  await page.keyboard.press('Control+v')
  await expect(products).toHaveCount(5)
  await expect(first).toHaveAccessibleName(/posição 0 mm$/)
  await expect(second).toHaveAccessibleName(/posição 58 mm$/)
  const copy = product('Cola original 350 ml', 2)
  await copy.click()
  await first.click({ modifiers: ['Control'] })
  await page.keyboard.press('Control+x')
  await expect(marked).toHaveCount(2)
  await viewport.press('Control+z')
  await expect(products).toHaveCount(3)
  await shelf(3).click()
  await page.keyboard.press('Control+v')
  await expect(stage.getByRole('alert')).toContainText('não está mais disponível')
  await expect(marked).toHaveCount(0)
  await expect(products).toHaveCount(3)
  await expect(first).toHaveAccessibleName(/Prateleira 1, posição 0 mm$/)
  await expect(stage.getByRole('button', { name: 'Cancelar recorte' })).toHaveCount(0)
  await first.click()
  await page.keyboard.press('Control+x')
  await shelf(3).click()
  await page.keyboard.press('Control+v')
  await expect(page.getByText('1 exposição movida.', { exact: true })).toBeVisible()
  await expect(stage.locator(`[data-placement-id="${firstId}"]`)).toHaveAccessibleName(
    /Prateleira 3, posição 0 mm$/,
  )
  await expect(second).toHaveAccessibleName(/posição 0 mm$/)
  await expect(products).toHaveCount(3)
})

test('exclui a seleção com Delete e fecha os vãos em várias prateleiras nos dois modos', async ({
  page,
}, testInfo) => {
  await page.setViewportSize({ width: 1440, height: 900 })
  await page.goto('/planogramas/novo?loja=horizonte-loja-1')
  await page.getByLabel('Nome do planograma').fill('Exclusão em grupo')
  await page.getByLabel('Categoria do planograma').selectOption('Refrigerantes')
  await page.getByRole('button', { name: 'Criar rascunho' }).click()
  const stage = page.getByRole('region', { name: 'Vista frontal' })
  const catalog = page.getByRole('region', { name: 'Produtos' })
  const destination = catalog.getByLabel('Prateleira de destino')
  const save = page.getByRole('button', { name: 'Salvar rascunho' })
  const properties = page.getByRole('button', { name: 'Propriedades', exact: true })
  const close = page.getByRole('button', { name: 'Fechar propriedades' })
  const undo = page.getByRole('button', { name: 'Desfazer', exact: true })
  const redo = page.getByRole('button', { name: 'Refazer', exact: true })
  const viewport = stage.locator('.planogram-viewport')
  const canvas = stage.locator('.planogram-canvas')
  const products = stage.locator('.planogram-placement:not(.planogram-placement--preview)')
  const product = (name: string, shelf: number, module = 1) =>
    stage.getByRole('button', {
      name: new RegExp(`^${name}, Módulo ${module}, Prateleira ${shelf}, posição`),
    })
  async function add(name: string, facings = 1, rotation = '0') {
    await catalog.getByRole('button', { name: `Adicionar ${name}`, exact: true }).click()
    if (facings === 1 && rotation === '0') return
    await properties.click()
    await page.getByRole('spinbutton', { name: 'Frentes', exact: true }).fill(String(facings))
    await page.getByRole('combobox', { name: 'Orientação', exact: true }).selectOption(rotation)
    await page.getByRole('button', { name: 'Aplicar alterações' }).click()
    await close.click()
  }
  await add('Cola original 350 ml', 2)
  await add('Cola original 1,5 L', 2)
  await add('Cola original 2 L', 1, '90')
  await add('Guaraná 350 ml')
  await destination.selectOption({ label: 'Módulo 1 · Prateleira 2 (600 mm)' })
  await add('Guaraná 1,5 L', 2)
  await add('Cola original 350 ml')
  await destination.selectOption({ label: 'Módulo 1 · Prateleira 3 (900 mm)' })
  await add('Cola original 1,5 L')
  await stage.getByRole('button', { name: 'Adicionar gôndola' }).click()
  await destination.selectOption({ label: 'Módulo 2 · Prateleira 1 (300 mm)' })
  await add('Cola original 350 ml')
  await add('Cola original 2 L')
  const first = product('Cola original 350 ml', 1)
  const middle = product('Cola original 1,5 L', 1)
  const third = product('Cola original 2 L', 1)
  const last = product('Guaraná 350 ml', 1)
  const upperFirst = product('Guaraná 1,5 L', 2)
  const upperLast = product('Cola original 350 ml', 2)
  const untouched = product('Cola original 1,5 L', 3)
  const otherFirst = product('Cola original 350 ml', 1, 2)
  const otherLast = product('Cola original 2 L', 1, 2)
  const allIds = await products.evaluateAll((nodes) =>
    nodes.map((node) => node.getAttribute('data-placement-id')!),
  )
  const selected = [first, third, upperFirst, otherFirst]
  const removedIds = await Promise.all(
    selected.map((item) => item.getAttribute('data-placement-id')),
  )
  await save.click()
  await expect(page.getByText('Rascunho salvo com sucesso.')).toBeVisible()
  await third.click()
  for (const item of [first, upperFirst, otherFirst]) await item.click({ modifiers: ['Control'] })
  await expect(stage.getByRole('status')).toHaveText('4 produtos selecionados')
  await properties.click()
  await page.getByRole('spinbutton', { name: 'Frentes', exact: true }).press('Delete')
  await expect(products).toHaveCount(9)
  await expect(stage.getByRole('status')).toHaveText('4 produtos selecionados')
  await expect(save).toBeDisabled()
  await close.click()
  async function expectRemoved(selectedCount = 0) {
    for (const item of selected) await expect(item).toHaveCount(0)
    await expect(products).toHaveCount(5)
    await expect(middle).toHaveAccessibleName(/posição 0 mm$/)
    await expect(last).toHaveAccessibleName(/posição 160 mm$/)
    await expect(upperLast).toHaveAccessibleName(/posição 0 mm$/)
    await expect(otherLast).toHaveAccessibleName(/posição 0 mm$/)
    await expect(untouched).toHaveAccessibleName(/posição 0 mm$/)
    await expect(stage.locator('.planogram-placement[aria-pressed="true"]')).toHaveCount(
      selectedCount,
    )
    await expect(stage.locator('.planogram-shelf-handle')).toHaveCount(10)
    await expect(stage.getByRole('button', { name: /^Gôndola Módulo/ })).toHaveCount(2)
  }
  async function expectRestored() {
    await expect(products).toHaveCount(9)
    await expect(stage.getByRole('status')).toHaveText('4 produtos selecionados')
    await expect(middle).toHaveAccessibleName(/posição 116 mm$/)
    await expect(third).toHaveAccessibleName(/posição 276 mm$/)
    await expect(last).toHaveAccessibleName(/posição 372 mm$/)
    await expect(upperLast).toHaveAccessibleName(/posição 160 mm$/)
    await expect(otherLast).toHaveAccessibleName(/posição 58 mm$/)
    await expect(save).toBeDisabled()
  }
  await viewport.press('Delete')
  await expect(page.getByText('4 exposições removidas.')).toBeVisible()
  await expectRemoved()
  await expect(viewport).toBeFocused()
  await undo.click()
  await expectRestored()
  await redo.click()
  await expectRemoved()
  await undo.click()
  await expectRestored()
  await page.getByRole('button', { name: 'Tela cheia', exact: true }).click()
  const origin = (await third.boundingBox())!
  const target = (await otherLast.boundingBox())!
  await page.mouse.move(origin.x + origin.width / 2, origin.y + origin.height / 2)
  await page.mouse.down()
  await page.mouse.move(target.x + target.width / 2, target.y + target.height / 2, { steps: 8 })
  await expect(canvas).toHaveAttribute('data-reordering', 'true')
  await page.keyboard.press('Delete')
  await page.mouse.up()
  await expect(canvas).toHaveAttribute('data-reordering', 'false')
  await expectRemoved()
  await viewport.press('Control+z')
  await expectRestored()
  await page.setViewportSize({ width: 390, height: 844 })
  await page.getByRole('combobox', { name: 'Zoom do planograma' }).selectOption('50')
  await viewport.press('Delete')
  await expectRemoved()
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBe(390)
  await page
    .getByRole('heading', { name: 'Exclusão em grupo', exact: true })
    .scrollIntoViewIfNeeded()
  await page.screenshot({ path: testInfo.outputPath('grupo-excluido-mobile.png'), fullPage: true })
  const saving = page.waitForRequest(
    (request) => request.method() === 'PUT' && new URL(request.url()).pathname.endsWith('/draft'),
  )
  await save.click()
  const body = (await saving).postDataJSON() as DraftWrite
  expect(new Set(body.placements.map((item) => item.id))).toEqual(
    new Set(allIds.filter((id) => !removedIds.includes(id))),
  )
  await expect(page.getByText('Rascunho salvo com sucesso.')).toBeVisible()
  await page.getByRole('button', { name: 'Sair da tela cheia' }).click()
  await page.getByRole('main').getByRole('link', { name: 'Planogramas', exact: true }).click()
  await page.getByRole('link', { name: 'Exclusão em grupo', exact: true }).click()
  await page.getByRole('link', { name: 'Editar planograma' }).click()
  await expectRemoved()
  for (const item of await products.all()) await item.click({ modifiers: ['Control'] })
  await page.keyboard.press('Delete')
  await expect(products).toHaveCount(0)
  await expect(page.getByText('5 exposições removidas.')).toBeVisible()
  await viewport.press('Delete')
  await expect(products).toHaveCount(0)
  await viewport.press('Control+z')
  await expectRemoved(5)
  await expect(save).toBeDisabled()
})

test('copia a seleção e cola o grupo abrindo espaço nos dois modos do editor', async ({
  page,
}, testInfo) => {
  await page.setViewportSize({ width: 1440, height: 900 })
  await page.goto('/planogramas/novo?loja=horizonte-loja-1')
  await page.getByLabel('Nome do planograma').fill('Cópia de grupo')
  await page.getByLabel('Categoria do planograma').selectOption('Refrigerantes')
  await page.getByRole('button', { name: 'Criar rascunho' }).click()
  const stage = page.getByRole('region', { name: 'Vista frontal' })
  const catalog = page.getByRole('region', { name: 'Produtos' })
  const save = page.getByRole('button', { name: 'Salvar rascunho' })
  const properties = page.getByRole('button', { name: 'Propriedades', exact: true })
  const destination = catalog.getByLabel('Prateleira de destino')
  const product = (name: string, shelf: number) =>
    stage.getByRole('button', {
      name: new RegExp(`^${name}, Módulo 1, Prateleira ${shelf}, posição`),
    })
  const shelf = (number: number) =>
    stage.getByRole('button', { name: `Módulo 1, Prateleira ${number}`, exact: true })
  const count = stage.locator('.planogram-placement:not(.planogram-placement--preview)')
  async function add(name: string, facings: number, rows = 1, rotation = '0') {
    await catalog.getByRole('button', { name: `Adicionar ${name}`, exact: true }).click()
    await properties.click()
    await page.getByRole('spinbutton', { name: 'Frentes', exact: true }).fill(String(facings))
    await page.getByLabel('Fileiras em profundidade').fill(String(rows))
    await page.getByRole('combobox', { name: 'Orientação', exact: true }).selectOption(rotation)
    await page.getByRole('button', { name: 'Aplicar alterações' }).click()
    await page.getByRole('button', { name: 'Fechar propriedades' }).click()
  }
  await add('Cola original 350 ml', 2, 2)
  await add('Cola original 1,5 L', 2)
  await add('Cola original 2 L', 1, 1, '90')
  await destination.selectOption({ label: 'Módulo 1 · Prateleira 2 (600 mm)' })
  await add('Guaraná 1,5 L', 3)
  await add('Cola original 350 ml', 2)
  await destination.selectOption({ label: 'Módulo 1 · Prateleira 3 (900 mm)' })
  await add('Guaraná 1,5 L', 16)
  const first = product('Cola original 350 ml', 1)
  const third = product('Cola original 2 L', 1)
  const middle = product('Cola original 1,5 L', 1)
  const firstId = await first.getAttribute('data-placement-id')
  const thirdId = await third.getAttribute('data-placement-id')
  const targetId = await product('Cola original 350 ml', 2).getAttribute('data-placement-id')
  const target = stage.locator(`[data-placement-id="${targetId}"]`)
  await save.click()
  await expect(page.getByText('Rascunho salvo com sucesso.')).toBeVisible()
  await third.click()
  await first.click({ modifiers: ['Control'] })
  await page.keyboard.press('Control+c')
  await expect(page.getByText('2 exposições copiadas.')).toBeVisible()
  await expect(save).toBeDisabled()
  await first.click()
  await properties.click()
  await page.getByLabel('Fileiras em profundidade').fill('3')
  await page.getByRole('button', { name: 'Aplicar alterações' }).click()
  await page.getByRole('button', { name: 'Fechar propriedades' }).click()
  await save.click()
  await expect(page.getByText('Rascunho salvo com sucesso.')).toBeVisible()
  await shelf(3).click()
  await page.keyboard.press('Control+v')
  await expect(stage.getByRole('alert')).toContainText('largura da prateleira')
  await expect(count).toHaveCount(6)
  await expect(save).toBeDisabled()
  await target.click()
  await page.keyboard.press('Control+v')
  await expect(page.getByText('2 exposições coladas.')).toBeVisible()
  await expect(count).toHaveCount(8)
  await expect(stage.getByRole('status')).toHaveText('2 produtos selecionados')
  const pastedFirstId = await stage
    .getByRole('button', {
      name: 'Cola original 350 ml, Módulo 1, Prateleira 2, posição 240 mm',
      exact: true,
    })
    .getAttribute('data-placement-id')
  const pastedFirst = stage.locator(`[data-placement-id="${pastedFirstId}"]`)
  const pastedThird = product('Cola original 2 L', 2)
  const pastedThirdId = await pastedThird.getAttribute('data-placement-id')
  expect(pastedFirstId).not.toBe(firstId)
  expect(pastedThirdId).not.toBe(thirdId)
  await expect(pastedThird).toHaveAccessibleName(/posição 356 mm$/)
  await expect(target).toHaveAccessibleName(/posição 452 mm$/)
  await expect(first).toHaveAccessibleName(/posição 0 mm$/)
  await expect(middle).toHaveAccessibleName(/posição 116 mm$/)
  await expect(third).toHaveAccessibleName(/posição 276 mm$/)
  await page.getByRole('button', { name: 'Desfazer', exact: true }).click()
  await expect(count).toHaveCount(6)
  await expect(target).toHaveAccessibleName(/posição 240 mm$/)
  await page.getByRole('button', { name: 'Refazer', exact: true }).click()
  await expect(pastedFirst).toHaveAccessibleName(/posição 240 mm$/)
  await expect(pastedThird).toHaveAttribute('data-placement-id', pastedThirdId!)
  await expect(target).toHaveAccessibleName(/posição 452 mm$/)
  await pastedFirst.click()
  await properties.click()
  await expect(page.getByLabel('Fileiras em profundidade')).toHaveValue('2')
  await expect(page.getByRole('spinbutton', { name: 'Frentes', exact: true })).toHaveValue('2')
  await page.getByRole('button', { name: 'Fechar propriedades' }).click()
  await pastedThird.click()
  await properties.click()
  await expect(page.getByRole('combobox', { name: 'Orientação', exact: true })).toHaveValue('90')
  await page.getByRole('button', { name: 'Fechar propriedades' }).click()
  await page.getByRole('button', { name: 'Tela cheia', exact: true }).click()
  await shelf(4).click()
  await page.keyboard.press('Control+v')
  await expect(product('Cola original 350 ml', 4)).toHaveAccessibleName(/posição 0 mm$/)
  await expect(product('Cola original 2 L', 4)).toHaveAccessibleName(/posição 116 mm$/)
  await expect(count).toHaveCount(10)
  const olderCopyId = await product('Cola original 350 ml', 4).getAttribute('data-placement-id')
  await page.setViewportSize({ width: 390, height: 844 })
  await page.keyboard.press('Control+v')
  await expect(count).toHaveCount(12)
  await expect(stage.locator(`[data-placement-id="${olderCopyId}"]`)).toHaveAccessibleName(
    /posição 212 mm$/,
  )
  await expect(stage.getByRole('status')).toHaveText('2 produtos selecionados')
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBe(390)
  await page.screenshot({ path: testInfo.outputPath('grupo-copiado-mobile.png'), fullPage: true })
  const saving = page.waitForRequest(
    (request) => request.method() === 'PUT' && new URL(request.url()).pathname.endsWith('/draft'),
  )
  await save.click()
  const body = (await saving).postDataJSON() as DraftWrite
  expect(new Set(body.placements.map((item) => item.id)).size).toBe(12)
  const firstCopies = body.placements.filter((item) => item.copiedFrom === firstId)
  const thirdCopies = body.placements.filter((item) => item.copiedFrom === thirdId)
  expect(firstCopies).toHaveLength(3)
  expect(thirdCopies).toHaveLength(3)
  expect(
    firstCopies.every((item) => item.facings === 2 && item.rows === 2 && item.rotation === 0),
  ).toBe(true)
  expect(thirdCopies.every((item) => item.rotation === 90)).toBe(true)
  expect(body.placements.find((item) => item.id === firstId)?.rows).toBe(3)
  await expect(page.getByText('Rascunho salvo com sucesso.')).toBeVisible()
  await page.getByRole('button', { name: 'Sair da tela cheia' }).click()
  await page.getByRole('main').getByRole('link', { name: 'Planogramas', exact: true }).click()
  await page.getByRole('link', { name: 'Cópia de grupo', exact: true }).click()
  await page.getByRole('link', { name: 'Editar planograma' }).click()
  await expect(count).toHaveCount(12)
  await expect(pastedFirst).toHaveAccessibleName(/posição 240 mm$/)
  await expect(target).toHaveAccessibleName(/posição 452 mm$/)
  await expect(first).toHaveAccessibleName(/posição 0 mm$/)
  await expect(third).toHaveAccessibleName(/posição 276 mm$/)
})

test('seleciona com Ctrl e transfere um grupo em ordem nos dois modos do editor', async ({
  page,
}) => {
  await page.setViewportSize({ width: 1440, height: 900 })
  await page.goto('/planogramas/novo?loja=horizonte-loja-1')
  await page.getByLabel('Nome do planograma').fill('Transferência de grupo')
  await page.getByLabel('Categoria do planograma').selectOption('Refrigerantes')
  await page.getByRole('button', { name: 'Criar rascunho' }).click()
  const stage = page.getByRole('region', { name: 'Vista frontal' })
  const catalog = page.getByRole('region', { name: 'Produtos' })
  const canvas = stage.locator('.planogram-canvas')
  const save = page.getByRole('button', { name: 'Salvar rascunho' })
  const properties = page.getByRole('button', { name: 'Propriedades', exact: true })
  const destination = catalog.getByLabel('Prateleira de destino')
  const product = (name: string, shelf: number) =>
    stage.getByRole('button', {
      name: new RegExp(`^${name}, Módulo 1, Prateleira ${shelf}, posição`),
    })
  async function add(name: string, facings: number) {
    await catalog.getByRole('button', { name: `Adicionar ${name}`, exact: true }).click()
    await properties.click()
    await page.getByRole('spinbutton', { name: 'Frentes', exact: true }).fill(String(facings))
    await page.getByRole('button', { name: 'Aplicar alterações' }).click()
    await page.getByRole('button', { name: 'Fechar propriedades' }).click()
  }
  await add('Cola original 350 ml', 2)
  await add('Cola original 1,5 L', 2)
  await add('Cola original 2 L', 1)
  await add('Guaraná 350 ml', 1)
  await destination.selectOption({ label: 'Módulo 1 · Prateleira 2 (600 mm)' })
  await add('Guaraná 1,5 L', 3)
  await add('Cola original 350 ml', 2)
  await destination.selectOption({ label: 'Módulo 1 · Prateleira 3 (900 mm)' })
  await add('Guaraná 1,5 L', 16)
  const first = product('Cola original 350 ml', 1)
  const third = product('Cola original 2 L', 1)
  const between = product('Cola original 1,5 L', 1)
  const last = product('Guaraná 350 ml', 1)
  const target = product('Cola original 350 ml', 2)
  const full = product('Guaraná 1,5 L', 3)
  const movedThird = product('Cola original 2 L', 2)
  const firstId = await first.getAttribute('data-placement-id')
  const thirdId = await third.getAttribute('data-placement-id')
  const targetId = await target.getAttribute('data-placement-id')
  const targetItem = stage.locator(`[data-placement-id="${targetId}"]`)
  const movedFirstItem = stage.locator(`[data-placement-id="${firstId}"]`)
  await save.click()
  await expect(page.getByText('Rascunho salvo com sucesso.')).toBeVisible()
  await third.click()
  await first.click({ modifiers: ['Control'] })
  await expect(first).toHaveAttribute('aria-pressed', 'true')
  await expect(third).toHaveAttribute('aria-pressed', 'true')
  await expect(between).toHaveAttribute('aria-pressed', 'false')
  await expect(stage.getByRole('status')).toHaveText('2 produtos selecionados')
  await first.click({ modifiers: ['Control'] })
  await expect(first).toHaveAttribute('aria-pressed', 'false')
  await first.click({ modifiers: ['Control'] })
  await expect(stage.getByRole('status')).toHaveText('2 produtos selecionados')

  async function beginGroup(from: Locator, to: Locator) {
    await from.scrollIntoViewIfNeeded()
    await to.scrollIntoViewIfNeeded()
    const origin = (await from.boundingBox())!
    const end = (await to.boundingBox())!
    await page.mouse.move(origin.x + origin.width / 2, origin.y + origin.height / 2)
    await page.mouse.down()
    await page.mouse.move(end.x + end.width * 0.2, end.y + end.height / 2, { steps: 8 })
  }

  await beginGroup(third, targetItem)
  await expect(canvas).toHaveAttribute('data-reordering', 'true')
  await expect(first).toHaveAttribute('data-dragging', 'true')
  await expect(third).toHaveAttribute('data-dragging', 'true')
  expect(await between.evaluate((node) => parseFloat(node.style.left))).toBe(0)
  expect(await targetItem.evaluate((node) => parseFloat(node.style.left))).toBeCloseTo(
    (458 * 100) / 1300,
    2,
  )
  await expect(save).toBeDisabled()
  await page.keyboard.press('Escape')
  await page.mouse.up()
  await expect(first).toHaveAccessibleName(/posição 0 mm$/)
  await expect(third).toHaveAccessibleName(/posição 276 mm$/)
  await expect(targetItem).toHaveAccessibleName(/posição 240 mm$/)
  await expect(stage.getByRole('status')).toHaveText('2 produtos selecionados')
  await beginGroup(third, full)
  await page.mouse.up()
  await expect(stage.getByRole('alert')).toContainText('largura da prateleira')
  await expect(third).toHaveAccessibleName(/posição 276 mm$/)
  await expect(between).toHaveAccessibleName(/posição 116 mm$/)
  await expect(save).toBeDisabled()

  await beginGroup(third, targetItem)
  await page.mouse.up()
  await expect(movedFirstItem).toHaveAccessibleName(/Prateleira 2, posição 240 mm$/)
  await expect(movedThird).toHaveAccessibleName(/posição 356 mm$/)
  await expect(movedThird).toHaveAttribute('data-placement-id', thirdId!)
  await expect(between).toHaveAccessibleName(/posição 0 mm$/)
  await expect(last).toHaveAccessibleName(/posição 160 mm$/)
  await expect(targetItem).toHaveAccessibleName(/posição 458 mm$/)
  await expect(
    stage.locator('.planogram-placement:not(.planogram-placement--preview)'),
  ).toHaveCount(7)
  await page.getByRole('button', { name: 'Desfazer', exact: true }).click()
  await expect(first).toHaveAccessibleName(/posição 0 mm$/)
  await expect(third).toHaveAccessibleName(/posição 276 mm$/)
  await expect(targetItem).toHaveAccessibleName(/posição 240 mm$/)
  await page.getByRole('button', { name: 'Refazer', exact: true }).click()
  await expect(movedFirstItem).toHaveAccessibleName(/Prateleira 2, posição 240 mm$/)
  await expect(movedThird).toHaveAccessibleName(/posição 356 mm$/)
  await page.getByRole('button', { name: 'Tela cheia', exact: true }).click()
  await beginGroup(movedThird, last)
  await page.mouse.up()
  await expect(first).toHaveAccessibleName(/posição 160 mm$/)
  await expect(third).toHaveAccessibleName(/posição 276 mm$/)
  await expect(last).toHaveAccessibleName(/posição 378 mm$/)
  await expect(targetItem).toHaveAccessibleName(/posição 240 mm$/)
  await expect(first).toHaveAttribute('aria-pressed', 'true')
  await expect(third).toHaveAttribute('aria-pressed', 'true')
  await page.setViewportSize({ width: 390, height: 844 })
  await beginGroup(third, targetItem)
  await page.mouse.up()
  await expect(movedFirstItem).toHaveAccessibleName(/Prateleira 2, posição 240 mm$/)
  await expect(movedThird).toHaveAccessibleName(/posição 356 mm$/)
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBe(390)
  await save.click()
  await expect(page.getByText('Rascunho salvo com sucesso.')).toBeVisible()
  await page.getByRole('button', { name: 'Sair da tela cheia' }).click()
  await page.getByRole('main').getByRole('link', { name: 'Planogramas', exact: true }).click()
  await page.getByRole('link', { name: 'Transferência de grupo', exact: true }).click()
  await page.getByRole('link', { name: 'Editar planograma' }).click()
  await expect(movedFirstItem).toHaveAccessibleName(/Prateleira 2, posição 240 mm$/)
  await expect(movedThird).toHaveAccessibleName(/posição 356 mm$/)
  await expect(between).toHaveAccessibleName(/posição 0 mm$/)
  await expect(targetItem).toHaveAccessibleName(/posição 458 mm$/)
})

test('transfere entre produtos com prévia das duas prateleiras, histórico e tela cheia', async ({
  page,
}) => {
  await page.setViewportSize({ width: 1440, height: 900 })
  await page.goto('/planogramas/novo?loja=horizonte-loja-1')
  await page.getByLabel('Nome do planograma').fill('Transferência entre produtos')
  await page.getByLabel('Categoria do planograma').selectOption('Refrigerantes')
  await page.getByRole('button', { name: 'Criar rascunho' }).click()
  const stage = page.getByRole('region', { name: 'Vista frontal' })
  const canvas = stage.locator('.planogram-canvas')
  const catalog = page.getByRole('region', { name: 'Produtos' })
  const destination = catalog.getByLabel('Prateleira de destino')
  const save = page.getByRole('button', { name: 'Salvar rascunho' })
  const properties = page.getByRole('button', { name: 'Propriedades', exact: true })
  const close = page.getByRole('button', { name: 'Fechar propriedades' })
  const undo = page.getByRole('button', { name: 'Desfazer', exact: true })
  const redo = page.getByRole('button', { name: 'Refazer', exact: true })
  const product = (name: string, shelf: number) =>
    stage.getByRole('button', {
      name: new RegExp(`^${name}, Módulo 1, Prateleira ${shelf}, posição`),
    })
  async function add(name: string, facings: number) {
    await catalog.getByRole('button', { name: `Adicionar ${name}`, exact: true }).click()
    await properties.click()
    await page.getByRole('spinbutton', { name: 'Frentes', exact: true }).fill(String(facings))
    await page.getByRole('button', { name: 'Aplicar alterações' }).click()
    await close.click()
  }
  await add('Cola original 350 ml', 2)
  await add('Cola original 1,5 L', 2)
  await add('Cola original 2 L', 1)
  await destination.selectOption({ label: 'Módulo 1 · Prateleira 2 (600 mm)' })
  await add('Guaraná 350 ml', 3)
  await add('Guaraná 1,5 L', 3)
  await destination.selectOption({ label: 'Módulo 1 · Prateleira 3 (900 mm)' })
  await add('Cola original 350 ml', 22)
  const first = product('Cola original 350 ml', 1)
  const source = product('Cola original 1,5 L', 1)
  const right = product('Cola original 2 L', 1)
  const targetLeft = product('Guaraná 350 ml', 2)
  const targetRight = product('Guaraná 1,5 L', 2)
  const full = product('Cola original 350 ml', 3)
  const moved = product('Cola original 1,5 L', 2)
  const originalId = await source.getAttribute('data-placement-id')
  await save.click()
  await expect(page.getByText('Rascunho salvo com sucesso.')).toBeVisible()

  async function beginTransfer(from: Locator, to: Locator) {
    await from.scrollIntoViewIfNeeded()
    await to.scrollIntoViewIfNeeded()
    const start = (await from.boundingBox())!
    const end = (await to.boundingBox())!
    await page.mouse.move(start.x + start.width / 2, start.y + start.height / 2)
    await page.mouse.down()
    await page.mouse.move(end.x + end.width * 0.2, end.y + end.height / 2, { steps: 8 })
  }

  await beginTransfer(source, targetRight)
  await expect(canvas).toHaveAttribute('data-reordering', 'true')
  expect(await right.evaluate((node) => parseFloat(node.style.left))).toBeCloseTo(
    (116 * 100) / 1300,
    2,
  )
  expect(await targetRight.evaluate((node) => parseFloat(node.style.left))).toBeCloseTo(
    (334 * 100) / 1300,
    2,
  )
  await expect(right).toHaveAccessibleName(/posição 276 mm$/)
  await expect(targetRight).toHaveAccessibleName(/posição 174 mm$/)
  await expect(save).toBeDisabled()
  await page.keyboard.press('Escape')
  await page.mouse.up()
  await expect(source).toHaveAccessibleName(/posição 116 mm$/)
  await expect(right).toHaveAccessibleName(/posição 276 mm$/)
  await expect(targetRight).toHaveAccessibleName(/posição 174 mm$/)
  await expect(save).toBeDisabled()

  await beginTransfer(source, full)
  await expect(source).toHaveAttribute('data-invalid', 'true')
  await page.mouse.up()
  await expect(stage.getByRole('alert')).toContainText('ultrapassa a largura da prateleira')
  await expect(source).toHaveAccessibleName(/posição 116 mm$/)
  await expect(right).toHaveAccessibleName(/posição 276 mm$/)
  await expect(full).toHaveAccessibleName(/posição 0 mm$/)
  await expect(save).toBeDisabled()

  await beginTransfer(source, targetRight)
  await page.mouse.up()
  await expect(source).toHaveCount(0)
  await expect(moved).toHaveAccessibleName(/posição 174 mm$/)
  await expect(moved).toHaveAttribute('data-placement-id', originalId!)
  await expect(first).toHaveAccessibleName(/posição 0 mm$/)
  await expect(right).toHaveAccessibleName(/posição 116 mm$/)
  await expect(targetRight).toHaveAccessibleName(/posição 334 mm$/)
  await expect(targetLeft).toHaveAccessibleName(/posição 0 mm$/)
  await undo.click()
  await expect(source).toHaveAccessibleName(/posição 116 mm$/)
  await expect(right).toHaveAccessibleName(/posição 276 mm$/)
  await expect(targetRight).toHaveAccessibleName(/posição 174 mm$/)
  await redo.click()
  await expect(moved).toHaveAccessibleName(/posição 174 mm$/)
  await expect(right).toHaveAccessibleName(/posição 116 mm$/)

  await page.getByRole('button', { name: 'Tela cheia', exact: true }).click()
  await page.getByRole('combobox', { name: 'Zoom do planograma' }).selectOption('125')
  await beginTransfer(moved, first)
  await page.mouse.up()
  await expect(source).toHaveAccessibleName(/posição 0 mm$/)
  await expect(source).toHaveAttribute('data-placement-id', originalId!)
  await expect(first).toHaveAccessibleName(/posição 160 mm$/)
  await expect(right).toHaveAccessibleName(/posição 276 mm$/)
  await expect(targetRight).toHaveAccessibleName(/posição 174 mm$/)
  await expect(full).toHaveAccessibleName(/posição 0 mm$/)
  await properties.click()
  await expect(page.getByRole('spinbutton', { name: 'Frentes', exact: true })).toHaveValue('2')
  await close.click()
  await page.setViewportSize({ width: 390, height: 844 })
  await page.getByRole('combobox', { name: 'Zoom do planograma' }).selectOption('100')
  await beginTransfer(source, targetRight)
  await page.mouse.up()
  await expect(moved).toHaveAccessibleName(/posição 174 mm$/)
  await expect(first).toHaveAccessibleName(/posição 0 mm$/)
  await expect(right).toHaveAccessibleName(/posição 116 mm$/)
  await expect(targetRight).toHaveAccessibleName(/posição 334 mm$/)
  await beginTransfer(moved, first)
  await page.mouse.up()
  await expect(source).toHaveAccessibleName(/posição 0 mm$/)
  await expect(first).toHaveAccessibleName(/posição 160 mm$/)
  await expect(targetRight).toHaveAccessibleName(/posição 174 mm$/)
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBe(390)
  await save.click()
  await expect(page.getByText('Rascunho salvo com sucesso.')).toBeVisible()
  await page.getByRole('button', { name: 'Sair da tela cheia' }).click()
  await page.getByRole('main').getByRole('link', { name: 'Planogramas', exact: true }).click()
  await page.getByRole('link', { name: 'Transferência entre produtos', exact: true }).click()
  await page.getByRole('link', { name: 'Editar planograma' }).click()
  await expect(source).toHaveAccessibleName(/posição 0 mm$/)
  await expect(source).toHaveAttribute('data-placement-id', originalId!)
  await expect(first).toHaveAccessibleName(/posição 160 mm$/)
  await expect(right).toHaveAccessibleName(/posição 276 mm$/)
  await expect(targetRight).toHaveAccessibleName(/posição 174 mm$/)
})

test('insere produtos do catálogo entre vizinhos com prévia e validação nos dois modos', async ({
  page,
}) => {
  await page.setViewportSize({ width: 1440, height: 900 })
  await page.goto('/planogramas/novo?loja=horizonte-loja-1')
  await page.getByLabel('Nome do planograma').fill('Inserção entre produtos')
  await page.getByLabel('Categoria do planograma').selectOption('Refrigerantes')
  await page.getByRole('button', { name: 'Criar rascunho' }).click()
  const stage = page.getByRole('region', { name: 'Vista frontal' })
  const canvas = stage.locator('.planogram-canvas')
  const catalog = page.getByRole('region', { name: 'Produtos' })
  const save = page.getByRole('button', { name: 'Salvar rascunho' })
  const properties = page.getByRole('button', { name: 'Propriedades', exact: true })
  const close = page.getByRole('button', { name: 'Fechar propriedades' })
  const product = (name: string, shelf = 1) =>
    stage.getByRole('button', {
      name: new RegExp(`^${name}, Módulo 1, Prateleira ${shelf}, posição`),
    })
  async function add(name: string, facings: number) {
    await catalog.getByRole('button', { name: `Adicionar ${name}`, exact: true }).click()
    await properties.click()
    await page.getByRole('spinbutton', { name: 'Frentes', exact: true }).fill(String(facings))
    await page.getByRole('button', { name: 'Aplicar alterações' }).click()
    await close.click()
  }
  for (const [name, facings] of [
    ['Cola original 350 ml', 4],
    ['Cola original 2 L', 3],
    ['Guaraná 350 ml', 3],
  ] as const)
    await add(name, facings)
  await catalog
    .getByLabel('Prateleira de destino')
    .selectOption({ label: 'Módulo 1 · Prateleira 2 (600 mm)' })
  await add('Guaraná 1,5 L', 16)
  const first = product('Cola original 350 ml')
  const middle = product('Cola original 2 L')
  const last = product('Guaraná 350 ml')
  const otherShelf = product('Guaraná 1,5 L', 2)
  const inserted = product('Cola original 1,5 L')
  await save.click()
  await expect(page.getByText('Rascunho salvo com sucesso.')).toBeVisible()

  async function beginInsert(name: string, target: Locator) {
    const source = catalog.getByText(name, { exact: true })
    await source.scrollIntoViewIfNeeded()
    await target.scrollIntoViewIfNeeded()
    const from = (await source.boundingBox())!
    const to = (await target.boundingBox())!
    await page.mouse.move(from.x + from.width / 2, from.y + from.height / 2)
    await page.mouse.down()
    await page.mouse.move(to.x + to.width * 0.2, to.y + to.height / 2, { steps: 8 })
  }

  await beginInsert('Cola original 1,5 L', middle)
  await expect(canvas).toHaveAttribute('data-reordering', 'true')
  const ghost = stage.locator('.planogram-placement--preview')
  await expect(stage.getByLabel('Área gráfica do planograma')).toBeFocused()
  await expect(ghost).toHaveAttribute('data-invalid', 'false')
  expect(await middle.evaluate((node) => parseFloat(node.style.left))).toBeCloseTo(24, 2)
  await expect(middle).toHaveAccessibleName(/posição 232 mm$/)
  await expect(save).toBeDisabled()
  await page.keyboard.press('Escape')
  await page.mouse.up()
  await expect(ghost).toHaveCount(0)
  await expect(inserted).toHaveCount(0)
  await expect(middle).toHaveAccessibleName(/posição 232 mm$/)
  await expect(save).toBeDisabled()

  await beginInsert('Cola original 1,5 L', middle)
  await page.mouse.up()
  await expect(first).toHaveAccessibleName(/posição 0 mm$/)
  await expect(inserted).toHaveAccessibleName(/posição 232 mm$/)
  await expect(middle).toHaveAccessibleName(/posição 312 mm$/)
  await expect(last).toHaveAccessibleName(/posição 618 mm$/)
  await expect(otherShelf).toHaveAccessibleName(/posição 0 mm$/)
  await page.getByRole('button', { name: 'Desfazer', exact: true }).click()
  await expect(inserted).toHaveCount(0)
  await expect(middle).toHaveAccessibleName(/posição 232 mm$/)
  await page.getByRole('button', { name: 'Refazer', exact: true }).click()
  await expect(inserted).toHaveAccessibleName(/posição 232 mm$/)
  await expect(last).toHaveAccessibleName(/posição 618 mm$/)
  await save.click()
  await expect(page.getByText('Rascunho salvo com sucesso.')).toBeVisible()

  await page.getByRole('button', { name: 'Tela cheia', exact: true }).click()
  await page.getByRole('combobox', { name: 'Zoom do planograma' }).selectOption('125')
  await beginInsert('Guaraná 1,5 L', middle)
  await page.mouse.up()
  const secondInserted = product('Guaraná 1,5 L')
  await expect(secondInserted).toHaveAccessibleName(/posição 312 mm$/)
  await expect(middle).toHaveAccessibleName(/posição 392 mm$/)
  await expect(last).toHaveAccessibleName(/posição 698 mm$/)
  await save.click()
  await expect(page.getByText('Rascunho salvo com sucesso.')).toBeVisible()

  await beginInsert('Cola original 350 ml', otherShelf)
  await expect(ghost).toHaveAttribute('data-invalid', 'true')
  await page.mouse.up()
  await expect(stage.getByRole('alert')).toContainText('ultrapassa a largura da prateleira')
  await expect(otherShelf).toHaveAccessibleName(/posição 0 mm$/)
  await expect(
    stage.getByRole('button', { name: /Cola original 350 ml, Módulo 1, Prateleira 2/ }),
  ).toHaveCount(0)
  await expect(save).toBeDisabled()
  await page.getByRole('button', { name: 'Sair da tela cheia' }).click()
  await page.setViewportSize({ width: 390, height: 844 })
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBe(390)
  await page.getByRole('main').getByRole('link', { name: 'Planogramas', exact: true }).click()
  await page.getByRole('link', { name: 'Inserção entre produtos', exact: true }).click()
  await page.getByRole('link', { name: 'Editar planograma' }).click()
  await expect(first).toHaveAccessibleName(/posição 0 mm$/)
  await expect(inserted).toHaveAccessibleName(/posição 232 mm$/)
  await expect(secondInserted).toHaveAccessibleName(/posição 312 mm$/)
  await expect(middle).toHaveAccessibleName(/posição 392 mm$/)
  await expect(last).toHaveAccessibleName(/posição 698 mm$/)
})

test('reordena produtos em uma prateleira cheia com prévia, histórico e tela cheia', async ({
  page,
}) => {
  await page.setViewportSize({ width: 1440, height: 900 })
  await page.goto('/planogramas/novo?loja=horizonte-loja-1')
  await page.getByLabel('Nome do planograma').fill('Ordem dos produtos')
  await page.getByLabel('Categoria do planograma').selectOption('Refrigerantes')
  await page.getByRole('button', { name: 'Criar rascunho' }).click()
  const stage = page.getByRole('region', { name: 'Vista frontal' })
  const drawing = stage.getByLabel('Área gráfica do planograma')
  const canvas = drawing.locator('.planogram-canvas')
  const catalog = page.getByRole('region', { name: 'Produtos' })
  const save = page.getByRole('button', { name: 'Salvar rascunho' })
  const zoom = page.getByRole('combobox', { name: 'Zoom do planograma' })
  const originalOrder = [
    ['Cola original 350 ml', 10],
    ['Cola original 1,5 L', 5],
    ['Cola original 2 L', 2],
    ['Guaraná 350 ml', 2],
  ] as const
  const product = (name: string, shelf = 1) =>
    stage.getByRole('button', {
      name: new RegExp(`^${name}, Módulo 1, Prateleira ${shelf}, posição`),
    })
  const [first, second, third, last] = originalOrder.map(([name]) => product(name))
  for (const [name, facings] of originalOrder) {
    await catalog.getByRole('button', { name: `Adicionar ${name}`, exact: true }).click()
    await page.getByRole('button', { name: 'Propriedades', exact: true }).click()
    await page.getByRole('spinbutton', { name: 'Frentes', exact: true }).fill(String(facings))
    await page.getByRole('button', { name: 'Aplicar alterações' }).click()
    await page.getByRole('button', { name: 'Fechar propriedades' }).click()
  }
  await catalog
    .getByLabel('Prateleira de destino')
    .selectOption({ label: 'Módulo 1 · Prateleira 2 (600 mm)' })
  await catalog.getByRole('button', { name: 'Adicionar Guaraná 1,5 L', exact: true }).click()
  const otherShelf = product('Guaraná 1,5 L', 2)
  await save.click()
  await expect(page.getByText('Rascunho salvo com sucesso.')).toBeVisible()

  async function beginDrag(from: Locator, to: Locator, portion: number) {
    await from.scrollIntoViewIfNeeded()
    await to.scrollIntoViewIfNeeded()
    const source = (await from.boundingBox())!
    const target = (await to.boundingBox())!
    await page.mouse.move(source.x + source.width / 2, source.y + source.height / 2)
    await page.mouse.down()
    await page.mouse.move(target.x + target.width * portion, source.y + source.height / 2, {
      steps: 8,
    })
  }

  await beginDrag(first, third, 0.8)
  await expect(canvas).toHaveAttribute('data-reordering', 'true')
  expect(await second.evaluate((node) => node.style.left)).toBe('0%')
  await expect(second).toHaveAccessibleName(/posição 580 mm$/)
  await expect(save).toBeDisabled()
  await page.mouse.up()
  await expect(second).toHaveAccessibleName(/posição 0 mm$/)
  await expect(third).toHaveAccessibleName(/posição 400 mm$/)
  await expect(first).toHaveAccessibleName(/posição 604 mm$/)
  await expect(last).toHaveAccessibleName(/posição 1184 mm$/)
  await expect(otherShelf).toHaveAccessibleName(/posição 0 mm$/)
  await page.getByRole('button', { name: 'Desfazer', exact: true }).click()
  await expect(first).toHaveAccessibleName(/posição 0 mm$/)
  await expect(second).toHaveAccessibleName(/posição 580 mm$/)
  await page.getByRole('button', { name: 'Refazer', exact: true }).click()
  await expect(first).toHaveAccessibleName(/posição 604 mm$/)
  await save.click()
  await expect(page.getByText('Rascunho salvo com sucesso.')).toBeVisible()

  await beginDrag(first, second, 0.2)
  await expect(canvas).toHaveAttribute('data-reordering', 'true')
  await page.keyboard.press('Escape')
  await page.mouse.up()
  await expect(canvas).toHaveAttribute('data-reordering', 'false')
  await expect(first).toHaveAccessibleName(/posição 604 mm$/)
  await expect(save).toBeDisabled()

  await page.getByRole('button', { name: 'Tela cheia', exact: true }).click()
  await zoom.selectOption('125')
  await beginDrag(last, second, 0.2)
  await page.mouse.up()
  await expect(last).toHaveAccessibleName(/posição 0 mm$/)
  await expect(second).toHaveAccessibleName(/posição 116 mm$/)
  await expect(third).toHaveAccessibleName(/posição 516 mm$/)
  await expect(first).toHaveAccessibleName(/posição 720 mm$/)

  await page.setViewportSize({ width: 390, height: 844 })
  await zoom.selectOption('100')
  await beginDrag(first, last, 0.2)
  await page.mouse.up()
  await expect(first).toHaveAccessibleName(/posição 0 mm$/)
  await expect(last).toHaveAccessibleName(/posição 580 mm$/)
  await expect(second).toHaveAccessibleName(/posição 696 mm$/)
  await expect(third).toHaveAccessibleName(/posição 1096 mm$/)
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBe(390)
  await save.click()
  await expect(page.getByText('Rascunho salvo com sucesso.')).toBeVisible()
  await page.getByRole('button', { name: 'Sair da tela cheia' }).click()
  await page.getByRole('main').getByRole('link', { name: 'Planogramas', exact: true }).click()
  await page.getByRole('link', { name: 'Ordem dos produtos', exact: true }).click()
  await page.getByRole('link', { name: 'Editar planograma' }).click()
  await expect(first).toHaveAccessibleName(/posição 0 mm$/)
  await expect(last).toHaveAccessibleName(/posição 580 mm$/)
  await expect(second).toHaveAccessibleName(/posição 696 mm$/)
  await expect(third).toHaveAccessibleName(/posição 1096 mm$/)
  await expect(otherShelf).toHaveAccessibleName(/posição 0 mm$/)
})

test('fecha os espaços ao remover e transferir produtos e preserva histórico e gravação', async ({
  page,
}) => {
  await page.setViewportSize({ width: 1440, height: 900 })
  await page.goto('/planogramas/novo?loja=horizonte-loja-1')
  await page.getByLabel('Nome do planograma').fill('Fechamento de espaços')
  await page.getByLabel('Categoria do planograma').selectOption('Refrigerantes')
  await page.getByRole('button', { name: 'Criar rascunho' }).click()

  const stage = page.getByRole('region', { name: 'Vista frontal' })
  const catalog = page.getByRole('region', { name: 'Produtos' })
  const destination = catalog.getByLabel('Prateleira de destino')
  const properties = page.getByRole('button', { name: 'Propriedades', exact: true })
  const close = page.getByRole('button', { name: 'Fechar propriedades' })
  const apply = page.getByRole('button', { name: 'Aplicar alterações' })
  const facings = page.getByRole('spinbutton', { name: 'Frentes', exact: true })
  const undo = page.getByRole('button', { name: 'Desfazer', exact: true })
  const redo = page.getByRole('button', { name: 'Refazer', exact: true })
  const product = (name: string, shelf: number) =>
    stage.getByRole('button', {
      name: new RegExp(`^${name}, Módulo 1, Prateleira ${shelf}, posição`),
    })
  const first = product('Cola original 350 ml', 1)
  const middle = product('Cola original 1,5 L', 1)
  const right = product('Cola original 2 L', 1)
  const last = product('Guaraná 350 ml', 1)
  const target = product('Guaraná 1,5 L', 2)
  async function edit(item: Locator) {
    if (await close.isVisible()) await close.click()
    await item.click()
    await properties.click()
  }

  for (const name of ['Cola original 350 ml', 'Cola original 1,5 L']) {
    await catalog.getByRole('button', { name: `Adicionar ${name}`, exact: true }).click()
  }
  await edit(middle)
  await facings.fill('2')
  await apply.click()
  await close.click()
  for (const name of ['Cola original 2 L', 'Guaraná 350 ml']) {
    await catalog.getByRole('button', { name: `Adicionar ${name}`, exact: true }).click()
  }
  await destination.selectOption({ label: 'Módulo 1 · Prateleira 2 (600 mm)' })
  await catalog.getByRole('button', { name: 'Adicionar Guaraná 1,5 L', exact: true }).click()
  await expect(right).toHaveAccessibleName(/posição 218 mm$/)
  await expect(last).toHaveAccessibleName(/posição 320 mm$/)

  await edit(target)
  await facings.fill('16')
  await apply.click()
  await edit(middle)
  await page
    .getByLabel('Prateleira da exposição')
    .selectOption({ label: 'Módulo 1 · Prateleira 2 (600 mm)' })
  await apply.click()
  await expect(page.getByRole('alert')).toContainText('não cabe no espaço livre')
  await expect(middle).toHaveAccessibleName(/posição 58 mm$/)
  await expect(right).toHaveAccessibleName(/posição 218 mm$/)
  await expect(last).toHaveAccessibleName(/posição 320 mm$/)
  await edit(target)
  await facings.fill('1')
  await apply.click()

  await edit(middle)
  await page.getByRole('button', { name: 'Remover exposição' }).click()
  await expect(middle).toHaveCount(0)
  await expect(first).toHaveAccessibleName(/posição 0 mm$/)
  await expect(right).toHaveAccessibleName(/posição 58 mm$/)
  await expect(last).toHaveAccessibleName(/posição 160 mm$/)
  await expect(target).toHaveAccessibleName(/posição 0 mm$/)
  await undo.click()
  await expect(middle).toHaveAccessibleName(/posição 58 mm$/)
  await expect(right).toHaveAccessibleName(/posição 218 mm$/)
  await redo.click()
  await expect(last).toHaveAccessibleName(/posição 160 mm$/)
  await undo.click()
  await close.click()

  await page.getByRole('button', { name: 'Tela cheia', exact: true }).click()
  const secondShelf = stage.getByRole('button', { name: 'Módulo 1, Prateleira 2', exact: true })
  await dragBetween(page, middle, secondShelf)
  const moved = product('Cola original 1,5 L', 2)
  await expect(moved).toHaveAccessibleName(/posição 80 mm$/)
  await expect(right).toHaveAccessibleName(/posição 58 mm$/)
  await expect(last).toHaveAccessibleName(/posição 160 mm$/)
  await undo.click()
  await expect(middle).toHaveAccessibleName(/posição 58 mm$/)
  await expect(right).toHaveAccessibleName(/posição 218 mm$/)
  await redo.click()
  await expect(moved).toHaveAccessibleName(/posição 80 mm$/)
  await expect(last).toHaveAccessibleName(/posição 160 mm$/)
  await right.press('Delete')
  await expect(last).toHaveAccessibleName(/posição 58 mm$/)
  await undo.click()
  await expect(right).toHaveAccessibleName(/posição 58 mm$/)
  await expect(last).toHaveAccessibleName(/posição 160 mm$/)
  await redo.click()
  await expect(right).toHaveCount(0)
  await expect(last).toHaveAccessibleName(/posição 58 mm$/)

  await edit(first)
  await page
    .getByLabel('Prateleira da exposição')
    .selectOption({ label: 'Módulo 1 · Prateleira 3 (900 mm)' })
  await apply.click()
  const transferred = product('Cola original 350 ml', 3)
  await expect(transferred).toHaveAccessibleName(/posição 0 mm$/)
  await expect(last).toHaveAccessibleName(/posição 0 mm$/)
  await expect(target).toHaveAccessibleName(/posição 0 mm$/)
  await expect(moved).toHaveAccessibleName(/posição 80 mm$/)
  await close.click()
  await page.setViewportSize({ width: 390, height: 844 })
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBe(390)
  await page.getByRole('button', { name: 'Salvar rascunho' }).click()
  await expect(page.getByText('Rascunho salvo com sucesso.')).toBeVisible()
  await page.getByRole('button', { name: 'Sair da tela cheia' }).click()
  await page.getByRole('main').getByRole('link', { name: 'Planogramas', exact: true }).click()
  await page.getByRole('link', { name: 'Fechamento de espaços', exact: true }).click()
  await page.getByRole('link', { name: 'Editar planograma' }).click()
  await expect(last).toHaveAccessibleName(/posição 0 mm$/)
  await expect(transferred).toHaveAccessibleName(/posição 0 mm$/)
  await expect(moved).toHaveAccessibleName(/posição 80 mm$/)
})

test('arrasta produtos do catálogo para a prateleira escolhida e salva a disposição', async ({
  page,
}) => {
  await page.goto('/planogramas/novo?loja=horizonte-loja-1')
  await page.getByLabel('Nome do planograma').fill('Arraste do catálogo')
  await page.getByLabel('Categoria do planograma').selectOption('Refrigerantes')
  await page.getByRole('button', { name: 'Criar rascunho' }).click()
  const catalog = page.getByRole('region', { name: 'Produtos' })
  const stage = page.getByRole('region', { name: 'Vista frontal' })
  const cola = catalog.getByText('Cola original 350 ml', { exact: true })
  const guarana = catalog.getByText('Guaraná 350 ml', { exact: true })
  const shelf = (number: number) =>
    stage.getByRole('button', { name: `Módulo 1, Prateleira ${number}`, exact: true })
  const first = stage.getByRole('button', {
    name: /Cola original 350 ml, Módulo 1, Prateleira 3, posição/,
  })
  const second = stage.getByRole('button', {
    name: /Guaraná 350 ml, Módulo 1, Prateleira 4, posição/,
  })

  await dragBetween(page, cola, shelf(3))
  await expect(first).toHaveAccessibleName(/posição 0 mm$/)

  async function dragPastEdge(edge: 'left' | 'right') {
    await first.scrollIntoViewIfNeeded()
    const source = (await first.boundingBox())!
    const target = (await shelf(3).boundingBox())!
    const x = edge === 'left' ? target.x - 14 : target.x + target.width + 14
    const y = source.y + source.height / 2
    await page.mouse.move(source.x + source.width / 2, y)
    await page.mouse.down()
    await page.mouse.move(x, y, { steps: 8 })
    await page.mouse.up()
  }

  await dragPastEdge('right')
  await expect(first).toHaveAccessibleName(/posição 1242 mm$/)
  await page.getByRole('button', { name: 'Propriedades', exact: true }).click()
  const facings = page.getByRole('spinbutton', { name: 'Frentes', exact: true })
  const apply = page.getByRole('button', { name: 'Aplicar alterações' })
  await facings.fill('2')
  await apply.click()
  await expect(first).toHaveAccessibleName(/posição 1184 mm$/)
  await facings.fill('23')
  await apply.click()
  await expect(page.getByRole('alert')).toContainText('ultrapassa a largura da prateleira')
  await expect(first).toHaveAccessibleName(/posição 1184 mm$/)
  await page.getByRole('button', { name: 'Fechar propriedades' }).click()
  await dragPastEdge('left')
  await expect(first).toHaveAccessibleName(/posição 0 mm$/)
  await dragBetween(page, first, shelf(2))
  const transferred = stage.getByRole('button', {
    name: /Cola original 350 ml, Módulo 1, Prateleira 2, posição 0 mm$/,
  })
  await expect(transferred).toBeVisible()
  await dragBetween(page, transferred, shelf(3))
  await expect(first).toHaveAccessibleName(/posição 0 mm$/)
  await expect(catalog.getByLabel('Prateleira de destino').locator('option:checked')).toContainText(
    'Prateleira 3',
  )
  await page.getByRole('button', { name: 'Tela cheia', exact: true }).click()
  await expect(page.getByRole('banner')).toBeHidden()
  await page.getByRole('combobox', { name: 'Zoom do planograma' }).selectOption('125')
  await dragBetween(page, guarana, shelf(4))
  await expect(second).toHaveAccessibleName(/posição 0 mm$/)
  await dragBetween(page, guarana, shelf(4))
  await expect(second.last()).toHaveAccessibleName(/posição 58 mm$/)
  await page.getByRole('button', { name: 'Desfazer', exact: true }).click()
  await expect(second).toHaveCount(1)
  await page.getByRole('button', { name: 'Refazer', exact: true }).click()
  await expect(second).toHaveCount(2)
  await page.getByRole('button', { name: 'Salvar rascunho' }).click()
  await expect(page.getByText('Rascunho salvo com sucesso.')).toBeVisible()
  await page.getByRole('button', { name: 'Sair da tela cheia' }).click()
  await page.getByRole('main').getByRole('link', { name: 'Planogramas', exact: true }).click()
  await page.getByRole('link', { name: 'Arraste do catálogo', exact: true }).click()
  await page.getByRole('link', { name: 'Editar planograma' }).click()
  await expect(first).toBeVisible()
  await expect(second).toHaveCount(2)

  await page.setViewportSize({ width: 390, height: 844 })
  await page.getByRole('button', { name: 'Tela cheia', exact: true }).click()
  await page.getByRole('button', { name: 'Produtos', exact: true }).click()
  await cola.scrollIntoViewIfNeeded()
  const source = (await cola.boundingBox())!
  await page.mouse.move(source.x + source.width / 2, source.y + source.height / 2)
  await page.mouse.down()
  await page.mouse.move(180, 14, { steps: 8 })
  await expect(shelf(5)).toBeInViewport({ ratio: 0.9 })
  await expect.poll(async () => (await shelf(5).boundingBox())?.y ?? 0).toBeGreaterThan(65)
  const target = (await shelf(5).boundingBox())!
  await page.mouse.move(target.x + target.width / 2, target.y + target.height / 2, { steps: 8 })
  await page.mouse.up()
  await expect(
    stage.getByRole('button', { name: /Cola original 350 ml, Módulo 1, Prateleira 5/ }),
  ).toBeVisible()
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBe(390)
})

test('arrasta e gerencia gôndolas e exposições no desenho em tela cheia', async ({ page }) => {
  await page.setViewportSize({ width: 1024, height: 844 })
  await page.goto('/planogramas')
  const store = page.getByRole('combobox', { name: 'Loja', exact: true })
  await store.selectOption('horizonte-loja-1')
  const originalName = 'Cafés – Rascunho de demonstração'
  const original = page.getByRole('link', { name: originalName, exact: true })
  await original.click()
  await page.getByRole('link', { name: 'Editar planograma' }).click()
  await expect(page.getByText('5 prateleiras', { exact: true })).toBeVisible()
  await page.getByRole('button', { name: 'Tela cheia', exact: true }).click()
  await expect(page.getByRole('banner')).toBeHidden()
  await expect(page.getByRole('heading', { name: 'Produtos' })).toBeVisible()
  const properties = page.getByRole('button', { name: 'Propriedades', exact: true })
  const closeProperties = page.getByRole('button', { name: 'Fechar propriedades' })
  await expect(properties).toHaveAttribute('aria-expanded', 'false')

  const stage = page.getByRole('region', { name: 'Vista frontal' })
  const first = stage.getByRole('button', { name: 'Gôndola Módulo 1', exact: true })
  const second = stage.getByRole('button', { name: 'Gôndola Módulo 2', exact: true })
  await first.click()
  await properties.click()
  await expect(page.getByLabel('Largura do módulo (mm)')).toHaveValue('1300')
  await page.getByRole('button', { name: 'Duplicar gôndola' }).click()
  await expect(second).toBeVisible()
  await expect(page.getByLabel('Largura do módulo (mm)')).toHaveValue('1300')
  await expect(page.getByText('1 exposição', { exact: true })).toBeVisible()
  await expect(page.getByText('10 prateleiras', { exact: true })).toBeVisible()
  await closeProperties.click()
  await dragBetween(page, second, first)
  await expect(stage.getByRole('button', { name: /^Gôndola/ }).first()).toHaveAccessibleName(
    'Gôndola Módulo 2',
  )

  const productOn = (module: number, shelf: number) =>
    stage.getByRole('button', {
      name: new RegExp(`, Módulo ${module}, Prateleira ${shelf}, posição`),
    })
  const shelfIn = (module: number, shelf: number) =>
    stage.getByRole('button', {
      name: `Módulo ${module}, Prateleira ${shelf}`,
      exact: true,
    })
  await dragBetween(page, productOn(1, 1), shelfIn(2, 2))
  await expect(productOn(2, 2)).toBeVisible()
  await expect(productOn(1, 1)).toHaveCount(0)
  await productOn(2, 2).press('Control+c')
  await expect(page.getByText('1 exposição copiada.')).toBeVisible()
  await productOn(2, 2).press('Control+v')
  await expect(productOn(2, 2)).toHaveCount(2)

  await shelfIn(2, 2).click({ position: { x: 90, y: 10 } })
  await page.keyboard.press('Control+c')
  await expect(page.getByText('2 exposições copiadas.')).toBeVisible()
  const destination = shelfIn(2, 3)
  await destination.click()
  await page.keyboard.press('Control+v')
  await expect(productOn(2, 3)).toHaveCount(2)
  const leftPositions = (products: Locator) =>
    products.evaluateAll((nodes) =>
      nodes.map((node) => node.getAttribute('aria-label')?.split('posição ')[1]),
    )
  expect(await leftPositions(productOn(2, 3))).toEqual(await leftPositions(productOn(2, 2)))
  await page.keyboard.press('Control+v')
  await expect(stage.getByRole('alert')).toContainText('se sobrepõe')
  await expect(productOn(2, 3)).toHaveCount(2)
  await destination.press('Shift+ArrowUp')
  await properties.click()
  await expect(page.getByLabel('Altura a partir da base (mm)')).toHaveValue('910')
  await closeProperties.click()
  await destination.press('Delete')
  await page
    .getByRole('dialog', { name: 'Excluir prateleira' })
    .getByRole('button', { name: 'Confirmar exclusão' })
    .click()
  await expect(destination).toHaveCount(0)
  await expect(productOn(2, 3)).toHaveCount(0)
  await page.getByRole('button', { name: 'Desfazer' }).click()
  await expect(productOn(2, 3)).toHaveCount(2)
  await page.getByRole('button', { name: 'Refazer' }).click()
  await productOn(2, 2).last().press('Delete')
  await expect(page.getByText('1 exposição', { exact: true })).toBeVisible()

  await first.click()
  await properties.click()
  await page.getByRole('button', { name: 'Excluir gôndola' }).click()
  await expect(first).toHaveCount(0)
  await stage.getByRole('button', { name: 'Adicionar gôndola' }).click()
  const added = stage.getByRole('button', { name: 'Gôndola Módulo 3', exact: true })
  await expect(added).toBeVisible()
  await page.getByRole('button', { name: 'Adicionar prateleira' }).click()
  await expect(shelfIn(3, 6)).toBeVisible()
  await expect(page.getByText('1 exposição', { exact: true })).toBeVisible()

  const save = page.getByRole('button', { name: 'Salvar rascunho' })
  await save.click()
  await expect(page.getByText('Rascunho salvo com sucesso.')).toBeVisible()
  await page.getByRole('button', { name: 'Sair da tela cheia' }).click()
  await expect(page.getByRole('banner')).toBeVisible()
  await page.setViewportSize({ width: 390, height: 844 })
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBe(390)

  await page.getByRole('main').getByRole('link', { name: 'Planogramas', exact: true }).click()
  await original.click()
  await page.getByRole('button', { name: 'Duplicar planograma' }).click()
  const copyDialog = page.getByRole('dialog', { name: 'Duplicar planograma' })
  await copyDialog.getByLabel('Nome da cópia').fill('Cafés no corredor')
  await copyDialog.getByRole('button', { name: 'Duplicar e abrir editor' }).click()
  await expect(page.getByRole('heading', { name: 'Cafés no corredor' })).toBeVisible()
  await expect(page.getByText('1 exposição', { exact: true })).toBeVisible()
  await page.getByRole('main').getByRole('link', { name: 'Planogramas', exact: true }).click()
  const copy = page.getByRole('link', { name: 'Cafés no corredor', exact: true })
  await copy.click()
  await page.getByRole('button', { name: 'Excluir planograma' }).click()
  const deletion = page.getByRole('dialog', { name: 'Excluir planograma' })
  await deletion.getByRole('button', { name: 'Cancelar' }).click()
  await expect(page.getByRole('heading', { name: 'Cafés no corredor' })).toBeVisible()
  await page.getByRole('button', { name: 'Excluir planograma' }).click()
  await deletion.getByRole('button', { name: 'Confirmar exclusão' }).click()
  await expect(page.getByText('Planograma excluído.', { exact: true })).toBeVisible()
  await expect(store).toHaveValue('horizonte-loja-1')
  await expect(original).toBeVisible()
  await expect(copy).toHaveCount(0)
})

test('recupera os mocks após reiniciar o worker e preserva o projeto da aba', async ({ page }) => {
  test.skip(realApi, 'Testa a reconexão do service worker do MSW, que não existe contra a API real.')
  await page.goto('/projetos/novo')
  await page.getByLabel('Nome do projeto').fill('Projeto para retomar')
  await page.getByRole('combobox', { name: 'Categoria' }).selectOption('Refrigerantes')
  await page.getByRole('checkbox', { name: 'Mariana Costa', exact: true }).check()
  await page.getByRole('checkbox', { name: 'Horizonte Paulista', exact: true }).check()
  await page.getByRole('button', { name: 'Salvar projeto' }).click()
  await expect(page.getByRole('heading', { name: 'Projeto para retomar' })).toBeVisible()

  const browser = await page.context().newCDPSession(page)
  await browser.send('ServiceWorker.enable')
  // Probe the disconnected worker without a query that Strict Mode can cancel on navigation.
  await expect
    .poll(async () => {
      await browser.send('ServiceWorker.stopAllWorkers')
      return page.evaluate(async () => {
        const response = await fetch('/api/projects', { headers: { Accept: 'application/json' } })
        return {
          status: response.status,
          json: Boolean(response.headers.get('content-type')?.includes('json')),
        }
      })
    })
    .toEqual({ status: 404, json: false })
  await browser.detach()
  const isProjects = (url: string) => new URL(url).pathname === '/api/projects'
  const reconnected = page.waitForResponse(
    (response) => isProjects(response.url()) && response.ok() && response.fromServiceWorker(),
  )
  await page.getByRole('main').getByRole('link', { name: 'Projetos', exact: true }).click()
  await reconnected

  await page.getByRole('link', { name: 'Projeto para retomar' }).click()
  await page.getByRole('link', { name: 'Novo planograma' }).click()
  await page.getByLabel('Nome do planograma').fill('Rascunho após reconectar')
  await expect(page.getByRole('combobox', { name: 'Categoria do planograma' })).toHaveValue(
    'Refrigerantes',
  )
  await page.getByRole('button', { name: 'Criar rascunho' }).click()
  await expect(page.getByRole('heading', { name: 'Rascunho após reconectar' })).toBeVisible()
})

test('cadastra projeto, edita e duplica o cadastro no celular', async ({ page }) => {
  await page.setViewportSize({ width: 390, height: 844 })
  await page.goto('/projetos')
  await page.getByRole('link', { name: 'Novo projeto' }).click()
  await page.getByLabel('Nome do projeto').fill('Plano promocional de verão')
  await page.getByRole('combobox', { name: 'Categoria' }).selectOption('Refrigerantes')
  await page.getByRole('checkbox', { name: 'Mariana Costa', exact: true }).check()
  await page.getByRole('checkbox', { name: 'Horizonte Paulista', exact: true }).check()
  await page.getByLabel('Data de início').fill('2026-12-16')
  await page.getByLabel('Prazo').fill('2026-12-31')
  await page.getByRole('button', { name: 'Salvar projeto' }).click()
  await expect(page.getByRole('heading', { name: 'Plano promocional de verão' })).toBeVisible()
  await expect(page.getByText('31/12/2026')).toBeVisible()
  await page.getByRole('link', { name: 'Editar projeto' }).click()
  await page.getByRole('combobox', { name: 'Status do projeto' }).selectOption('archived')
  await page.getByRole('button', { name: 'Salvar projeto' }).click()
  await expect(page.getByText('Arquivado', { exact: true })).toBeVisible()
  await expect(page.getByRole('link', { name: 'Novo planograma' })).toHaveCount(0)
  await page.getByRole('link', { name: 'Duplicar projeto' }).click()
  await expect(page.getByLabel('Nome do projeto')).toHaveValue(
    'Cópia de Plano promocional de verão',
  )
  await page.getByRole('button', { name: 'Salvar projeto' }).click()
  await expect(
    page.getByRole('heading', { name: 'Cópia de Plano promocional de verão' }),
  ).toBeVisible()
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBe(390)
})

test('lista por loja, duplica uma referência e salva exposições com histórico', async ({
  page,
}) => {
  await page.goto('/planogramas')
  const store = page.getByRole('combobox', { name: 'Loja', exact: true })
  await expect(page.getByRole('link', { name: 'Novo planograma' })).toHaveCount(0)
  await store.selectOption('horizonte-loja-2')
  await expect(
    page.getByRole('link', { name: 'Refrigerantes – Modelo de referência', exact: true }),
  ).toBeVisible()
  await store.selectOption('horizonte-loja-1')
  await expect(
    page.getByRole('link', { name: 'Refrigerantes – Modelo de referência', exact: true }),
  ).toHaveCount(0)
  await page.getByRole('link', { name: 'Novo planograma' }).click()
  await page.getByLabel('Nome do planograma').fill('Colas na entrada')
  await page
    .getByRole('combobox', { name: 'Categoria do planograma' })
    .selectOption('Refrigerantes')
  await page.getByRole('combobox', { name: 'Loja de referência' }).selectOption('horizonte-loja-2')
  await expect(page.getByRole('combobox', { name: 'Planograma de referência' })).toHaveValue(
    'horizonte-planograma-referencia',
  )
  await page.getByRole('button', { name: 'Criar rascunho' }).click()
  await expect(page.getByRole('heading', { name: 'Colas na entrada' })).toBeVisible()
  await expect(page.getByRole('region', { name: 'Vista frontal' })).toContainText(
    'Estrutura do planograma',
  )
  const add = page.getByRole('button', { name: 'Adicionar Cola original 350 ml', exact: true })
  const placement = page.getByRole('button', {
    name: /Cola original 350 ml, Módulo 1, Prateleira 1/,
  })
  await placement.click()
  await page.getByRole('button', { name: 'Propriedades', exact: true }).click()
  await expect(page.getByText('2 unidades na exposição')).toBeVisible()
  await page.getByRole('spinbutton', { name: 'Frentes', exact: true }).fill('3')
  await page.getByRole('button', { name: 'Aplicar alterações' }).click()
  await expect(page.getByText('3 unidades na exposição')).toBeVisible()
  await page.getByRole('button', { name: 'Desfazer' }).click()
  await expect(page.getByText('2 unidades na exposição')).toBeVisible()
  await page.getByRole('button', { name: 'Refazer' }).click()
  await expect(page.getByText('3 unidades na exposição')).toBeVisible()
  await placement.press('Shift+ArrowRight')
  await expect(page.getByLabel('Posição horizontal (mm)')).toHaveValue('10')
  const packageBox = (await placement.boundingBox())!
  const x = packageBox.x + packageBox.width / 2
  const y = packageBox.y + packageBox.height / 2
  await page.mouse.move(x, y)
  await page.mouse.down()
  await page.mouse.move(x + 25, y, { steps: 4 })
  await page.mouse.up()
  expect(Number(await page.getByLabel('Posição horizontal (mm)').inputValue())).toBeGreaterThan(10)
  await page.getByRole('button', { name: 'Desfazer' }).click()
  await expect(page.getByLabel('Posição horizontal (mm)')).toHaveValue('10')
  await add.click()
  await page.getByLabel('Posição horizontal (mm)').fill('10')
  await page.getByRole('button', { name: 'Aplicar alterações' }).click()
  await expect(page.getByRole('alert')).toContainText('se sobrepõe')
  await page.getByRole('button', { name: 'Remover exposição' }).click()
  await page.getByRole('button', { name: 'Salvar rascunho' }).click()
  await expect(page.getByText('Rascunho salvo com sucesso.')).toBeVisible()
  await page.getByRole('main').getByRole('link', { name: 'Planogramas', exact: true }).click()
  await expect(store).toHaveValue('horizonte-loja-1')
  await page.getByRole('link', { name: 'Colas na entrada', exact: true }).click()
  await page.getByRole('link', { name: 'Editar planograma' }).click()
  await expect(
    page.getByRole('button', { name: /Cola original 350 ml.*posição 10 mm/ }),
  ).toBeVisible()
  await page.setViewportSize({ width: 390, height: 844 })
  await page.getByRole('combobox', { name: 'Zoom do planograma' }).selectOption('150')
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBe(390)
})
