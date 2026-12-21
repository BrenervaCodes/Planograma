import { expect, test } from '@playwright/test'

test('abre as abas essenciais da loja e preserva os endereços anteriores', async ({ page }) => {
  await page.setViewportSize({ width: 390, height: 844 })
  await page.goto('/lojas')
  await expect(page.getByRole('link', { name: 'Modelos de equipamento', exact: true })).toHaveCount(
    0,
  )
  await page.getByRole('link', { name: 'Horizonte Paulista', exact: true }).click()
  await expect(page.getByRole('heading', { name: 'Horizonte Paulista' })).toBeVisible()
  await expect(page.getByRole('heading', { name: 'Dados da loja' })).toBeVisible()
  const tabs = page.getByRole('navigation', { name: 'Seções da loja' })
  for (const [tab, label] of [
    ['Equipamentos', 'Equipamentos da loja'],
    ['Planogramas', 'Planogramas da loja'],
  ]) {
    await tabs.getByRole('link', { name: tab, exact: true }).click()
    await expect(page.getByRole('region', { name: label }).getByRole('table')).toBeVisible()
    await expect(
      page.getByRole('link', { name: 'Modelos de equipamento', exact: true }),
    ).toHaveCount(0)
  }
  await expect(tabs.getByRole('link')).toHaveCount(3)
  for (const [tab, label] of [
    ['sortimento', 'Sortimento da loja'],
    ['publicacoes', 'Histórico de publicações da loja'],
    ['execucoes', 'Execuções da loja'],
  ]) {
    await page.goto(`/lojas/horizonte-loja-1?aba=${tab}`)
    await expect(page.getByRole('region', { name: label }).getByRole('table')).toBeVisible()
  }
  await page.goto('/lojas/horizonte-loja-1?aba=indicadores')
  await expect(page.getByRole('heading', { name: 'Indicadores da loja' })).toBeVisible()
  await expect(page.getByText('Taxa de conclusão')).toBeVisible()
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBe(390)
})

test('cria cluster inter-regional, altera vínculos e consulta a composição na loja', async ({
  page,
}) => {
  await page.goto('/clusters')
  await page.getByRole('link', { name: 'Novo cluster' }).click()
  await page.getByLabel('Nome do cluster').fill('Lojas de expansão')
  await page.getByLabel('Critério de agrupamento').selectOption('region')
  await page.getByLabel('Descrição').fill('Capital e Interior')
  await page.getByRole('checkbox', { name: /Horizonte Paulista/ }).check()
  await page.getByLabel('Buscar lojas para vincular').fill('cambui')
  await page.getByRole('checkbox', { name: /Horizonte Cambuí/ }).check()
  await page.getByRole('button', { name: 'Salvar cluster' }).click()
  await expect(page.getByRole('heading', { name: 'Lojas de expansão' })).toBeVisible()
  const members = page.getByRole('region', { name: 'Lojas participantes' })
  await expect(members.getByRole('link', { name: 'Horizonte Paulista' })).toBeVisible()
  await expect(members.getByRole('link', { name: 'Horizonte Cambuí' })).toBeVisible()
  await expect(
    page.getByRole('heading', { name: 'Planogramas das lojas do cluster' }),
  ).toBeVisible()
  await page.getByRole('link', { name: 'Editar cluster' }).click()
  await page.getByLabel('Nome do cluster').fill('Expansão paulista')
  await page.getByRole('checkbox', { name: /Horizonte Cambuí/ }).uncheck()
  await page.getByRole('checkbox', { name: /Horizonte Pinheiros/ }).check()
  await page.getByRole('button', { name: 'Salvar cluster' }).click()
  await expect(page.getByRole('heading', { name: 'Expansão paulista' })).toBeVisible()
  await expect(members.getByRole('link', { name: 'Horizonte Cambuí' })).toHaveCount(0)
  await members.getByRole('link', { name: 'Horizonte Pinheiros' }).click()
  await expect(page.getByRole('heading', { name: 'Horizonte Pinheiros' })).toBeVisible()
  await expect(page.getByRole('link', { name: 'Expansão paulista' })).toBeVisible()
})

test('compara as lojas selecionadas na lista', async ({ page }) => {
  await page.goto('/lojas')
  await page.getByRole('checkbox', { name: 'Selecionar Horizonte Paulista', exact: true }).check()
  await page.getByRole('checkbox', { name: 'Selecionar Horizonte Cambuí', exact: true }).check()
  await page.getByRole('link', { name: 'Comparar lojas' }).click()
  const comparison = page.getByRole('region', { name: 'Comparação de lojas' })
  await expect(comparison.getByRole('link', { name: 'Horizonte Paulista' })).toBeVisible()
  await expect(comparison.getByRole('link', { name: 'Horizonte Cambuí' })).toBeVisible()
})

test('cadastra produto e preserva o cadastro anterior de equipamento por endereço direto', async ({
  page,
}) => {
  await page.goto('/produtos')
  await page.getByRole('link', { name: 'Novo produto' }).click()
  await page.getByLabel('Nome do produto').fill('Café da colheita 250 g')
  await page.getByLabel('SKU').fill('000007')
  await page.getByRole('combobox', { name: 'Categoria', exact: true }).selectOption('Cafés')
  await page.getByLabel('Marca').fill('Colheita')
  await page.getByLabel('Fornecedor').fill('Cooperativa Sul')
  await page.getByLabel('Informar dimensões da embalagem').check()
  for (const [label, dimension] of [
    ['Largura (mm)', '82'],
    ['Altura (mm)', '175'],
    ['Profundidade (mm)', '52'],
  ])
    await page.getByLabel(label).fill(dimension)
  await page.getByRole('button', { name: 'Salvar produto' }).click()
  await expect(page.getByRole('heading', { name: 'Café da colheita 250 g' })).toBeVisible()
  await expect(page.getByText('82 × 175 × 52 mm')).toBeVisible()

  await page
    .getByRole('navigation', { name: 'Principal' })
    .getByRole('link', { name: 'Lojas', exact: true })
    .click()
  await expect(page.getByRole('link', { name: 'Modelos de equipamento', exact: true })).toHaveCount(
    0,
  )
  await page.goto('/equipamentos/novo')
  await page.getByLabel('Nome do equipamento').fill('Expositor modular')
  await page.getByLabel('Código do equipamento').fill('EQ-TESTE')
  for (const [label, dimension] of [
    ['Largura (mm)', '900'],
    ['Altura (mm)', '1800'],
    ['Profundidade (mm)', '420'],
  ])
    await page.getByLabel(label).fill(dimension)
  await page.getByRole('button', { name: 'Salvar equipamento' }).click()
  await expect(page.getByRole('heading', { name: 'Expositor modular' })).toBeVisible()
})
