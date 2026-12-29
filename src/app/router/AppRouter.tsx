import { Component, lazy, Suspense } from 'react'
import type { ReactNode } from 'react'
import { BrowserRouter, Link, Navigate, Outlet, Route, Routes, useLocation } from 'react-router-dom'
import { Brand } from '../../components/ui/brand'
import { Busy, ErrorState } from '../../components/ui/controls'
import type { Permission } from '../../contracts/workspace'
import { draftViewPermissions } from '../../contracts/planning'
import { approvalPermissions } from '../../contracts/approvals'
import { navigation } from '../config/navigation'
import { WorkspaceLayout } from '../../layouts/WorkspaceLayout'
import { useMembership, useWorkspace } from '../../stores/workspace'
import { loadSession } from '../providers/session'

const Dashboard = lazy(() => import('../../features/dashboard/DashboardPage'))
const Planograms = lazy(() =>
  import('../../features/planograms/PlanogramPages').then((module) => ({
    default: module.PlanogramsPage,
  })),
)
const Planogram = lazy(() =>
  import('../../features/planograms/PlanogramPages').then((module) => ({
    default: module.PlanogramPage,
  })),
)
const Projects = lazy(() =>
  import('../../features/planning/ProjectsPage').then((module) => ({
    default: module.ProjectsPage,
  })),
)
const Project = lazy(() =>
  import('../../features/planning/ProjectsPage').then((module) => ({
    default: module.ProjectPage,
  })),
)
const NewProject = lazy(() =>
  import('../../features/planning/ProjectFormPage').then((module) => ({
    default: module.NewProjectPage,
  })),
)
const EditProject = lazy(() =>
  import('../../features/planning/ProjectFormPage').then((module) => ({
    default: module.EditProjectPage,
  })),
)
const NewDraft = lazy(() => import('../../features/planning/NewDraftPage'))
const ProjectDraft = lazy(() =>
  import('../../features/planning/NewDraftPage').then((module) => ({
    default: module.ProjectDraftPage,
  })),
)
const PlanogramEditor = lazy(() => import('../../features/planning/PlanogramEditorPage'))
const Approvals = lazy(() =>
  import('../../features/planning/ApprovalsPages').then((module) => ({
    default: module.ApprovalsPage,
  })),
)
const Approval = lazy(() =>
  import('../../features/planning/ApprovalsPages').then((module) => ({
    default: module.ApprovalPage,
  })),
)
const Publications = lazy(() => import('../../features/publications/PublicationsPage'))
const Stores = lazy(() => import('../../features/stores/StoresPage'))
const ImportHistory = lazy(() => import('../../features/imports/ImportHistoryPage'))
const NewImport = lazy(() => import('../../features/imports/NewImportPage'))
const ImportDetail = lazy(() => import('../../features/imports/ImportDetailPage'))
const Queries = lazy(() => import('../../features/queries/QueriesPage'))
const Categories = lazy(() =>
  import('../../features/catalog-library/CategoriesPages').then((module) => ({
    default: module.CategoriesPage,
  })),
)
const Category = lazy(() =>
  import('../../features/catalog-library/CategoriesPages').then((module) => ({
    default: module.CategoryPage,
  })),
)
const NewCategory = lazy(() =>
  import('../../features/catalog-library/CategoriesPages').then((module) => ({
    default: module.NewCategoryPage,
  })),
)
const Images = lazy(() => import('../../features/catalog-library/ImagesPage'))
const ImageDetail = lazy(() => import('../../features/catalog-library/ImageDetailPage'))
const NewImage = lazy(() => import('../../features/catalog-library/NewImagePage'))
const BatchImages = lazy(() => import('../../features/catalog-library/BatchImagesPage'))
const StoreDetail = lazy(() => import('../../features/stores/StoreDetailPage'))
const CompareStores = lazy(() =>
  import('../../features/stores/StoreDetailPage').then((m) => ({ default: m.CompareStoresPage })),
)
const Clusters = lazy(() =>
  import('../../features/clusters/ClustersPages').then((m) => ({ default: m.ClustersPage })),
)
const ClusterDetail = lazy(() =>
  import('../../features/clusters/ClustersPages').then((m) => ({ default: m.ClusterDetailPage })),
)
const NewCluster = lazy(() =>
  import('../../features/clusters/ClustersPages').then((m) => ({ default: m.NewClusterPage })),
)
const EditCluster = lazy(() =>
  import('../../features/clusters/ClustersPages').then((m) => ({ default: m.EditClusterPage })),
)
const Products = lazy(() =>
  import('../../features/catalog/CatalogPages').then((m) => ({ default: m.ProductsPage })),
)
const Product = lazy(() =>
  import('../../features/catalog/CatalogPages').then((m) => ({ default: m.ProductPage })),
)
const NewProduct = lazy(() =>
  import('../../features/catalog/CatalogPages').then((m) => ({ default: m.NewProductPage })),
)
const Fixtures = lazy(() =>
  import('../../features/catalog/CatalogPages').then((m) => ({ default: m.FixturesPage })),
)
const Fixture = lazy(() =>
  import('../../features/catalog/CatalogPages').then((m) => ({ default: m.FixturePage })),
)
const NewFixture = lazy(() =>
  import('../../features/catalog/CatalogPages').then((m) => ({ default: m.NewFixturePage })),
)
const FixtureGeometry = lazy(() =>
  import('../../features/equipment/FixtureGeometryPage').then((m) => ({
    default: m.FixtureGeometryPage,
  })),
)
const Notifications = lazy(() => import('../../features/notifications/NotificationsPage'))
const Permissions = lazy(() =>
  import('../../features/settings/SettingsPages').then((module) => ({
    default: module.PermissionsPage,
  })),
)
const Account = lazy(() =>
  import('../../features/settings/SettingsPages').then((module) => ({
    default: module.AccountPage,
  })),
)
const Login = lazy(() =>
  import('../../features/auth/AuthPage').then((module) => ({ default: module.LoginPage })),
)
const AuthFlow = lazy(() =>
  import('../../features/auth/AuthPage').then((module) => ({ default: module.AuthFlowPage })),
)
const SelectCompany = lazy(() =>
  import('../../features/auth/AuthPage').then((module) => ({ default: module.SelectCompanyPage })),
)
const AuthMessage = lazy(() =>
  import('../../features/auth/AuthPage').then((module) => ({ default: module.AuthMessagePage })),
)

class PageBoundary extends Component<{ children: ReactNode }, { failed: boolean }> {
  state = { failed: false }
  static getDerivedStateFromError() {
    return { failed: true }
  }
  render() {
    return this.state.failed ? (
      <div className="page-container">
        <ErrorState
          error={new Error('Ocorreu um erro ao abrir esta página.')}
          retry={() => window.location.reload()}
        />
      </div>
    ) : (
      this.props.children
    )
  }
}

function AppLoading({ text }: { text?: string }) {
  return (
    <div className="app-loading">
      <Brand />
      <Busy label={text} />
    </div>
  )
}

function Protected() {
  const phase = useWorkspace((state) => state.phase)
  const session = useWorkspace((state) => state.session)
  const location = useLocation()
  if (phase === 'loading' || phase === 'switching')
    return (
      <AppLoading text={phase === 'switching' ? 'Trocando de empresa…' : 'Carregando workspace…'} />
    )
  if (phase === 'error')
    return (
      <div className="app-loading">
        <Brand />
        <ErrorState
          error={new Error('Não foi possível recuperar sua sessão.')}
          retry={() => void loadSession()}
        />
      </div>
    )
  if (phase === 'expired') return <Navigate to="/sessao-expirada" replace />
  if (!session)
    return (
      <Navigate to="/login" state={{ returnTo: location.pathname + location.search }} replace />
    )
  if (!session.activeCompanyId) return <Navigate to="/selecionar-empresa" replace />
  return <WorkspaceLayout key={session.activeCompanyId} />
}

function PermissionGate({ permission }: { permission: Permission | readonly Permission[] }) {
  const membership = useMembership()
  const required = typeof permission === 'string' ? [permission] : permission
  return required.every((item) => membership?.permissions.includes(item)) ? (
    <Outlet />
  ) : (
    <Navigate replace to="/acesso-negado" />
  )
}

function WorkspaceHome() {
  const membership = useMembership()
  const first = navigation
    .flatMap((group) => group.items)
    .find((item) =>
      (item.permissions ?? []).every((permission) => membership?.permissions.includes(permission)),
    )
  return <Navigate to={first?.to ?? '/conta'} replace />
}

function MessagePage({ denied = false }: { denied?: boolean }) {
  return (
    <div className="page-container">
      <section className="panel message-page">
        <h1>{denied ? 'Acesso negado' : 'Página indisponível'}</h1>
        <p>
          {denied
            ? 'Sua sessão não possui acesso a este recurso. Se precisar, solicite acesso ao administrador da empresa.'
            : 'O endereço solicitado não está disponível no workspace.'}
        </p>
        <Link className="button button--primary" to={denied ? '/conta' : '/'}>
          {denied ? 'Ir para minha conta' : 'Voltar à visão geral'}
        </Link>
      </section>
    </div>
  )
}

function RouteBoundary() {
  const location = useLocation()
  return (
    <PageBoundary key={location.pathname}>
      <Suspense fallback={<Busy />}>
        <Outlet />
      </Suspense>
    </PageBoundary>
  )
}

function RootBoundary() {
  return (
    <PageBoundary>
      <Suspense fallback={<AppLoading />}>
        <Outlet />
      </Suspense>
    </PageBoundary>
  )
}

export function AppRouter() {
  return (
    <BrowserRouter basename={import.meta.env.BASE_URL}>
      <Routes>
        <Route element={<RootBoundary />}>
          <Route path="/login" element={<Login />} />
          <Route path="/autenticacao/:flow" element={<AuthFlow />} />
          <Route path="/selecionar-empresa" element={<SelectCompany />} />
          <Route path="/sessao-expirada" element={<AuthMessage kind="expired" />} />
          <Route path="/conta-bloqueada" element={<AuthMessage kind="locked" />} />
          <Route element={<Protected />}>
            <Route element={<RouteBoundary />}>
              <Route index element={<WorkspaceHome />} />
              <Route element={<PermissionGate permission="DASHBOARD_VIEW" />}>
                <Route path="/visao-geral" element={<Dashboard />} />
              </Route>
              <Route element={<PermissionGate permission="PLANOGRAM_VIEW" />}>
                <Route path="/planogramas" element={<Planograms />} />
                <Route path="/planogramas/:id" element={<Planogram />} />
              </Route>
              <Route element={<PermissionGate permission={['PROJECT_VIEW', 'STORE_VIEW']} />}>
                <Route path="/projetos" element={<Projects />} />
                <Route path="/projetos/:id" element={<Project />} />
                <Route element={<PermissionGate permission="PROJECT_MANAGE" />}>
                  <Route path="/projetos/novo" element={<NewProject />} />
                  <Route path="/projetos/:id/editar" element={<EditProject />} />
                  <Route path="/projetos/:id/duplicar" element={<EditProject duplicate />} />
                </Route>
              </Route>
              <Route element={<PermissionGate permission={draftViewPermissions} />}>
                <Route path="/planogramas/:id/editor" element={<PlanogramEditor />} />
                <Route element={<PermissionGate permission="PLANOGRAM_CREATE" />}>
                  <Route path="/planogramas/novo" element={<NewDraft />} />
                  <Route element={<PermissionGate permission="PROJECT_VIEW" />}>
                    <Route path="/projetos/:id/planogramas/novo" element={<ProjectDraft />} />
                  </Route>
                </Route>
              </Route>
              <Route element={<PermissionGate permission={approvalPermissions} />}>
                <Route path="/aprovacoes" element={<Approvals />} />
                <Route path="/aprovacoes/:id" element={<Approval />} />
              </Route>
              <Route element={<PermissionGate permission="PUBLICATION_VIEW" />}>
                <Route path="/publicacoes" element={<Publications />} />
              </Route>
              <Route element={<PermissionGate permission="STORE_VIEW" />}>
                <Route path="/lojas" element={<Stores />} />
                <Route path="/lojas/comparar" element={<CompareStores />} />
                <Route path="/lojas/:id" element={<StoreDetail />} />
              </Route>
              <Route element={<PermissionGate permission="CLUSTER_VIEW" />}>
                <Route path="/clusters" element={<Clusters />} />
                <Route path="/clusters/:id" element={<ClusterDetail />} />
                <Route element={<PermissionGate permission="CLUSTER_MANAGE" />}>
                  <Route element={<PermissionGate permission="STORE_VIEW" />}>
                    <Route path="/clusters/novo" element={<NewCluster />} />
                    <Route path="/clusters/:id/editar" element={<EditCluster />} />
                  </Route>
                </Route>
              </Route>
              <Route element={<PermissionGate permission="PRODUCT_VIEW" />}>
                <Route path="/produtos" element={<Products />} />
                <Route path="/produtos/:id" element={<Product />} />
                <Route element={<PermissionGate permission="QUERY_VIEW" />}>
                  <Route path="/consultas" element={<Queries />} />
                </Route>
                <Route element={<PermissionGate permission="PRODUCT_EDIT" />}>
                  <Route path="/produtos/novo" element={<NewProduct />} />
                </Route>
              </Route>
              <Route element={<PermissionGate permission="FIXTURE_VIEW" />}>
                <Route path="/equipamentos" element={<Fixtures />} />
                <Route path="/equipamentos/:id" element={<Fixture />} />
                <Route element={<PermissionGate permission="FIXTURE_MANAGE" />}>
                  <Route path="/equipamentos/novo" element={<NewFixture />} />
                  <Route path="/equipamentos/:id/geometria" element={<FixtureGeometry />} />
                </Route>
              </Route>
              <Route path="/permissoes" element={<Permissions />} />
              <Route element={<PermissionGate permission="CATEGORY_VIEW" />}>
                <Route path="/categorias" element={<Categories />} />
                <Route path="/categorias/:id" element={<Category />} />
                <Route element={<PermissionGate permission="CATEGORY_MANAGE" />}>
                  <Route path="/categorias/nova" element={<NewCategory />} />
                </Route>
              </Route>
              <Route element={<PermissionGate permission="IMAGE_VIEW" />}>
                <Route path="/imagens" element={<Images />} />
                <Route path="/imagens/:id" element={<ImageDetail />} />
                <Route element={<PermissionGate permission="IMAGE_MANAGE" />}>
                  <Route path="/imagens/nova" element={<NewImage />} />
                  <Route element={<PermissionGate permission="PRODUCT_EDIT" />}>
                    <Route path="/imagens/lote" element={<BatchImages />} />
                  </Route>
                </Route>
              </Route>
              <Route element={<PermissionGate permission="IMPORT_VIEW" />}>
                <Route path="/importacoes" element={<ImportHistory />} />
                <Route path="/importacoes/:id" element={<ImportDetail />} />
                <Route element={<PermissionGate permission="IMPORT_CREATE" />}>
                  <Route path="/importacoes/nova" element={<NewImport />} />
                </Route>
              </Route>
              <Route path="/notificacoes" element={<Notifications />} />
              <Route path="/conta" element={<Account />} />
              <Route path="/acesso-negado" element={<MessagePage denied />} />
              <Route path="*" element={<MessagePage />} />
            </Route>
          </Route>
        </Route>
      </Routes>
    </BrowserRouter>
  )
}
