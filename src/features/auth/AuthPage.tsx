import { useState } from 'react'
import {
  Link,
  Navigate,
  useLocation,
  useNavigate,
  useParams,
  useSearchParams,
} from 'react-router-dom'
import { zodResolver } from '@hookform/resolvers/zod'
import { useForm } from 'react-hook-form'
import { ArrowLeft, ArrowRight, Check, Eye, EyeOff, LoaderCircle } from 'lucide-react'
import { z } from 'zod'
import { mocksEnabled } from '../../app/config/env'
import { acceptSession, switchCompany } from '../../app/providers/session'
import { Brand } from '../../components/ui/brand'
import { Busy, Button, IconButton } from '../../components/ui/controls'
import type { AuthAction, AuthActionRequest } from '../../contracts/workspace'
import { authApi } from '../../services/api/auth'
import { ApiError } from '../../services/api/client'
import { useWorkspace } from '../../stores/workspace'

const loginSchema = z.object({
  email: z.email('Digite um e-mail válido.'),
  password: z.string().min(1, 'Digite sua senha.'),
})
type LoginFields = z.infer<typeof loginSchema>

export function AuthFrame({
  title,
  description,
  children,
}: {
  title: string
  description: string
  children: React.ReactNode
}) {
  return (
    <main className="auth-layout">
      <aside className="auth-brand">
        <Link to="/" aria-label="Prateleira, início">
          <Brand />
        </Link>
        <div className="auth-shelf" aria-hidden="true">
          <div />
          <div />
          <div />
          <div />
        </div>
        <p>Gestão de planogramas para o varejo.</p>
      </aside>
      <section className="auth-body">
        <div className="auth-card">
          <div className="auth-mobile-brand">
            <Link to="/" aria-label="Prateleira, início">
              <Brand />
            </Link>
          </div>
          {mocksEnabled && (
            <div className="auth-demo">
              <i /> Ambiente de demonstração
            </div>
          )}
          <h1>{title}</h1>
          <p className="auth-description">{description}</p>
          {children}
        </div>
      </section>
    </main>
  )
}

const challenges: Record<string, string> = {
  ACCOUNT_LOCKED: '/conta-bloqueada',
  MFA_REQUIRED: '/autenticacao/mfa',
  EMAIL_VERIFICATION_REQUIRED: '/autenticacao/verificar-email',
  FIRST_ACCESS_REQUIRED: '/autenticacao/primeiro-acesso',
}

export function LoginPage() {
  const [visible, setVisible] = useState(false)
  const session = useWorkspace((state) => state.session)
  const navigate = useNavigate()
  const location = useLocation()
  const previous = location.state?.returnTo
  const target =
    typeof previous === 'string' && previous.startsWith('/') && !previous.startsWith('//')
      ? previous
      : '/'
  const {
    register,
    handleSubmit,
    setValue,
    clearErrors,
    setError,
    formState: { errors, isSubmitting },
  } = useForm<LoginFields>({ resolver: zodResolver(loginSchema) })

  return (
    <AuthFrame title="Entrar na Prateleira" description="Acesse seu workspace de planogramação.">
      <form
        className="auth-form"
        onSubmit={handleSubmit(async ({ email, password }) => {
          try {
            const newSession = await authApi.login(email, password)
            acceptSession(newSession)
            navigate(newSession.activeCompanyId ? target : '/selecionar-empresa', { replace: true })
          } catch (error) {
            if (error instanceof ApiError && challenges[error.code]) {
              navigate(challenges[error.code])
              return
            }
            setError('root', {
              message: error instanceof Error ? error.message : 'Não foi possível acessar a conta.',
            })
          }
        })}
      >
        {errors.root && (
          <div className="alert" role="alert">
            {errors.root.message}
          </div>
        )}
        <label>
          E-mail
          <input
            className="field-input"
            {...register('email')}
            type="email"
            placeholder="seu@email.com"
            autoComplete="username"
            aria-invalid={Boolean(errors.email)}
          />
          {errors.email && (
            <span className="form-error" role="alert">
              {errors.email.message}
            </span>
          )}
        </label>
        <label>
          Senha
          <span className="input-with-icon password-input">
            <input
              {...register('password')}
              type={visible ? 'text' : 'password'}
              autoComplete="current-password"
              placeholder="Sua senha"
              aria-invalid={Boolean(errors.password)}
            />
            <IconButton
              label={visible ? 'Ocultar senha' : 'Mostrar senha'}
              onClick={() => setVisible(!visible)}
            >
              {visible ? <EyeOff size={17} /> : <Eye size={17} />}
            </IconButton>
          </span>
          {errors.password && (
            <span className="form-error" role="alert">
              {errors.password.message}
            </span>
          )}
        </label>
        <Link className="auth-recovery" to="/autenticacao/esqueci-a-senha">
          Esqueci minha senha
        </Link>
        <Button variant="primary" type="submit" disabled={isSubmitting}>
          {isSubmitting ? (
            <>
              <LoaderCircle size={16} className="spin" /> Entrando…
            </>
          ) : (
            <>
              Entrar <ArrowRight size={16} />
            </>
          )}
        </Button>
        {/* Em desenvolvimento as contas de demonstração existem nos mocks e no
            seed da API (backend/internal/app/seed.go). */}
        {import.meta.env.DEV && (
          <Button
            onClick={async () => {
              const { demoUser, demoPassword } = await import('../../mocks/data')
              setValue('email', demoUser.email)
              setValue('password', demoPassword)
              clearErrors()
            }}
          >
            Preencher acesso de demonstração
          </Button>
        )}
      </form>
      {session?.activeCompanyId && (
        <Link className="auth-back" to="/">
          <ArrowLeft size={15} /> Voltar ao workspace
        </Link>
      )}
    </AuthFrame>
  )
}

const flowConfig = {
  'esqueci-a-senha': {
    action: 'forgot-password',
    title: 'Recuperar senha',
    description: 'Informe o e-mail que você utiliza para acessar a Prateleira.',
    field: 'email',
    label: 'E-mail',
    submit: 'Solicitar recuperação',
  },
  'redefinir-senha': {
    action: 'reset-password',
    title: 'Definir nova senha',
    description: 'Escolha uma senha com pelo menos 8 caracteres.',
    field: 'password',
    label: 'Nova senha',
    submit: 'Redefinir senha',
  },
  'verificar-email': {
    action: 'verify-email',
    title: 'Verificar e-mail',
    description: 'Confirme o código recebido no seu e-mail.',
    field: 'token',
    label: 'Código de verificação',
    submit: 'Verificar e-mail',
  },
  mfa: {
    action: 'mfa',
    title: 'Autenticação multifator',
    description: 'Informe o código de seis dígitos do seu segundo fator.',
    field: 'code',
    label: 'Código de segurança',
    submit: 'Confirmar código',
  },
  'primeiro-acesso': {
    action: 'first-access',
    title: 'Primeiro acesso',
    description: 'Defina sua senha para concluir a ativação da conta.',
    field: 'password',
    label: 'Nova senha',
    submit: 'Ativar conta',
  },
  'aceitar-convite': {
    action: 'accept-invite',
    title: 'Aceitar convite',
    description: 'Informe o código do convite para entrar na organização.',
    field: 'token',
    label: 'Código do convite',
    submit: 'Aceitar convite',
  },
} as const satisfies Record<
  string,
  {
    action: AuthAction
    title: string
    description: string
    field: keyof AuthActionRequest
    label: string
    submit: string
  }
>

export function AuthFlowPage() {
  const { flow } = useParams()
  const [params] = useSearchParams()
  const entry = flowConfig[flow as keyof typeof flowConfig]
  if (!entry) return <Navigate to="/login" replace />
  return <AuthFlowForm key={flow} config={entry} token={params.get('token') ?? ''} />
}

function AuthFlowForm({
  config,
  token,
}: {
  config: (typeof flowConfig)[keyof typeof flowConfig]
  token: string
}) {
  const [value, setValue] = useState(config.field === 'token' ? token : '')
  const [manualToken, setManualToken] = useState(token)
  const [status, setStatus] = useState({ error: '', message: '', pending: false })
  const navigate = useNavigate()
  const needsToken = config.field === 'password'
  return (
    <AuthFrame title={config.title} description={config.description}>
      {status.message ? (
        <p className="success" role="status">
          {status.message}
          {mocksEnabled &&
            config.action === 'forgot-password' &&
            ' Esta solicitação foi simulada. Utilize o código demonstracao para testar a redefinição.'}
        </p>
      ) : (
        <form
          className="auth-form"
          onSubmit={async (event) => {
            event.preventDefault()
            setStatus({ error: '', message: '', pending: true })
            try {
              const result = await authApi.action(config.action, {
                [config.field]: value.trim(),
                ...(needsToken ? { token: manualToken } : {}),
              })
              if (result.session) {
                acceptSession(result.session)
                navigate(result.session.activeCompanyId ? '/' : '/selecionar-empresa', {
                  replace: true,
                })
                return
              }
              setStatus({
                error: '',
                message: result.message ?? 'Etapa concluída.',
                pending: false,
              })
            } catch (error) {
              setStatus({
                error:
                  error instanceof Error
                    ? error.message
                    : 'Não foi possível concluir a solicitação.',
                message: '',
                pending: false,
              })
            }
          }}
        >
          {status.error && (
            <p className="alert" role="alert">
              {status.error}
            </p>
          )}
          {needsToken && !token && (
            <label>
              Código de ativação ou recuperação
              <input
                className="field-input"
                required
                value={manualToken}
                onChange={(event) => setManualToken(event.target.value)}
              />
            </label>
          )}
          <label>
            {config.label}
            <input
              className="field-input"
              autoComplete={
                config.field === 'code'
                  ? 'one-time-code'
                  : config.field === 'password'
                    ? 'new-password'
                    : undefined
              }
              required
              type={config.field === 'email' || config.field === 'password' ? config.field : 'text'}
              inputMode={config.field === 'code' ? 'numeric' : undefined}
              pattern={config.field === 'code' ? '[0-9]{6}' : undefined}
              minLength={needsToken ? 8 : undefined}
              value={value}
              onChange={(event) => setValue(event.target.value)}
            />
          </label>
          {mocksEnabled && config.field !== 'email' && (
            <p className="auth-hint">
              Código de demonstração:{' '}
              <strong>{config.field === 'code' ? '123456' : 'demonstracao'}</strong>.
            </p>
          )}
          <Button variant="primary" type="submit" disabled={status.pending}>
            {status.pending ? 'Enviando…' : config.submit}
          </Button>
        </form>
      )}
      <Link className="auth-back" to="/login">
        <ArrowLeft size={15} /> Voltar ao login
      </Link>
      {mocksEnabled && config.action === 'forgot-password' && status.message && (
        <Link className="auth-back" to="/autenticacao/redefinir-senha?token=demonstracao">
          Testar redefinição <ArrowRight size={15} />
        </Link>
      )}
    </AuthFrame>
  )
}

export function SelectCompanyPage() {
  const session = useWorkspace((state) => state.session)
  const phase = useWorkspace((state) => state.phase)
  const [error, setError] = useState('')
  const navigate = useNavigate()
  if (phase === 'loading') return <Busy label="Carregando empresas…" />
  if (!session) return <Navigate to="/login" replace />
  return (
    <AuthFrame title="Selecionar empresa" description="Escolha o workspace que deseja acessar.">
      {error && (
        <p className="alert" role="alert">
          {error}
        </p>
      )}
      <div className="company-list">
        {session.companies.map((company) => (
          <Button
            key={company.id}
            disabled={phase === 'switching'}
            onClick={async () => {
              setError('')
              try {
                await switchCompany(company.id)
                navigate('/', { replace: true })
              } catch (cause) {
                setError(
                  cause instanceof Error ? cause.message : 'Não foi possível selecionar a empresa.',
                )
              }
            }}
          >
            <span className="company-initial">{company.initials}</span>
            {company.name}
            {company.id === session.activeCompanyId && <Check size={16} />}
          </Button>
        ))}
      </div>
      {!session.companies.length && (
        <p>Entre em contato com o administrador para solicitar acesso.</p>
      )}
    </AuthFrame>
  )
}

export function AuthMessagePage({ kind }: { kind: 'expired' | 'locked' }) {
  return (
    <AuthFrame
      title={kind === 'expired' ? 'Sessão expirada' : 'Conta bloqueada'}
      description={
        kind === 'expired'
          ? 'Entre novamente para continuar usando seu workspace.'
          : 'Entre em contato com o administrador da sua empresa para recuperar o acesso.'
      }
    >
      <Link className="button button--primary" to="/login">
        Voltar ao login <ArrowRight size={16} />
      </Link>
    </AuthFrame>
  )
}
