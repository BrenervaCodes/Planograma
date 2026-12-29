import { render, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { MemoryRouter, Route, Routes } from 'react-router-dom'
import { afterAll, afterEach, beforeAll, beforeEach, describe, expect, it } from 'vitest'
import { setupServer } from 'msw/node'
import { http, HttpResponse } from 'msw'
import { acceptSession } from '../app/providers/session'
import { AuthFlowPage, LoginPage, RegisterPage } from '../features/auth/AuthPage'
import { handlers, resetDemo } from '../mocks/handlers'
import { authApi } from '../services/api/auth'
import { useWorkspace } from '../stores/workspace'

const server = setupServer(...handlers)

beforeAll(() => server.listen({ onUnhandledRequest: 'error' }))
beforeEach(() => {
  resetDemo(false)
  acceptSession(null)
})
afterAll(() => server.close())
afterEach(() => server.resetHandlers())

function renderAccess(path = '/login') {
  render(
    <MemoryRouter initialEntries={[path]}>
      <Routes>
        <Route path="/login" element={<LoginPage />} />
        <Route path="/cadastro" element={<RegisterPage />} />
        <Route path="/autenticacao/:flow" element={<AuthFlowPage />} />
        <Route path="/" element={<h1>Workspace conectado</h1>} />
      </Routes>
    </MemoryRouter>,
  )
  return userEvent.setup()
}

describe('entrada demonstrativa da Gondora', () => {
  it('aceita qualquer texto sem enviar e-mail ou senha', async () => {
    const bodies: Promise<string>[] = []
    const inspect = ({ request }: { request: Request }) => {
      if (request.method === 'POST' && new URL(request.url).pathname.endsWith('/auth/demo-session'))
        bodies.push(request.clone().text())
    }
    server.events.on('request:start', inspect)
    try {
      const user = renderAccess()
      await user.type(screen.getByLabelText('E-mail'), 'qualquer informação')
      await user.type(screen.getByPlaceholderText('Sua senha'), 'x')
      await user.click(screen.getByRole('button', { name: 'Mostrar senha' }))
      expect(screen.getByPlaceholderText('Sua senha')).toHaveAttribute('type', 'text')
      await user.click(screen.getByRole('button', { name: /^Entrar$/ }))
      expect(await screen.findByRole('heading', { name: 'Workspace conectado' })).toBeVisible()
      expect(await Promise.all(bodies)).toEqual([''])
      expect(useWorkspace.getState().session?.user.name).toBe('Mariana Costa')
    } finally {
      server.events.removeListener('request:start', inspect)
    }
  })

  it('permite entrar com os blocos vazios durante a demonstração', async () => {
    const user = renderAccess()
    await user.click(screen.getByRole('button', { name: /^Entrar$/ }))
    expect(await screen.findByRole('heading', { name: 'Workspace conectado' })).toBeVisible()
  })

  it('mantém o login aberto quando o serviço simulado falha', async () => {
    server.use(
      http.post('*/api/auth/demo-session', () =>
        HttpResponse.json(
          { error: { code: 'DEMO_UNAVAILABLE', message: 'A demonstração está indisponível.' } },
          { status: 503 },
        ),
      ),
    )
    const user = renderAccess()
    await user.type(screen.getByLabelText('E-mail'), 'outro@example.test')
    await user.type(screen.getByPlaceholderText('Sua senha'), 'senha-incorreta')
    await user.click(screen.getByRole('button', { name: /^Entrar$/ }))
    expect(await screen.findByRole('alert')).toHaveTextContent('A demonstração está indisponível.')
    expect(useWorkspace.getState().session).toBeNull()
  })

  it('preserva a validação do contrato de autenticação do serviço', async () => {
    await expect(authApi.login('outro@example.test', 'senha-incorreta')).rejects.toMatchObject({
      status: 401,
      code: 'INVALID_CREDENTIALS',
    })
  })

  it('valida o e-mail da recuperação e confirma a simulação sem fazer requisição ou abrir sessão', async () => {
    const requests: string[] = []
    const inspect = ({ request }: { request: Request }) => requests.push(request.url)
    server.events.on('request:start', inspect)
    try {
      const user = renderAccess('/autenticacao/esqueci-a-senha')
      const email = screen.getByLabelText('E-mail', { exact: true })
      for (const value of ['', '   ', 'email-invalido', 'pessoa@', '@example.test']) {
        await user.clear(email)
        if (value) await user.type(email, value)
        await user.click(screen.getByRole('button', { name: /^Continuar$/ }))
        const message = value.trim() ? 'Digite um e-mail válido.' : 'Digite seu e-mail.'
        expect(await screen.findByRole('alert')).toHaveTextContent(message)
        expect(email).toBeRequired()
        expect(email).toHaveAttribute('aria-invalid', 'true')
        expect(email).toHaveAccessibleDescription(message)
        await waitFor(() => expect(email).toHaveFocus())
        expect(screen.queryByRole('status')).not.toBeInTheDocument()
        expect(requests).toEqual([])
      }
      await user.clear(email)
      await user.type(email, 'pessoa@example.test')
      await waitFor(() => expect(screen.queryByRole('alert')).not.toBeInTheDocument())
      expect(email).toHaveAttribute('aria-invalid', 'false')
      await user.keyboard('{Enter}')
      const status = await screen.findByRole('status')
      expect(status).toHaveTextContent('Solicitação demonstrativa concluída com sucesso!')
      expect(status).toHaveTextContent('Nenhum e-mail foi enviado.')
      await waitFor(() => expect(status).toHaveFocus())
      expect(screen.queryByLabelText('E-mail', { exact: true })).not.toBeInTheDocument()
      expect(screen.queryByText('pessoa@example.test')).not.toBeInTheDocument()
      expect(requests).toEqual([])
      expect(useWorkspace.getState().session).toBeNull()
      await user.click(screen.getByRole('link', { name: 'Voltar ao login' }))
      expect(await screen.findByRole('heading', { name: 'Entrar na Gondora' })).toBeVisible()
      expect(screen.getByLabelText('E-mail', { exact: true })).toHaveValue('')
      expect(screen.getByLabelText('Senha', { exact: true })).toHaveValue('')
      expect(screen.queryByRole('status')).not.toBeInTheDocument()
      expect(requests).toEqual([])
    } finally {
      server.events.removeListener('request:start', inspect)
    }
  })

  it('recusa os cinco campos vazios ou apenas com espaços sem fazer requisição', async () => {
    const requests: string[] = []
    const inspect = ({ request }: { request: Request }) => {
      if (request.method === 'POST') requests.push(request.url)
    }
    server.events.on('request:start', inspect)
    try {
      const user = renderAccess('/cadastro')
      const fields = [
        ['Nome', 'Digite seu nome.'],
        ['Empresa', 'Digite o nome da empresa.'],
        ['E-mail', 'Digite seu e-mail.'],
        ['Senha', 'Digite sua senha.'],
        ['Confirmação de senha', 'Confirme sua senha.'],
      ]
      for (const whitespaceOnly of [false, true]) {
        if (whitespaceOnly) {
          for (const [label] of fields)
            await user.type(screen.getByLabelText(label, { exact: true }), '   ')
        }
        await user.click(screen.getByRole('button', { name: /^Criar cadastro$/ }))
        expect(await screen.findAllByRole('alert')).toHaveLength(5)
        for (const [label, message] of fields) {
          const field = screen.getByLabelText(label, { exact: true })
          expect(field).toBeRequired()
          expect(field).toHaveAttribute('aria-invalid', 'true')
          expect(field).toHaveAccessibleDescription(message)
        }
        await waitFor(() => expect(screen.getByLabelText('Nome', { exact: true })).toHaveFocus())
        expect(requests).toEqual([])
        expect(useWorkspace.getState().session).toBeNull()
      }
    } finally {
      server.events.removeListener('request:start', inspect)
    }
  })

  it('valida as duas senhas e confirma a redefinição no login sem alterar credenciais ou criar sessão', async () => {
    const requests: string[] = []
    const inspect = ({ request }: { request: Request }) => requests.push(request.url)
    server.events.on('request:start', inspect)
    try {
      const user = renderAccess('/autenticacao/redefinir-senha')
      const password = screen.getByLabelText('Nova senha', { exact: true })
      const confirmation = screen.getByLabelText('Confirmação de senha', { exact: true })
      const submit = screen.getByRole('button', { name: /^Redefinir senha$/ })
      for (const value of ['', '   ']) {
        if (value) {
          await user.type(password, value)
          await user.type(confirmation, value)
        }
        await user.click(submit)
        expect(await screen.findAllByRole('alert')).toHaveLength(2)
        expect(password).toHaveAccessibleDescription('Digite sua nova senha.')
        expect(confirmation).toHaveAccessibleDescription('Confirme sua nova senha.')
        await waitFor(() => expect(password).toHaveFocus())
        expect(requests).toEqual([])
      }
      await user.clear(password)
      await user.clear(confirmation)
      await user.type(password, 'x')
      await user.type(confirmation, 'y')
      await user.click(submit)
      expect(await screen.findByRole('alert')).toHaveTextContent('As senhas precisam ser iguais.')
      await waitFor(() => expect(confirmation).toHaveFocus())
      await user.click(screen.getByRole('button', { name: 'Mostrar nova senha' }))
      expect(password).toHaveAttribute('type', 'text')
      expect(confirmation).toHaveAttribute('type', 'password')
      await user.click(screen.getByRole('button', { name: 'Mostrar confirmação de senha' }))
      expect(confirmation).toHaveAttribute('type', 'text')
      await user.clear(confirmation)
      await user.type(confirmation, 'x')
      await waitFor(() => expect(screen.queryByRole('alert')).not.toBeInTheDocument())
      await user.type(password, ' ')
      expect(await screen.findByRole('alert')).toHaveTextContent('As senhas precisam ser iguais.')
      expect(password).toHaveValue('x ')
      expect(requests).toEqual([])
      await user.type(confirmation, ' ')
      await waitFor(() => expect(screen.queryByRole('alert')).not.toBeInTheDocument())
      await user.keyboard('{Enter}')
      expect(await screen.findByRole('heading', { name: 'Entrar na Gondora' })).toBeVisible()
      expect(screen.getByRole('status')).toHaveTextContent(
        'Redefinição demonstrativa concluída com sucesso!',
      )
      expect(screen.getByRole('status')).toHaveTextContent(
        'Nenhuma senha foi alterada, enviada ou salva.',
      )
      expect(screen.getByLabelText('E-mail', { exact: true })).toHaveValue('')
      expect(screen.getByLabelText('Senha', { exact: true })).toHaveValue('')
      await waitFor(() => expect(screen.getByLabelText('E-mail', { exact: true })).toHaveFocus())
      expect(requests).toEqual([])
      expect(useWorkspace.getState().session).toBeNull()
    } finally {
      server.events.removeListener('request:start', inspect)
    }
  })

  it('revalida os campos e confirma o cadastro no login sem criar sessão ou fazer requisição', async () => {
    const bodies: Promise<string>[] = []
    const inspect = ({ request }: { request: Request }) => {
      if (request.method === 'POST') bodies.push(request.clone().text())
    }
    server.events.on('request:start', inspect)
    try {
      const user = renderAccess('/cadastro')
      await user.type(screen.getByLabelText('Nome', { exact: true }), 'Pessoa de demonstração')
      await user.type(screen.getByLabelText('Empresa', { exact: true }), 'Empresa de demonstração')
      const email = screen.getByLabelText('E-mail', { exact: true })
      const password = screen.getByLabelText('Senha', { exact: true })
      const confirmation = screen.getByLabelText('Confirmação de senha', { exact: true })
      await user.type(email, 'email-invalido')
      await user.type(password, 'x')
      await user.type(confirmation, 'y')
      await user.click(screen.getByRole('button', { name: /^Criar cadastro$/ }))
      expect(await screen.findByText('Digite um e-mail válido.')).toBeVisible()
      expect(screen.getByText('As senhas precisam ser iguais.')).toBeVisible()
      await waitFor(() => expect(email).toHaveFocus())
      expect(bodies).toEqual([])

      await user.clear(email)
      await user.type(email, 'pessoa@example.test')
      await user.clear(confirmation)
      await user.type(confirmation, 'x')
      await waitFor(() => expect(screen.queryByRole('alert')).not.toBeInTheDocument())
      await user.type(password, ' ')
      expect(await screen.findByText('As senhas precisam ser iguais.')).toBeVisible()
      expect(password).toHaveValue('x ')
      await user.click(screen.getByRole('button', { name: /^Criar cadastro$/ }))
      expect(bodies).toEqual([])
      await user.type(confirmation, ' ')
      await waitFor(() => expect(screen.queryByRole('alert')).not.toBeInTheDocument())
      await user.click(screen.getByRole('button', { name: /^Criar cadastro$/ }))
      expect(await screen.findByRole('heading', { name: 'Entrar na Gondora' })).toBeVisible()
      expect(screen.getByRole('status')).toHaveTextContent(
        'Cadastro demonstrativo concluído com sucesso!',
      )
      expect(screen.getByRole('status')).toHaveTextContent('Nenhuma conta foi criada')
      expect(screen.getByLabelText('E-mail', { exact: true })).toHaveValue('')
      expect(screen.getByLabelText('Senha', { exact: true })).toHaveValue('')
      await waitFor(() => expect(screen.getByLabelText('E-mail', { exact: true })).toHaveFocus())
      expect(bodies).toEqual([])
      expect(useWorkspace.getState().session).toBeNull()
      await user.click(screen.getByRole('button', { name: /^Entrar$/ }))
      expect(await screen.findByRole('heading', { name: 'Workspace conectado' })).toBeVisible()
      expect(await Promise.all(bodies)).toEqual([''])
      expect(useWorkspace.getState().session?.user.name).toBe('Mariana Costa')
    } finally {
      server.events.removeListener('request:start', inspect)
    }
  })
})
