import { expect, test } from '@playwright/test'

test('login abre primeiro e aceita qualquer informação sem transmitir credenciais', async ({
  page,
}, testInfo) => {
  await page.setViewportSize({ width: 1440, height: 900 })
  await page.goto('/planogramas/novo?loja=horizonte-loja-1')
  await expect(page.getByRole('heading', { name: 'Entrar na Gondora' })).toBeVisible()
  await expect(page).toHaveTitle('Gondora | Planogramas para o varejo')
  await expect(page.getByText('Ambiente de demonstração')).toBeVisible()
  await expect(page.getByRole('link', { name: 'Esqueci minha senha' })).toBeVisible()
  await expect(page.getByRole('link', { name: 'Criar cadastro' })).toBeVisible()
  await page.screenshot({ path: testInfo.outputPath('gondora-login-desktop.png'), fullPage: true })
  await page.getByLabel('E-mail', { exact: true }).fill('qualquer informação sem formato de email')
  await page.getByPlaceholder('Sua senha').fill('x')
  await page.getByRole('button', { name: 'Mostrar senha' }).click()
  await expect(page.getByPlaceholder('Sua senha')).toHaveAttribute('type', 'text')
  await page.getByRole('button', { name: 'Ocultar senha' }).click()
  const access = page.waitForRequest(
    (request) =>
      request.method() === 'POST' && new URL(request.url()).pathname.endsWith('/auth/demo-session'),
  )
  await page.getByRole('button', { name: 'Entrar', exact: true }).click()
  expect((await access).postData()).toBeNull()
  await expect(page.getByRole('heading', { name: 'Novo planograma' })).toBeVisible()
  await expect(page.getByRole('link', { name: 'Gondora, início' })).toBeVisible()
  const storage = await page.evaluate(() => [
    ...Object.keys(localStorage),
    ...Object.keys(sessionStorage),
  ])
  expect(storage).toEqual([])
})

test('recuperação e cadastro têm blocos navegáveis sem configurar envio de email', async ({
  page,
}, testInfo) => {
  const requests: { path: string; body: string | null }[] = []
  page.on('request', (request) => {
    if (request.method() === 'POST' && new URL(request.url()).pathname.startsWith('/api/auth/'))
      requests.push({ path: new URL(request.url()).pathname, body: request.postData() })
  })
  await page.goto('/')
  await expect(page.getByRole('heading', { name: 'Entrar na Gondora' })).toBeVisible()
  for (const width of [768, 390, 320]) {
    await page.setViewportSize({ width, height: 844 })
    expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBe(width)
    await expect(page.getByLabel('E-mail', { exact: true })).toBeVisible()
    await page.screenshot({
      path: testInfo.outputPath(`gondora-login-${width}.png`),
      fullPage: true,
    })
  }
  await page.getByRole('link', { name: 'Esqueci minha senha' }).click()
  await expect(page.getByRole('heading', { name: 'Recuperar senha' })).toBeVisible()
  await page.getByLabel('E-mail', { exact: true }).fill('pessoa@example.test')
  await page.getByRole('button', { name: 'Continuar', exact: true }).click()
  await expect(page.getByRole('status')).toContainText('Nenhum e-mail foi enviado')
  expect(requests).toEqual([])
  await page.getByRole('link', { name: 'Voltar ao login' }).click()
  await page.getByRole('link', { name: 'Criar cadastro' }).click()
  await expect(page.getByRole('heading', { name: 'Crie seu acesso' })).toBeVisible()
  await page.setViewportSize({ width: 1440, height: 900 })
  await page.getByLabel('Nome', { exact: true }).fill('Pessoa de demonstração')
  await page.getByLabel('Empresa', { exact: true }).fill('Empresa de demonstração')
  await page.getByLabel('E-mail', { exact: true }).fill('pessoa@example.test')
  await page.getByLabel('Senha', { exact: true }).fill('teste')
  await page.getByLabel('Confirmação de senha', { exact: true }).fill('teste')
  await page.getByRole('button', { name: 'Mostrar confirmação de senha', exact: true }).click()
  await expect(page.getByPlaceholder('Repita sua senha')).toHaveAttribute('type', 'text')
  await expect(page.getByLabel('Senha', { exact: true })).toHaveAttribute('type', 'password')
  await page.getByRole('button', { name: 'Ocultar confirmação de senha', exact: true }).click()
  await expect(page.getByPlaceholder('Repita sua senha')).toHaveAttribute('type', 'password')
  for (const width of [1440, 768, 390, 320]) {
    await page.setViewportSize({ width, height: width === 1440 ? 900 : 844 })
    expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBe(width)
    await page.screenshot({
      path: testInfo.outputPath(`gondora-cadastro-${width}.png`),
      fullPage: true,
    })
  }
  await page.getByRole('button', { name: 'Criar cadastro', exact: true }).click()
  await expect(page).toHaveURL(/\/login$/)
  await expect(page.getByRole('heading', { name: 'Entrar na Gondora' })).toBeVisible()
  await expect(page.getByRole('status')).toContainText(
    'Cadastro demonstrativo concluído com sucesso!',
  )
  await expect(page.getByRole('status')).toBeInViewport()
  await expect(page.getByLabel('E-mail', { exact: true })).toHaveValue('')
  await expect(page.getByLabel('Senha', { exact: true })).toHaveValue('')
  await expect(page.getByLabel('E-mail', { exact: true })).toBeFocused()
  expect(requests).toEqual([])
  expect(await page.evaluate(async () => (await fetch('/api/auth/session')).status)).toBe(401)
  expect(
    await page.evaluate(() => [...Object.keys(localStorage), ...Object.keys(sessionStorage)]),
  ).toEqual([])
  for (const width of [1440, 768, 390, 320]) {
    await page.setViewportSize({ width, height: width === 1440 ? 900 : 844 })
    expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBe(width)
    await page.screenshot({
      path: testInfo.outputPath(`gondora-cadastro-sucesso-${width}.png`),
      fullPage: true,
    })
  }
  await page.reload()
  await expect(page.getByRole('heading', { name: 'Entrar na Gondora' })).toBeVisible()
  await expect(page.getByRole('status')).toHaveCount(0)
  expect(requests).toEqual([])
})

test('entrada vazia, saída e recarga conservam o login como início da demonstração', async ({
  page,
}) => {
  await page.goto('/')
  await expect(page.getByRole('heading', { name: 'Entrar na Gondora' })).toBeVisible()
  await page.getByRole('button', { name: 'Entrar', exact: true }).click()
  await expect(page.getByRole('heading', { name: 'Planogramas', exact: true })).toBeVisible()
  await page.getByRole('button', { name: 'Menu de Mariana Costa' }).click()
  await page.getByRole('button', { name: 'Sair', exact: true }).click()
  await expect(page.getByRole('heading', { name: 'Entrar na Gondora' })).toBeVisible()
  await page.reload()
  await expect(page.getByRole('heading', { name: 'Entrar na Gondora' })).toBeVisible()
})

test('cadastro valida os campos e confirma o sucesso antes de entrar pelo login', async ({
  page,
}, testInfo) => {
  const requests: { path: string; body: string | null }[] = []
  page.on('request', (request) => {
    if (request.method() === 'POST' && new URL(request.url()).pathname.startsWith('/api/auth/'))
      requests.push({ path: new URL(request.url()).pathname, body: request.postData() })
  })
  await page.setViewportSize({ width: 320, height: 844 })
  await page.goto('/cadastro')
  const submit = page.getByRole('button', { name: 'Criar cadastro', exact: true })
  await submit.click()
  await expect(page.getByRole('alert')).toHaveCount(5)
  for (const label of ['Nome', 'Empresa', 'E-mail', 'Senha', 'Confirmação de senha']) {
    const field = page.getByLabel(label, { exact: true })
    await expect(field).toHaveAttribute('aria-invalid', 'true')
    await expect(field).toHaveAttribute('required', '')
  }
  await expect(page.getByLabel('Nome', { exact: true })).toBeFocused()
  expect(requests).toEqual([])
  for (const width of [1440, 390, 320]) {
    await page.setViewportSize({ width, height: width === 1440 ? 900 : 844 })
    expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBe(width)
    await page.screenshot({
      path: testInfo.outputPath(`gondora-cadastro-erros-${width}.png`),
      fullPage: true,
    })
  }
  await page.getByLabel('Nome', { exact: true }).fill('Pessoa de demonstração')
  await page.getByLabel('Empresa', { exact: true }).fill('Empresa de demonstração')
  const email = page.getByLabel('E-mail', { exact: true })
  const password = page.getByLabel('Senha', { exact: true })
  const confirmation = page.getByLabel('Confirmação de senha', { exact: true })
  await email.fill('email-invalido')
  await password.fill('teste')
  await confirmation.fill('outra senha')
  await submit.click()
  await expect(email).toBeFocused()
  await expect(email).toHaveAccessibleDescription('Digite um e-mail válido.')
  await expect(confirmation).toHaveAccessibleDescription('As senhas precisam ser iguais.')
  await expect(page.getByRole('alert')).toHaveCount(2)
  expect(requests).toEqual([])
  await email.fill('pessoa@example.test')
  await confirmation.fill('teste')
  await expect(page.getByRole('alert')).toHaveCount(0)
  await password.fill('nova senha')
  await expect(confirmation).toHaveAccessibleDescription('As senhas precisam ser iguais.')
  await page.getByRole('button', { name: 'Mostrar senha', exact: true }).click()
  await page.getByRole('button', { name: 'Mostrar confirmação de senha', exact: true }).click()
  await expect(password).toHaveValue('nova senha')
  await expect(confirmation).toHaveValue('teste')
  await expect(confirmation).toHaveAttribute('aria-invalid', 'true')
  expect(requests).toEqual([])
  await confirmation.fill('nova senha')
  await expect(page.getByRole('alert')).toHaveCount(0)
  await page.getByRole('button', { name: 'Ocultar senha', exact: true }).click()
  await page.getByRole('button', { name: 'Ocultar confirmação de senha', exact: true }).click()
  await submit.click()
  await expect(page).toHaveURL(/\/login$/)
  await expect(page.getByRole('heading', { name: 'Entrar na Gondora' })).toBeVisible()
  await expect(page.getByRole('status')).toContainText(
    'Cadastro demonstrativo concluído com sucesso!',
  )
  await expect(page.getByRole('status')).toBeInViewport()
  await expect(page.getByLabel('E-mail', { exact: true })).toHaveValue('')
  await expect(page.getByLabel('Senha', { exact: true })).toHaveValue('')
  expect(requests).toEqual([])
  expect(await page.evaluate(async () => (await fetch('/api/auth/session')).status)).toBe(401)
  await page.getByRole('button', { name: 'Entrar', exact: true }).click()
  await expect(page.getByRole('heading', { name: 'Planogramas', exact: true })).toBeVisible()
  expect(requests).toEqual([{ path: '/api/auth/demo-session', body: null }])
  expect(
    await page.evaluate(() => [...Object.keys(localStorage), ...Object.keys(sessionStorage)]),
  ).toEqual([])
})

test('recuperação valida o e-mail e confirma o sucesso sem enviar dados ou criar sessão', async ({
  page,
}, testInfo) => {
  const requests: string[] = []
  page.on('request', (request) => {
    if (!['GET', 'HEAD'].includes(request.method())) requests.push(request.url())
  })
  await page.setViewportSize({ width: 320, height: 844 })
  await page.goto('/autenticacao/esqueci-a-senha')
  await expect(page.getByRole('heading', { name: 'Recuperar senha' })).toBeVisible()
  const email = page.getByLabel('E-mail', { exact: true })
  for (const value of ['', '   ', 'email-invalido']) {
    await email.fill(value)
    await page.getByRole('button', { name: 'Continuar', exact: true }).click()
    await expect(email).toBeFocused()
    await expect(email).toHaveAttribute('required', '')
    await expect(email).toHaveAttribute('aria-invalid', 'true')
    await expect(email).toHaveAccessibleDescription(
      value.trim() ? 'Digite um e-mail válido.' : 'Digite seu e-mail.',
    )
    await expect(page.getByRole('status')).toHaveCount(0)
    expect(requests).toEqual([])
  }
  for (const width of [1440, 768, 390, 320]) {
    await page.setViewportSize({ width, height: width === 1440 ? 900 : 844 })
    expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBe(width)
    await page.screenshot({
      path: testInfo.outputPath(`gondora-recuperacao-erro-${width}.png`),
      fullPage: true,
    })
  }
  await email.fill('pessoa@example.test')
  await expect(page.getByRole('alert')).toHaveCount(0)
  await expect(email).toHaveAttribute('aria-invalid', 'false')
  await email.press('Enter')
  const status = page.getByRole('status')
  await expect(status).toContainText('Solicitação demonstrativa concluída com sucesso!')
  await expect(status).toContainText('Nenhum e-mail foi enviado.')
  await expect(status).toBeFocused()
  await expect(status).toBeInViewport()
  await expect(email).toHaveCount(0)
  expect(requests).toEqual([])
  expect(await page.evaluate(async () => (await fetch('/api/auth/session')).status)).toBe(401)
  expect(
    await page.evaluate(() => [...Object.keys(localStorage), ...Object.keys(sessionStorage)]),
  ).toEqual([])
  for (const width of [1440, 768, 390, 320]) {
    await page.setViewportSize({ width, height: width === 1440 ? 900 : 844 })
    expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBe(width)
    await page.screenshot({
      path: testInfo.outputPath(`gondora-recuperacao-sucesso-${width}.png`),
      fullPage: true,
    })
  }
  await page.getByRole('link', { name: 'Voltar ao login' }).click()
  await expect(page).toHaveURL(/\/login$/)
  await expect(page.getByRole('heading', { name: 'Entrar na Gondora' })).toBeVisible()
  await expect(page.getByRole('status')).toHaveCount(0)
  await expect(page.getByLabel('E-mail', { exact: true })).toHaveValue('')
  await expect(page.getByLabel('Senha', { exact: true })).toHaveValue('')
  expect(requests).toEqual([])
  await page.getByRole('link', { name: 'Esqueci minha senha' }).click()
  await expect(page.getByLabel('E-mail', { exact: true })).toHaveValue('')
  await expect(page.getByRole('status')).toHaveCount(0)
  expect(requests).toEqual([])
})

test('redefine a senha em demonstração e volta ao login com sucesso sem enviar credenciais', async ({
  page,
}, testInfo) => {
  const requests: string[] = []
  page.on('request', (request) => {
    if (!['GET', 'HEAD'].includes(request.method())) requests.push(request.url())
  })
  await page.setViewportSize({ width: 320, height: 844 })
  await page.goto('/autenticacao/esqueci-a-senha')
  await page.getByLabel('E-mail', { exact: true }).fill('pessoa@example.test')
  await page.getByRole('button', { name: 'Continuar', exact: true }).click()
  await page.getByRole('link', { name: 'Testar redefinição', exact: true }).click()
  await expect(page).toHaveURL(/\/autenticacao\/redefinir-senha$/)
  await expect(page.getByRole('heading', { name: 'Redefinir senha' })).toBeVisible()
  const password = page.getByLabel('Nova senha', { exact: true })
  const confirmation = page.getByLabel('Confirmação de senha', { exact: true })
  const submit = page.getByRole('button', { name: 'Redefinir senha', exact: true })
  await submit.click()
  await expect(page.getByRole('alert')).toHaveCount(2)
  await expect(password).toBeFocused()
  await expect(password).toHaveAccessibleDescription('Digite sua nova senha.')
  await expect(confirmation).toHaveAccessibleDescription('Confirme sua nova senha.')
  await expect(password).toHaveAttribute('required', '')
  await expect(confirmation).toHaveAttribute('required', '')
  expect(requests).toEqual([])
  await password.fill('nova senha')
  await confirmation.fill('diferente')
  await submit.click()
  await expect(page.getByRole('alert')).toHaveCount(1)
  await expect(confirmation).toBeFocused()
  await expect(confirmation).toHaveAccessibleDescription('As senhas precisam ser iguais.')
  for (const width of [1440, 768, 390, 320]) {
    await page.setViewportSize({ width, height: width === 1440 ? 900 : 844 })
    expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBe(width)
    await page.screenshot({
      path: testInfo.outputPath(`gondora-redefinicao-${width}.png`),
      fullPage: true,
    })
  }
  await page.getByRole('button', { name: 'Mostrar nova senha', exact: true }).click()
  await expect(password).toHaveAttribute('type', 'text')
  await expect(confirmation).toHaveAttribute('type', 'password')
  await page.getByRole('button', { name: 'Mostrar confirmação de senha', exact: true }).click()
  await expect(confirmation).toHaveAttribute('type', 'text')
  await confirmation.fill('nova senha')
  await expect(page.getByRole('alert')).toHaveCount(0)
  await password.fill('nova senha atualizada')
  await expect(confirmation).toHaveAccessibleDescription('As senhas precisam ser iguais.')
  expect(requests).toEqual([])
  await confirmation.fill('nova senha atualizada')
  await expect(page.getByRole('alert')).toHaveCount(0)
  await page.getByRole('button', { name: 'Ocultar nova senha', exact: true }).click()
  await page.getByRole('button', { name: 'Ocultar confirmação de senha', exact: true }).click()
  await confirmation.press('Enter')
  await expect(page).toHaveURL(/\/login$/)
  await expect(page.getByRole('heading', { name: 'Entrar na Gondora' })).toBeVisible()
  await expect(page.getByRole('status')).toContainText(
    'Redefinição demonstrativa concluída com sucesso!',
  )
  await expect(page.getByRole('status')).toContainText(
    'Nenhuma senha foi alterada, enviada ou salva.',
  )
  await expect(page.getByRole('status')).toBeInViewport()
  await expect(page.getByLabel('E-mail', { exact: true })).toHaveValue('')
  await expect(page.getByLabel('Senha', { exact: true })).toHaveValue('')
  await expect(page.getByLabel('E-mail', { exact: true })).toBeFocused()
  expect(requests).toEqual([])
  expect(await page.evaluate(async () => (await fetch('/api/auth/session')).status)).toBe(401)
  expect(
    await page.evaluate(() => [...Object.keys(localStorage), ...Object.keys(sessionStorage)]),
  ).toEqual([])
  for (const width of [1440, 768, 390, 320]) {
    await page.setViewportSize({ width, height: width === 1440 ? 900 : 844 })
    expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBe(width)
    await page.screenshot({
      path: testInfo.outputPath(`gondora-redefinicao-sucesso-${width}.png`),
      fullPage: true,
    })
  }
  await page.reload()
  await expect(page.getByRole('heading', { name: 'Entrar na Gondora' })).toBeVisible()
  await expect(page.getByRole('status')).toHaveCount(0)
  expect(requests).toEqual([])
  await page.goto('/autenticacao/redefinir-senha')
  await expect(page.getByLabel('Nova senha', { exact: true })).toHaveValue('')
  await expect(page.getByLabel('Confirmação de senha', { exact: true })).toHaveValue('')
  await page.getByRole('link', { name: 'Voltar ao login' }).click()
  await expect(page).toHaveURL(/\/login$/)
  expect(requests).toEqual([])
})
