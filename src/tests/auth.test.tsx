import { render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { MemoryRouter, Route, Routes } from 'react-router-dom'
import { afterAll, beforeAll, beforeEach, describe, expect, it } from 'vitest'
import { setupServer } from 'msw/node'
import { acceptSession } from '../app/providers/session'
import { LoginPage } from '../features/auth/AuthPage'
import { handlers, resetDemo } from '../mocks/handlers'

const server = setupServer(...handlers)

beforeAll(() => server.listen({ onUnhandledRequest: 'error' }))
beforeEach(() => {
  resetDemo(false)
  acceptSession(null)
})
afterAll(() => server.close())

function renderLogin() {
  render(
    <MemoryRouter initialEntries={['/login']}>
      <Routes>
        <Route path="/login" element={<LoginPage />} />
        <Route path="/" element={<h1>Workspace conectado</h1>} />
      </Routes>
    </MemoryRouter>,
  )
  return userEvent.setup()
}

describe('formulário de autenticação', () => {
  it('autentica as credenciais de demonstração', async () => {
    const user = renderLogin()
    await user.click(screen.getByRole('button', { name: 'Preencher acesso de demonstração' }))
    await user.click(screen.getByRole('button', { name: 'Mostrar senha' }))
    expect(screen.getByPlaceholderText('Sua senha')).toHaveAttribute('type', 'text')
    await user.click(screen.getByRole('button', { name: /^Entrar$/ }))
    expect(await screen.findByRole('heading', { name: 'Workspace conectado' })).toBeVisible()
  })

  it('informa credenciais inválidas sem abrir o workspace', async () => {
    const user = renderLogin()
    await user.type(screen.getByLabelText('E-mail'), 'outro@example.test')
    await user.type(screen.getByPlaceholderText('Sua senha'), 'senha-incorreta')
    await user.click(screen.getByRole('button', { name: /^Entrar$/ }))
    expect(await screen.findByRole('alert')).toHaveTextContent('Confira seu e-mail e sua senha.')
  })
})
