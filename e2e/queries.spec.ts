import { expect, test } from '@playwright/test'

test('configura a consulta de produtos e pagina os resultados filtrados', async ({ page }) => {
  await page.goto('/consultas')
  await expect(page.getByRole('heading', { name: 'Central de consultas' })).toBeVisible()
  await page.getByRole('combobox', { name: 'Categoria', exact: true }).selectOption('Refrigerantes')
  await page.getByRole('button', { name: 'Aplicar filtros' }).click()
  const results = page.getByRole('region', { name: 'Resultados da consulta' })
  await expect(results.getByText('1–10 de 12 registros')).toBeVisible()

  await results.getByRole('button', { name: 'Selecionar colunas' }).click()
  await results.getByRole('checkbox', { name: 'GTIN', exact: true }).check()
  await results.getByRole('checkbox', { name: 'Marca', exact: true }).uncheck()
  await results.getByRole('button', { name: 'Fechar colunas' }).click()
  await expect(results.getByRole('button', { name: 'Ordenar por GTIN', exact: true })).toBeVisible()
  await expect(results.getByRole('button', { name: 'Ordenar por Marca', exact: true })).toHaveCount(
    0,
  )
  await results.getByRole('button', { name: 'Ordenar por Produto', exact: true }).click()
  await results.getByRole('button', { name: 'Ordenar por Produto', exact: true }).click()
  await expect(results.locator('th[aria-sort="descending"]')).toContainText('Produto')
  await results.getByRole('button', { name: 'Próxima página' }).click()
  await expect(results.getByText('11–12 de 12 registros')).toBeVisible()
  await results.getByRole('combobox', { name: 'Linhas por página' }).selectOption('25')
  await expect(results.getByText('1–12 de 12 registros')).toBeVisible()

  const sources = page.getByRole('navigation', { name: 'Fontes da consulta' })
  await sources.getByRole('link', { name: 'Sortimento' }).click()
  await expect(results.getByRole('button', { name: 'Ordenar por Estoque' })).toBeVisible()
  await sources.getByRole('link', { name: 'Produtos' }).click()
  await expect(results.getByRole('button', { name: 'Ordenar por GTIN', exact: true })).toBeVisible()
  await expect(results.getByText('1–12 de 12 registros')).toBeVisible()
})

test('consulta sortimento por loja, disponibilidade e preço no celular', async ({ page }) => {
  await page.setViewportSize({ width: 390, height: 844 })
  await page.goto('/consultas?fonte=sortimento')
  await page.getByRole('button', { name: 'Selecionar lojas da consulta' }).click()
  await page.getByRole('checkbox', { name: /Horizonte Paulista/ }).check()
  await page.getByRole('button', { name: 'Fechar seleção' }).click()
  await page.getByRole('combobox', { name: 'Disponibilidade' }).selectOption('in_stock')
  await page.getByLabel('Preço mínimo (R$)').fill('10')
  await page.getByLabel('Preço máximo (R$)').fill('35')
  await page.getByRole('button', { name: 'Aplicar filtros' }).click()

  const results = page.getByRole('region', { name: 'Resultados da consulta' })
  await expect(
    results.getByRole('link', { name: 'Horizonte Paulista', exact: true }).first(),
  ).toBeVisible()
  await expect
    .poll(async () => [
      ...new Set(await results.locator('tbody tr td:first-child').allTextContents()),
    ])
    .toEqual(['Horizonte Paulista'])
  await results.getByRole('combobox', { name: 'Ordenar por', exact: true }).selectOption('price')
  await results.getByRole('combobox', { name: 'Direção', exact: true }).selectOption('desc')
  await expect(results.locator('th[aria-sort="descending"]')).toContainText('Preço')
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBe(390)
})
