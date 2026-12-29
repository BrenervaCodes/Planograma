import { useEffect, useRef, useState } from 'react'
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
import {
  ArrowLeft,
  ArrowRight,
  Building2,
  Check,
  Eye,
  EyeOff,
  LoaderCircle,
  LockKeyhole,
  Mail,
  UserRound,
} from 'lucide-react'
import { z } from 'zod'
import { mocksEnabled } from '../../app/config/env'
import { productName } from '../../app/config/brand'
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

function validateEmail(value: string) {
  if (!value.trim()) return 'Digite seu e-mail.'
  return loginSchema.shape.email.safeParse(value.trim()).success || 'Digite um e-mail válido.'
}

const previewForms =
  mocksEnabled || (import.meta.env.DEV && import.meta.env.VITE_LOCAL_DEMO === 'true')
type LoginFields = z.infer<typeof loginSchema>
type AccessFields = LoginFields & {
  name?: string
  company?: string
  passwordConfirmation?: string
}
type AccessCompletion = 'registration' | 'password-reset'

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
        <Link to="/" aria-label={`${productName}, início`}>
          <Brand />
        </Link>
        <div className="auth-hero">
          <p className="auth-eyebrow">PLANOGRAMAÇÃO PARA O VAREJO</p>
          <p className="auth-headline">
            A sua loja,
            <br />
            <em>bem planejada.</em>
          </p>
          <p className="auth-hero-description">
            Da primeira prateleira à aprovação. Um lugar para transformar suas ideias em exposição.
          </p>
          <div className="auth-preview" aria-hidden="true">
            <div className="auth-preview__bar">
              <span />
              <span />
              <span />
              <i />
            </div>
            <div className="auth-preview__canvas">
              {[0, 1, 2].map((module) => (
                <div className="auth-preview__module" key={module}>
                  {[0, 1, 2, 3].map((shelf) => (
                    <div className="auth-preview__shelf" key={shelf}>
                      <i />
                      <i />
                      <i />
                      <i />
                      <i />
                    </div>
                  ))}
                </div>
              ))}
            </div>
            <div className="auth-preview__footer">
              <span />
              Pronto para ganhar espaço.
            </div>
          </div>
        </div>
        <p className="auth-brand-footer">
          Mais clareza em cada prateleira.<span>Planeje. Organize. Compartilhe.</span>
        </p>
      </aside>
      <section className="auth-body">
        <div className="auth-card">
          <div className="auth-mobile-brand">
            <Link to="/" aria-label={`${productName}, início`}>
              <Brand />
            </Link>
          </div>
          {previewForms && (
            <div className="auth-demo">
              <i /> {mocksEnabled ? 'Ambiente de demonstração' : 'Demonstração com API local'}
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
  const location = useLocation()
  const navigate = useNavigate()
  const [completion] = useState<AccessCompletion | undefined>(() => {
    if (!previewForms) return
    if (location.state?.passwordResetCompleted === true) return 'password-reset'
    if (location.state?.registrationCompleted === true) return 'registration'
  })

  useEffect(() => {
    if (
      !previewForms ||
      (location.state?.registrationCompleted !== true &&
        location.state?.passwordResetCompleted !== true)
    )
      return
    const returnTo = location.state?.returnTo
    navigate(location.pathname + location.search + location.hash, {
      replace: true,
      state: typeof returnTo === 'string' ? { returnTo } : null,
    })
  }, [location.hash, location.pathname, location.search, location.state, navigate])

  return <AccessPage completion={completion} />
}

export function RegisterPage() {
  return <AccessPage registerAccount />
}

function AccessPage({
  registerAccount = false,
  completion,
}: {
  registerAccount?: boolean
  completion?: AccessCompletion
}) {
  const [visible, setVisible] = useState(false)
  const [confirmationVisible, setConfirmationVisible] = useState(false)
  const [message, setMessage] = useState('')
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
    getValues,
    reset,
    setValue,
    clearErrors,
    setError,
    formState: { errors, isSubmitting },
  } = useForm<AccessFields>({
    resolver: mocksEnabled || registerAccount ? undefined : zodResolver(loginSchema),
    defaultValues: { name: '', company: '', email: '', password: '', passwordConfirmation: '' },
  })

  return (
    <AuthFrame
      title={registerAccount ? 'Crie seu acesso' : `Entrar na ${productName}`}
      description={
        registerAccount
          ? 'Preencha todos os campos para experimentar.'
          : 'Organize produtos e crie planogramas para suas lojas.'
      }
    >
      {completion && (
        <div className="auth-notice auth-success-notice" id="access-completion" role="status">
          <Check size={20} aria-hidden="true" />
          <div>
            <strong>
              {completion === 'password-reset'
                ? 'Redefinição demonstrativa concluída com sucesso!'
                : 'Cadastro demonstrativo concluído com sucesso!'}
            </strong>
            <p>
              {completion === 'password-reset'
                ? 'Nenhuma senha foi alterada, enviada ou salva. Entre para continuar na demonstração.'
                : 'Entre para experimentar a Gondora. Nenhuma conta foi criada e seus dados não foram enviados nem salvos.'}
            </p>
          </div>
        </div>
      )}
      <form
        className={`auth-form${registerAccount ? ' auth-form--register' : ''}`}
        noValidate
        onSubmit={handleSubmit(async ({ email, password }) => {
          setMessage('')
          if (registerAccount) {
            if (previewForms) {
              reset()
              navigate('/login', { replace: true, state: { registrationCompleted: true } })
            } else {
              setMessage('O cadastro de contas estará disponível em breve.')
            }
            return
          }
          try {
            const newSession =
              import.meta.env.DEV && mocksEnabled
                ? await (await import('../../mocks/demo-access')).enterDemoWorkspace()
                : await authApi.login(email, password)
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
        {message && (
          <p className="auth-notice" role="status">
            {message}
          </p>
        )}
        {registerAccount && (
          <>
            <label>
              <span id="access-name-label">Nome</span>
              <span className="input-with-icon">
                <UserRound size={18} aria-hidden="true" />
                <input
                  {...register('name', {
                    validate: (value) => Boolean(value?.trim()) || 'Digite seu nome.',
                  })}
                  placeholder="Seu nome"
                  autoComplete="off"
                  required
                  aria-labelledby="access-name-label"
                  aria-invalid={Boolean(errors.name)}
                  aria-describedby={errors.name ? 'access-name-error' : undefined}
                />
              </span>
              {errors.name && (
                <span className="form-error" id="access-name-error" role="alert">
                  {errors.name.message}
                </span>
              )}
            </label>
            <label>
              <span id="access-company-label">Empresa</span>
              <span className="input-with-icon">
                <Building2 size={18} aria-hidden="true" />
                <input
                  {...register('company', {
                    validate: (value) => Boolean(value?.trim()) || 'Digite o nome da empresa.',
                  })}
                  placeholder="Nome da empresa"
                  autoComplete="off"
                  required
                  aria-labelledby="access-company-label"
                  aria-invalid={Boolean(errors.company)}
                  aria-describedby={errors.company ? 'access-company-error' : undefined}
                />
              </span>
              {errors.company && (
                <span className="form-error" id="access-company-error" role="alert">
                  {errors.company.message}
                </span>
              )}
            </label>
          </>
        )}
        <label>
          <span id="access-email-label">E-mail</span>
          <span className="input-with-icon">
            <Mail size={18} aria-hidden="true" />
            <input
              {...register(
                'email',
                registerAccount
                  ? {
                      validate: validateEmail,
                    }
                  : undefined,
              )}
              type={mocksEnabled && !registerAccount ? 'text' : 'email'}
              inputMode="email"
              placeholder="seu@email.com"
              autoComplete={mocksEnabled ? 'off' : 'username'}
              required={registerAccount}
              autoFocus={Boolean(completion)}
              aria-labelledby="access-email-label"
              aria-invalid={Boolean(errors.email)}
              aria-describedby={
                [errors.email && 'access-email-error', completion && 'access-completion']
                  .filter(Boolean)
                  .join(' ') || undefined
              }
            />
          </span>
          {errors.email && (
            <span className="form-error" id="access-email-error" role="alert">
              {errors.email.message}
            </span>
          )}
        </label>
        <label>
          <span id="access-password-label">Senha</span>
          <span className="input-with-icon password-input">
            <LockKeyhole size={18} aria-hidden="true" />
            <input
              {...register(
                'password',
                registerAccount
                  ? {
                      validate: (value) => Boolean(value.trim()) || 'Digite sua senha.',
                      deps: 'passwordConfirmation',
                    }
                  : undefined,
              )}
              type={visible ? 'text' : 'password'}
              autoComplete={
                mocksEnabled ? 'off' : registerAccount ? 'new-password' : 'current-password'
              }
              placeholder="Sua senha"
              required={registerAccount}
              aria-labelledby="access-password-label"
              aria-invalid={Boolean(errors.password)}
              aria-describedby={errors.password ? 'access-password-error' : undefined}
            />
            <IconButton
              label={visible ? 'Ocultar senha' : 'Mostrar senha'}
              onClick={() => setVisible(!visible)}
            >
              {visible ? <EyeOff size={17} /> : <Eye size={17} />}
            </IconButton>
          </span>
          {errors.password && (
            <span className="form-error" id="access-password-error" role="alert">
              {errors.password.message}
            </span>
          )}
        </label>
        {registerAccount && (
          <label>
            <span id="access-password-confirmation-label">Confirmação de senha</span>
            <span className="input-with-icon password-input">
              <LockKeyhole size={18} aria-hidden="true" />
              <input
                {...register('passwordConfirmation', {
                  validate: (value) =>
                    !value?.trim()
                      ? 'Confirme sua senha.'
                      : value === getValues('password') || 'As senhas precisam ser iguais.',
                })}
                type={confirmationVisible ? 'text' : 'password'}
                placeholder="Repita sua senha"
                aria-labelledby="access-password-confirmation-label"
                autoComplete="off"
                required
                aria-invalid={Boolean(errors.passwordConfirmation)}
                aria-describedby={
                  errors.passwordConfirmation ? 'access-password-confirmation-error' : undefined
                }
              />
              <IconButton
                label={
                  confirmationVisible
                    ? 'Ocultar confirmação de senha'
                    : 'Mostrar confirmação de senha'
                }
                onClick={() => setConfirmationVisible(!confirmationVisible)}
              >
                {confirmationVisible ? <EyeOff size={17} /> : <Eye size={17} />}
              </IconButton>
            </span>
            {errors.passwordConfirmation && (
              <span className="form-error" id="access-password-confirmation-error" role="alert">
                {errors.passwordConfirmation.message}
              </span>
            )}
          </label>
        )}
        {!registerAccount && (
          <Link className="auth-recovery" to="/autenticacao/esqueci-a-senha">
            Esqueci minha senha
          </Link>
        )}
        <Button variant="primary" type="submit" disabled={isSubmitting}>
          {isSubmitting ? (
            <>
              <LoaderCircle size={16} className="spin" />
              {registerAccount ? 'Concluindo…' : 'Entrando…'}
            </>
          ) : (
            <>
              {registerAccount ? 'Criar cadastro' : 'Entrar'} <ArrowRight size={16} />
            </>
          )}
        </Button>
        {(mocksEnabled || (previewForms && registerAccount)) && (
          <p className="auth-hint">
            {registerAccount
              ? 'Cadastro demonstrativo. Os dados não serão enviados nem salvos e nenhuma conta será criada.'
              : 'Use qualquer informação para entrar. Nenhum e-mail ou senha será salvo.'}
          </p>
        )}
        {import.meta.env.DEV && !mocksEnabled && !registerAccount && (
          <Button
            type="button"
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
      <div className="auth-signup">
        {registerAccount ? 'Já tem acesso?' : 'Ainda não tem acesso?'}{' '}
        <Link to={registerAccount ? '/login' : '/cadastro'}>
          {registerAccount ? 'Entrar' : 'Criar cadastro'}
        </Link>
      </div>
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
    description: `Informe o e-mail que você utiliza para acessar a ${productName}.`,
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
  if (previewForms && flow === 'esqueci-a-senha') return <RecoveryPreview />
  if (previewForms && flow === 'redefinir-senha') return <ResetPasswordPreview />
  return <AuthFlowForm key={flow} config={entry} token={params.get('token') ?? ''} />
}

function RecoveryPreview() {
  const [submitted, setSubmitted] = useState(false)
  const confirmation = useRef<HTMLDivElement>(null)
  const {
    register,
    handleSubmit,
    reset,
    formState: { errors },
  } = useForm<{ email: string }>({ defaultValues: { email: '' } })

  useEffect(() => {
    if (submitted) confirmation.current?.focus()
  }, [submitted])

  return (
    <AuthFrame
      title="Recuperar senha"
      description={
        submitted
          ? 'Você pode voltar ao login para continuar.'
          : 'Informe seu e-mail para simular a recuperação de senha.'
      }
    >
      {submitted ? (
        <div
          className="auth-notice auth-success-notice"
          role="status"
          tabIndex={-1}
          ref={confirmation}
        >
          <Check size={20} aria-hidden="true" />
          <div>
            <strong>Solicitação demonstrativa concluída com sucesso!</strong>
            <p>Nenhum e-mail foi enviado. O endereço informado não foi enviado nem salvo.</p>
          </div>
        </div>
      ) : (
        <form
          className="auth-form"
          noValidate
          onSubmit={handleSubmit(() => {
            reset()
            setSubmitted(true)
          })}
        >
          <label>
            <span id="recovery-email-label">E-mail</span>
            <span className="input-with-icon">
              <Mail size={18} aria-hidden="true" />
              <input
                {...register('email', { validate: validateEmail })}
                type="email"
                inputMode="email"
                placeholder="seu@email.com"
                autoComplete="off"
                required
                aria-labelledby="recovery-email-label"
                aria-invalid={Boolean(errors.email)}
                aria-describedby={errors.email ? 'recovery-email-error' : undefined}
              />
            </span>
            {errors.email && (
              <span className="form-error" id="recovery-email-error" role="alert">
                {errors.email.message}
              </span>
            )}
          </label>
          <Button type="submit" variant="primary">
            Continuar
          </Button>
        </form>
      )}
      {submitted && (
        <Link className="button button--primary auth-next-step" to="/autenticacao/redefinir-senha">
          Testar redefinição <ArrowRight size={16} aria-hidden="true" />
        </Link>
      )}
      <Link className="auth-back" to="/login">
        <ArrowLeft size={15} /> Voltar ao login
      </Link>
    </AuthFrame>
  )
}

function ResetPasswordPreview() {
  const [visible, setVisible] = useState(false)
  const [confirmationVisible, setConfirmationVisible] = useState(false)
  const navigate = useNavigate()
  const {
    register,
    handleSubmit,
    getValues,
    reset,
    formState: { errors },
  } = useForm<{ password: string; passwordConfirmation: string }>({
    defaultValues: { password: '', passwordConfirmation: '' },
  })

  return (
    <AuthFrame
      title="Redefinir senha"
      description="Informe e confirme a nova senha para simular a redefinição."
    >
      <form
        className="auth-form"
        noValidate
        onSubmit={handleSubmit(() => {
          reset()
          navigate('/login', { replace: true, state: { passwordResetCompleted: true } })
        })}
      >
        <label>
          <span id="reset-password-label">Nova senha</span>
          <span className="input-with-icon password-input">
            <LockKeyhole size={18} aria-hidden="true" />
            <input
              {...register('password', {
                validate: (value) => Boolean(value.trim()) || 'Digite sua nova senha.',
                deps: 'passwordConfirmation',
              })}
              type={visible ? 'text' : 'password'}
              placeholder="Digite sua nova senha"
              autoComplete="off"
              required
              aria-labelledby="reset-password-label"
              aria-invalid={Boolean(errors.password)}
              aria-describedby={errors.password ? 'reset-password-error' : undefined}
            />
            <IconButton
              label={visible ? 'Ocultar nova senha' : 'Mostrar nova senha'}
              onClick={() => setVisible(!visible)}
            >
              {visible ? <EyeOff size={17} /> : <Eye size={17} />}
            </IconButton>
          </span>
          {errors.password && (
            <span className="form-error" id="reset-password-error" role="alert">
              {errors.password.message}
            </span>
          )}
        </label>
        <label>
          <span id="reset-confirmation-label">Confirmação de senha</span>
          <span className="input-with-icon password-input">
            <LockKeyhole size={18} aria-hidden="true" />
            <input
              {...register('passwordConfirmation', {
                validate: (value) =>
                  !value.trim()
                    ? 'Confirme sua nova senha.'
                    : value === getValues('password') || 'As senhas precisam ser iguais.',
              })}
              type={confirmationVisible ? 'text' : 'password'}
              placeholder="Repita a nova senha"
              autoComplete="off"
              required
              aria-labelledby="reset-confirmation-label"
              aria-invalid={Boolean(errors.passwordConfirmation)}
              aria-describedby={
                errors.passwordConfirmation ? 'reset-confirmation-error' : undefined
              }
            />
            <IconButton
              label={
                confirmationVisible
                  ? 'Ocultar confirmação de senha'
                  : 'Mostrar confirmação de senha'
              }
              onClick={() => setConfirmationVisible(!confirmationVisible)}
            >
              {confirmationVisible ? <EyeOff size={17} /> : <Eye size={17} />}
            </IconButton>
          </span>
          {errors.passwordConfirmation && (
            <span className="form-error" id="reset-confirmation-error" role="alert">
              {errors.passwordConfirmation.message}
            </span>
          )}
        </label>
        <Button type="submit" variant="primary">
          Redefinir senha <ArrowRight size={16} aria-hidden="true" />
        </Button>
        <p className="auth-hint">
          Esta é uma simulação. Nenhuma senha será alterada, enviada ou salva.
        </p>
      </form>
      <Link className="auth-back" to="/login">
        <ArrowLeft size={15} /> Voltar ao login
      </Link>
    </AuthFrame>
  )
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
