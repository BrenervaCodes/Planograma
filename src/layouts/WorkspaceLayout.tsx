import { useEffect, useState } from 'react'
import { NavLink, Link, Outlet, useLocation, useNavigate } from 'react-router-dom'
import {
  Building2,
  Check,
  ChevronDown,
  ChevronRight,
  CircleHelp,
  LogOut,
  Menu,
  PanelLeftClose,
  PanelLeftOpen,
  Search,
  Settings2,
  X,
} from 'lucide-react'
import { mocksEnabled } from '../app/config/env'
import { navigation, roleLabels } from '../app/config/navigation'
import { initials } from '../app/config/locale'
import { logout, switchCompany } from '../app/providers/session'
import { Brand } from '../components/ui/brand'
import { Dialog, IconButton, Popover } from '../components/ui/controls'
import { useMembership, useWorkspace } from '../stores/workspace'

const routeLabels: Record<string, string> = {
  '/': 'Visão geral',
  '/visao-geral': 'Visão geral',
  '/projetos': 'Projetos',
  '/planogramas': 'Planogramas',
  '/aprovacoes': 'Aprovações',
  '/publicacoes': 'Publicações',
  '/lojas': 'Lojas',
  '/clusters': 'Clusters',
  '/produtos': 'Produtos',
  '/categorias': 'Categorias',
  '/imagens': 'Imagens',
  '/equipamentos': 'Equipamentos',
  '/importacoes': 'Importações',
  '/consultas': 'Consultas',
  '/notificacoes': 'Notificações',
  '/permissoes': 'Perfis e permissões',
  '/conta': 'Configurações',
}

export function WorkspaceLayout() {
  const [mobileOpen, setMobileOpen] = useState(false)
  const [dialog, setDialog] = useState<'search' | 'help' | null>(null)
  const [search, setSearch] = useState('')
  const [actionError, setActionError] = useState('')
  const [ending, setEnding] = useState(false)
  const { pathname } = useLocation()
  const navigate = useNavigate()
  const session = useWorkspace((state) => state.session)
  const membership = useMembership()
  const collapsed = useWorkspace((state) => state.collapsed)
  const contextError = useWorkspace((state) => state.contextError)
  const toggle = useWorkspace((state) => state.toggleSidebar)
  const root = `/${pathname.split('/')[1] ?? ''}`
  const activeLabel = routeLabels[root] ?? 'Página'

  useEffect(() => {
    const openSearch = (event: KeyboardEvent) => {
      if (!(event.ctrlKey || event.metaKey) || event.key.toLowerCase() !== 'k') return
      event.preventDefault()
      setSearch('')
      setDialog('search')
    }
    window.addEventListener('keydown', openSearch)
    return () => window.removeEventListener('keydown', openSearch)
  }, [])

  if (!session || !membership) return null
  const navigationGroups = navigation.map((group) => ({
    ...group,
    items: group.items.filter((item) =>
      (item.permissions ?? []).every((permission) => membership.permissions.includes(permission)),
    ),
  }))
  const searchItems = navigationGroups
    .flatMap((group) => group.items)
    .filter((item) =>
      item.label.toLocaleLowerCase('pt-BR').includes(search.trim().toLocaleLowerCase('pt-BR')),
    )

  const chooseCompany = async (id: string) => {
    setActionError('')
    try {
      await switchCompany(id)
      navigate('/', { replace: true })
    } catch {
      /* A sessão mantém o erro durante a remontagem do layout. */
    }
  }

  const endSession = async () => {
    setEnding(true)
    setActionError('')
    try {
      await logout()
      navigate('/login', { replace: true })
    } catch (error) {
      setActionError(error instanceof Error ? error.message : 'Falha ao sair.')
      setEnding(false)
    }
  }

  return (
    <div className={`app-shell${collapsed ? ' app-shell--collapsed' : ''}`}>
      <a href="#conteudo" className="skip-link">
        Ir para o conteúdo
      </a>
      {mobileOpen && (
        <button
          type="button"
          className="mobile-scrim"
          aria-label="Fechar navegação"
          onClick={() => setMobileOpen(false)}
        />
      )}
      <aside
        className={`sidebar${mobileOpen ? ' sidebar--open' : ''}`}
        aria-label="Navegação lateral"
        id="workspace-navigation"
      >
        <div className="sidebar__brand">
          <Link to="/" aria-label="Prateleira, início" onClick={() => setMobileOpen(false)}>
            <Brand />
          </Link>
          <IconButton
            label="Fechar navegação"
            className="sidebar__mobile-close"
            onClick={() => setMobileOpen(false)}
          >
            <X size={19} />
          </IconButton>
        </div>
        <Popover
          label={`Empresa ativa: ${membership.name}`}
          className="company-popover"
          opener={
            <>
              <span className="company-initial">{membership.initials}</span>
              <span className="company-text">
                <strong>{membership.name}</strong>
                <small>Empresa ativa</small>
              </span>
              <ChevronDown className="company-chevron" size={14} />
            </>
          }
        >
          {(close) => (
            <>
              <span className="popover__heading">Trocar de empresa</span>
              {session.companies.map((company) => (
                <button
                  type="button"
                  className="menu-row"
                  disabled={company.id === membership.id}
                  key={company.id}
                  onClick={() => {
                    close()
                    void chooseCompany(company.id)
                  }}
                >
                  <Building2 size={16} />
                  <span>{company.name}</span>
                  {company.id === membership.id && <Check size={15} />}
                </button>
              ))}
            </>
          )}
        </Popover>
        <nav className="sidebar__nav" aria-label="Principal">
          {navigationGroups.map(({ label, items }) => {
            return (
              items.length > 0 && (
                <div className="nav-group" key={label}>
                  <p className="nav-group__title">{label}</p>
                  {items.map(({ label, icon: Icon, to }) => (
                    <NavLink
                      key={label}
                      to={to}
                      aria-label={label}
                      title={label}
                      className="nav-item"
                      onClick={() => setMobileOpen(false)}
                    >
                      <Icon size={17} />
                      <span>{label}</span>
                    </NavLink>
                  ))}
                </div>
              )
            )
          })}
        </nav>
        <div className="sidebar__bottom">
          <button
            className="nav-item"
            type="button"
            title="Ajuda"
            onClick={() => setDialog('help')}
          >
            <CircleHelp size={17} />
            <span>Ajuda</span>
          </button>
          {mocksEnabled && (
            <div className="demo-label" title="Ambiente de demonstração">
              <i /> <span>Ambiente de demonstração</span>
            </div>
          )}
        </div>
      </aside>
      <div className="workspace-shell">
        <header className="topbar">
          <div className="topbar__leading">
            <IconButton
              label={collapsed ? 'Expandir menu' : 'Recolher menu'}
              className="topbar__desktop-menu"
              onClick={toggle}
            >
              {collapsed ? <PanelLeftOpen size={18} /> : <PanelLeftClose size={18} />}
            </IconButton>
            <IconButton
              label="Abrir navegação"
              className="topbar__mobile-menu"
              aria-controls="workspace-navigation"
              aria-expanded={mobileOpen}
              onClick={() => setMobileOpen(true)}
            >
              <Menu size={20} />
            </IconButton>
            <span className="topbar__divider" />
            <nav className="breadcrumb" aria-label="Localização">
              <Link to="/">Workspace</Link>
              <ChevronRight size={13} />
              <span aria-current="page">{activeLabel}</span>
            </nav>
          </div>
          <div className="topbar__actions">
            <button
              type="button"
              className="top-search"
              aria-label="Pesquisar páginas"
              onClick={() => {
                setSearch('')
                setDialog('search')
              }}
            >
              <Search size={16} />
              <span>Pesquisar</span>
              <kbd>Ctrl K</kbd>
            </button>
            <span className="topbar__divider" />
            <Popover
              label={`Menu de ${session.user.name}`}
              className="account-popover"
              opener={
                <>
                  <span className="avatar">{initials(session.user.name)}</span>
                  <span className="account-text">
                    <strong>{session.user.name}</strong>
                    <small>{roleLabels[membership.role]}</small>
                  </span>
                  <ChevronDown size={13} className="account-chevron" />
                </>
              }
            >
              {(close) => (
                <>
                  <span className="popover__heading">{session.user.email}</span>
                  <Link className="menu-row" to="/conta" onClick={close}>
                    <Settings2 size={16} />
                    <span>Minha conta</span>
                  </Link>
                  <button
                    className="menu-row"
                    type="button"
                    disabled={ending}
                    onClick={() => {
                      close()
                      void endSession()
                    }}
                  >
                    <LogOut size={16} />
                    <span>{ending ? 'Saindo…' : 'Sair'}</span>
                  </button>
                </>
              )}
            </Popover>
          </div>
        </header>
        <main id="conteudo" tabIndex={-1} className="workspace-main">
          {(actionError || contextError) && (
            <p role="alert" className="alert">
              {actionError || contextError}
            </p>
          )}
          <Outlet />
        </main>
      </div>
      {dialog === 'search' && (
        <Dialog title="Pesquisar páginas" close={() => setDialog(null)} className="search-dialog">
          <label className="input-with-icon">
            <Search size={17} />
            <input
              autoFocus
              aria-label="Digite o nome da página"
              placeholder="Digite o nome da página…"
              value={search}
              onChange={(event) => setSearch(event.target.value)}
            />
          </label>
          <div className="search-results">
            {searchItems.map(({ label, icon: Icon, to }) => (
              <Link to={to} key={label} onClick={() => setDialog(null)} className="menu-row">
                <Icon size={17} />
                <span>{label}</span>
                <ChevronRight size={15} />
              </Link>
            ))}
            {!searchItems.length && <p>Nenhuma página encontrada.</p>}
          </div>
        </Dialog>
      )}
      {dialog === 'help' && (
        <Dialog title="Ajuda do workspace" close={() => setDialog(null)}>
          <p>
            Use os seletores para consultar a empresa e as lojas desejadas. Os acessos disponíveis
            são exibidos no menu lateral.
          </p>
          <p>
            <strong>Atalho</strong> · Ctrl K abre a busca por páginas.
          </p>
          {mocksEnabled && (
            <p>Os dados e as operações deste ambiente são simulados para demonstração.</p>
          )}
        </Dialog>
      )}
    </div>
  )
}
