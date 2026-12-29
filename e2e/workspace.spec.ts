import { expect, realApi, test } from './support'

test('painel abre planograma, filtra período e consulta lojas', async ({ page }) => {
  await page.goto('/visao-geral')
  await expect(page.getByRole('heading', { name: 'Visão geral' })).toBeVisible()
  await expect(page.getByRole('heading', { name: 'Evolução das execuções' })).toBeVisible()
  await page.getByLabel('Período', { exact: true }).selectOption('7')
  await expect(page.getByRole('heading', { name: 'Evolução das execuções' })).toBeVisible()
  await page.getByRole('button', { name: 'Selecionar lojas' }).click()
  await page.getByLabel('Horizonte Paulista', { exact: true }).check()
  await page.getByRole('button', { name: 'Concluir' }).click()
  await expect(page.getByRole('button', { name: 'Selecionar lojas' })).toHaveText('1 loja')
  await page.getByRole('button', { name: 'Limpar todos os filtros' }).click()
  await page.getByRole('link', { name: 'Ver planogramas' }).click()
  await page.getByRole('combobox', { name: 'Loja', exact: true }).selectOption('horizonte-loja-1')
  await page.getByRole('searchbox').fill('refrigerantes')
  await page.getByRole('link', { name: 'Refrigerantes – Linha regular', exact: true }).click()
  await expect(page.getByRole('heading', { name: 'Lojas vinculadas' })).toBeVisible()
})

test('troca de empresa remove os dados anteriores e reavalia permissões', async ({ page }) => {
  await page.goto('/')
  await page.getByRole('combobox', { name: 'Loja', exact: true }).selectOption('horizonte-loja-1')
  await expect(
    page.getByRole('link', { name: 'Refrigerantes – Linha regular', exact: true }).first(),
  ).toBeVisible()
  await page.getByRole('button', { name: 'Empresa ativa: Rede Horizonte' }).click()
  await page.getByRole('button', { name: 'Mercado Aurora' }).click()
  await expect(page.getByRole('heading', { name: 'Planogramas', exact: true })).toBeVisible()
  await expect(page.getByRole('combobox', { name: 'Loja', exact: true })).toHaveValue('')
  await expect(page.getByText('Refrigerantes – Linha regular', { exact: true })).toHaveCount(0)
  await expect(page.getByRole('link', { name: 'Aprovações' })).toHaveCount(0)
  await page.evaluate(() => {
    history.pushState(null, '', '/aprovacoes')
    dispatchEvent(new PopStateEvent('popstate'))
  })
  await expect(page.getByRole('heading', { name: 'Acesso negado' })).toBeVisible()
  await page.getByRole('link', { name: 'Perfis e permissões', exact: true }).click()
  await expect(
    page.getByRole('listitem').filter({ hasText: 'Aprovar ou devolver planogramas' }),
  ).toContainText('Sem acesso')
})

test('cadastro de loja, saída e novo login demonstrativo', async ({ page }) => {
  await page.goto('/lojas')
  await page.getByRole('button', { name: 'Nova loja' }).click()
  for (const [label, value] of [
    ['Código no ERP', 'HZ-TEST'],
    ['Nome da loja', 'Horizonte Teste'],
    ['Bandeira', 'Horizonte'],
    ['Regional', 'Capital'],
    ['Cidade', 'São Paulo'],
    ['UF', 'SP'],
    ['Área de vendas (m²)', '750'],
    ['Responsável', 'Mariana Costa'],
  ]) {
    await page.getByLabel(label, { exact: true }).fill(value)
  }
  await page.getByRole('button', { name: 'Salvar loja', exact: true }).click()
  await expect(page.getByRole('status')).toContainText('Loja salva com sucesso')
  await expect(page.getByRole('cell', { name: 'Horizonte Teste', exact: true })).toBeVisible()
  await page.getByRole('button', { name: 'Menu de Mariana Costa' }).click()
  await page.getByRole('button', { name: 'Sair', exact: true }).click()
  await expect(page.getByRole('heading', { name: 'Entrar na Gondora' })).toBeVisible()
  if (realApi) {
    await page.getByRole('button', { name: 'Preencher acesso de demonstração' }).click()
  } else {
    await page.getByLabel('E-mail', { exact: true }).fill('qualquer informação')
    await page.getByPlaceholder('Sua senha').fill('teste')
  }
  await page.getByRole('button', { name: 'Entrar', exact: true }).click()
  await expect(page.getByRole('heading', { name: 'Planogramas', exact: true })).toBeVisible()
})

test('workspace móvel permite usar navegação e busca pelo teclado', async ({ page }) => {
  await page.setViewportSize({ width: 390, height: 844 })
  await page.goto('/')
  await expect(page.getByRole('heading', { name: 'Planogramas', exact: true })).toBeVisible()
  await page.getByRole('button', { name: 'Abrir navegação' }).click()
  const menu = page.getByRole('navigation', { name: 'Principal' })
  await expect(menu.getByRole('link')).toHaveText([
    'Planogramas',
    'Aprovações',
    'Lojas',
    'Importação de produtos',
    'Perfis e permissões',
  ])
  await page
    .getByRole('navigation', { name: 'Principal' })
    .getByRole('link', { name: 'Aprovações' })
    .click()
  await expect(page.getByRole('heading', { name: 'Aprovações', exact: true })).toBeVisible()
  await page.keyboard.press('Control+k')
  await expect(page.getByRole('dialog', { name: 'Pesquisar páginas' })).toBeVisible()
  await page.getByRole('textbox', { name: 'Digite o nome da página' }).fill('lojas')
  await page.getByRole('dialog').getByRole('link', { name: 'Lojas' }).press('Enter')
  await expect(page.getByRole('heading', { name: 'Lojas', exact: true })).toBeVisible()
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBe(390)
})
