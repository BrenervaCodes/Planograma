import { expect, test } from '@playwright/test'

test('usa no editor a categoria e o produto carregados pelo CSV', async ({ page }) => {
  await page.goto('/importacoes/nova')
  await page.getByLabel('Arquivo CSV').setInputFiles({
    name: 'petiscos.csv',
    mimeType: 'text/csv',
    buffer: Buffer.from(
      'SKU;Nome;Categoria;Marca;Fornecedor;Largura;Altura;Profundidade\n080123;Petisco crocante;Petiscos especiais;Casa da Serra;Mercantil;90;150;50',
    ),
  })
  await page.getByRole('button', { name: 'Enviar e mapear colunas' }).click()
  await page.getByRole('checkbox', { name: 'Cadastrar categorias novas do CSV' }).check()
  await page.getByRole('button', { name: 'Validar linhas' }).click()
  await page.getByRole('button', { name: 'Importar linhas válidas' }).click()
  await page.getByRole('button', { name: 'Confirmar 1 linha' }).click()
  await expect(page.getByText('Concluída', { exact: true }).first()).toBeVisible()

  await page
    .getByRole('navigation', { name: 'Principal' })
    .getByRole('link', { name: 'Planogramas' })
    .click()
  await page.getByRole('combobox', { name: 'Loja', exact: true }).selectOption('horizonte-loja-1')
  await page.getByRole('link', { name: 'Novo planograma' }).click()
  await page.getByLabel('Nome do planograma').fill('Petiscos no corredor')
  await page
    .getByRole('combobox', { name: 'Categoria do planograma' })
    .selectOption('Petiscos especiais')
  await page.getByRole('button', { name: 'Criar rascunho' }).click()
  await page.getByRole('button', { name: 'Adicionar Petisco crocante' }).click()
  await expect(
    page
      .getByRole('region', { name: 'Vista frontal' })
      .getByRole('button', { name: /Petisco crocante/ }),
  ).toBeVisible()
  await page.getByRole('button', { name: 'Salvar rascunho' }).click()
  await expect(page.getByText('Rascunho salvo com sucesso.')).toBeVisible()
})

test('mapeia um CSV, filtra erros e acompanha a importação no histórico e no catálogo', async ({
  page,
}) => {
  await page.goto('/importacoes')
  await page.getByRole('link', { name: 'Nova importação' }).click()
  await page.getByLabel('Arquivo CSV').setInputFiles({
    name: 'produtos.csv',
    mimeType: 'text/csv',
    buffer: Buffer.from(
      'SKU;Nome;Departamento;Marca;Fornecedor\n000079;Café especial da colheita;Cafés;Da Serra;Cooperativa\n000080;Produto com problema;Categoria ausente;Da Serra;Cooperativa',
    ),
  })
  await page.getByRole('button', { name: 'Enviar e mapear colunas' }).click()
  await expect(page.getByRole('heading', { name: 'Prévia do CSV' })).toBeVisible()
  await expect(page.getByText('000079', { exact: true })).toBeVisible()
  await page.getByRole('button', { name: 'Validar linhas' }).click()
  await expect(page.getByRole('alert')).toContainText('Categoria')
  await page.getByLabel('Mapear Categoria').selectOption({ label: '3. Departamento' })
  await page.getByRole('button', { name: 'Validar linhas' }).click()
  const rows = page.getByRole('region', { name: 'Validação por linha' })
  await expect(rows.getByText('Café especial da colheita')).toBeVisible()
  await rows.getByLabel('Filtrar por status').selectOption('invalid')
  await expect(rows.getByText('Categoria não encontrada na empresa.')).toBeVisible()
  await expect(rows.getByText('Café especial da colheita')).toHaveCount(0)
  await page.getByRole('button', { name: 'Importar linhas válidas' }).click()
  await page
    .getByRole('dialog', { name: 'Confirmar importação' })
    .getByRole('button', { name: 'Confirmar 1 linha' })
    .click()
  await expect(page.getByText('Concluída com erros', { exact: true })).toBeVisible()
  await page.getByRole('link', { name: 'Importações', exact: true }).last().click()
  const history = page.getByRole('region', { name: 'Histórico de importações' })
  await expect(history.getByRole('link', { name: 'produtos.csv' })).toBeVisible()
  await expect(
    history
      .getByRole('row')
      .filter({ hasText: 'produtos.csv' })
      .getByText('Concluída com erros', { exact: true }),
  ).toBeVisible()
  await history.getByRole('link', { name: 'produtos.csv' }).click()
  await expect(
    page
      .getByRole('region', { name: 'Validação por linha' })
      .getByText('Categoria não encontrada na empresa.'),
  ).toBeVisible()
  await page
    .getByRole('navigation', { name: 'Principal' })
    .getByRole('link', { name: 'Importação de produtos', exact: true })
    .click()
  await page.getByRole('link', { name: 'Consultar produtos' }).click()
  await page.getByRole('searchbox').fill('000079')
  await expect(page.getByRole('link', { name: 'Café especial da colheita' })).toBeVisible()
})

test('mostra erro por linha no celular e mantém a execução indisponível', async ({ page }) => {
  await page.setViewportSize({ width: 390, height: 844 })
  await page.goto('/importacoes/nova')
  await page.getByLabel('Arquivo CSV').setInputFiles({
    name: 'invalidos.csv',
    mimeType: 'text/csv',
    buffer: Buffer.from('SKU;Nome;Categoria;Marca;Fornecedor\n000079;Café especial;Cafés;Da Serra'),
  })
  await page.getByRole('button', { name: 'Enviar e mapear colunas' }).click()
  await page.getByRole('button', { name: 'Validar linhas' }).click()
  await expect(page.getByText('A linha tem 4 colunas e o cabeçalho tem 5.')).toBeVisible()
  await expect(page.getByRole('button', { name: 'Importar linhas válidas' })).toHaveCount(0)
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBe(390)
})
