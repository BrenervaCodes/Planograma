import type {
  Activity,
  Dashboard,
  DashboardFilters,
  Membership,
  Permission,
  Planogram,
  PlanogramStatus,
  Publication,
  Session,
  Store,
  Workspace,
} from '../contracts/workspace'
import { permissions } from '../contracts/workspace'
import type { Cluster, Fixture, Product } from '../contracts/operations'
import type { FixtureModule } from '../contracts/fixture-geometry'
import type { DraftDocument, Project } from '../contracts/planning'
import { draftViewPermissions } from '../contracts/planning'
import type { Approval } from '../contracts/approvals'
import { approvalPermissions } from '../contracts/approvals'
import { defaultModules } from '../engine/fixture-geometry'
import { seedAssignments, seedFixtures, seedProducts } from './operations-data'
import type { MockImport } from './imports/model'
import type { ExtraImageLink, StoredCategory, StoredImage } from './catalog-library-data'

const managerPermissions: Permission[] = permissions.filter((value) => value !== 'PLATFORM_MANAGE')
const operatorPermissions: Permission[] = [
  'DASHBOARD_VIEW',
  'PLANOGRAM_VIEW',
  'PUBLICATION_VIEW',
  'EXECUTION_VIEW',
  'STORE_VIEW',
  'CLUSTER_VIEW',
  'PRODUCT_VIEW',
  'CATEGORY_VIEW',
  'IMAGE_VIEW',
  'FIXTURE_VIEW',
]
export const companies: Membership[] = [
  {
    id: 'horizonte',
    name: 'Rede Horizonte',
    initials: 'RH',
    role: 'manager',
    permissions: managerPermissions,
  },
  {
    id: 'aurora',
    name: 'Mercado Aurora',
    initials: 'MA',
    role: 'operator',
    permissions: operatorPermissions,
  },
]
export const demoUser = {
  id: 'mariana',
  name: 'Mariana Costa',
  email: 'mariana@demo.prateleira.test',
}
export const storeUser = { id: 'lucas', name: 'Lucas Ribeiro', email: 'lucas@demo.prateleira.test' }
export const demoPassword = 'Prateleira123!'

const workflowAccounts = [
  {
    user: {
      id: 'planner',
      name: 'Planogramador Demo',
      email: 'planogramador@demo.prateleira.test',
    },
    role: 'planner',
    access: [
      ...draftViewPermissions,
      'PLANOGRAM_CREATE',
      'PLANOGRAM_EDIT',
      'PLANOGRAM_DELETE',
      'PLANOGRAM_EXPORT',
      'PRODUCT_EDIT',
      'IMAGE_VIEW',
      'FIXTURE_VIEW',
      'IMPORT_VIEW',
      'IMPORT_CREATE',
      'IMPORT_EXECUTE',
    ],
  },
  {
    user: { id: 'approver', name: 'Aprovadora Demo', email: 'aprovador@demo.prateleira.test' },
    role: 'approver',
    access: approvalPermissions,
  },
] as const

export function workflowSession(email: string): Session | undefined {
  const account = workflowAccounts.find((item) => item.user.email === email)
  if (!account) return undefined
  const company = companies[0]
  return {
    user: account.user,
    companies: [{ ...company, role: account.role, permissions: [...account.access] }],
    activeCompanyId: company.id,
  }
}

export const makeSession = (operator = false, activeCompanyId?: string): Session => ({
  user: operator ? storeUser : demoUser,
  companies: operator ? [companies[1]] : companies,
  activeCompanyId: activeCompanyId ?? companies[operator ? 1 : 0].id,
})

const categories = [
  'Refrigerantes',
  'Cafés',
  'Biscoitos',
  'Higiene pessoal',
  'Cervejas',
  'Limpeza',
  'Mercearia',
  'Laticínios',
  'Congelados',
]
const date = (days: number, hours = 0) =>
  new Date(Date.now() - (days * 24 + hours) * 3_600_000).toISOString()
const statuses: PlanogramStatus[] = ['published', 'review', 'draft', 'executed']

const locations = [
  ['Paulista', 'São Paulo', 'SP', 'Capital'],
  ['Vila Madalena', 'São Paulo', 'SP', 'Capital'],
  ['Pinheiros', 'São Paulo', 'SP', 'Capital'],
  ['Cambuí', 'Campinas', 'SP', 'Interior'],
  ['Centro', 'Jundiaí', 'SP', 'Interior'],
  ['Parque Industrial', 'Sorocaba', 'SP', 'Interior'],
  ['Santa Felicidade', 'Curitiba', 'PR', 'Sul'],
  ['Batel', 'Curitiba', 'PR', 'Sul'],
  ['Ipiranga', 'São Paulo', 'SP', 'Capital'],
  ['Moema', 'São Paulo', 'SP', 'Capital'],
  ['Taquaral', 'Campinas', 'SP', 'Interior'],
  ['Centro', 'Londrina', 'PR', 'Sul'],
]

const highlights = [
  'Refrigerantes – Linha regular',
  'Cafés e cappuccinos',
  'Biscoitos e cookies',
  'Higiene oral',
  'Cervejas especiais',
  'Cuidados com a casa',
  'Mercearia básica',
  'Iogurtes e sobremesas',
  'Congelados – Sortimento',
]

export interface DemoTenant {
  workspace: Omit<Workspace, 'clusters' | 'categories' | 'activeCategories'>
  clusters: Omit<Cluster, 'storeIds'>[]
  products: Product[]
  categories: StoredCategory[]
  images: StoredImage[]
  extraImageLinks: ExtraImageLink[]
  imports: MockImport[]
  fixtures: Fixture[]
  fixtureLayouts: Map<string, { revision: string; modules?: FixtureModule[] }>
  assortment: ReturnType<typeof seedAssignments>['assortment']
  fixtureAssignments: ReturnType<typeof seedAssignments>['fixtureAssignments']
  planograms: Planogram[]
  projects: Project[]
  drafts: Map<string, DraftDocument>
  nextDraftNumber: number
  approvals: { summary: Approval; document: DraftDocument }[]
  publications: Publication[]
  notifications: Activity[]
}

export function seedTenant(id: string, secondary: boolean): DemoTenant {
  const owners = secondary
    ? ['Lucas Ribeiro', 'Júlia Nunes']
    : ['Mariana Costa', 'Rafael Mendes', 'Camila Duarte', 'Bruno Lima']
  const prefix = secondary ? 'Aurora' : 'Horizonte'
  const clusters: DemoTenant['clusters'] = [
    {
      id: `${id}-urban`,
      name: 'Urbano',
      basis: 'region',
      description: 'Unidades em regiões urbanas.',
      revision: 1,
      updatedAt: date(12),
    },
    {
      id: `${id}-compact`,
      name: 'Compacto',
      basis: 'format',
      description: 'Unidades com operação compacta.',
      revision: 1,
      updatedAt: date(7),
    },
    {
      id: `${id}-large`,
      name: 'Grande formato',
      basis: 'size',
      description: 'Unidades de maior porte.',
      revision: 1,
      updatedAt: date(3),
    },
  ]
  const stores: Store[] = Array.from({ length: secondary ? 8 : 24 }, (_, index) => {
    const [name, city, state, region] = locations[(index + (secondary ? 3 : 0)) % locations.length]
    const compact = index >= locations.length
    return {
      id: `${id}-loja-${index + 1}`,
      code: `${prefix.slice(0, 2).toUpperCase()}-${String(index + 1).padStart(3, '0')}`,
      name: `${prefix}${compact ? ' Express' : ''} ${name}`,
      banner: compact ? `${prefix} Express` : prefix,
      city,
      state,
      region,
      format: compact ? 'Express' : 'Supermercado',
      salesArea: 650 + index * 73,
      owner: owners[index % owners.length],
      active: true,
      notes: '',
      clusterIds: [clusters[index % clusters.length].id],
    }
  })
  const tenantCategories = secondary ? categories.slice(4) : categories
  const products = seedProducts(id, tenantCategories)
  const fixtures = seedFixtures(id)
  fixtures[1].geometryConfigured = true
  const assignments = seedAssignments(stores, products, fixtures, tenantCategories)
  const planograms: Planogram[] = Array.from({ length: secondary ? 56 : 248 }, (_, index) => {
    const category = tenantCategories[index % tenantCategories.length]
    const code = `${secondary ? 'AU' : 'PL'}-${String((secondary ? 100 : 248) - index + (secondary ? 0 : 40)).padStart(3, '0')}`
    const status =
      index < 9
        ? statuses[index % statuses.length]
        : secondary
          ? statuses[index % statuses.length]
          : index < 134
            ? 'published'
            : index < 157
              ? 'review'
              : index < 204
                ? 'draft'
                : 'executed'
    return {
      id: `${id}-pl-${index + 1}`,
      code,
      name:
        index < 9 && !secondary
          ? highlights[index]
          : `${category} – ${['Exposição padrão', 'Sortimento local', 'Ponta de gôndola'][index % 3]}`,
      category,
      owner: owners[index % owners.length],
      version: 1 + (index % 4),
      status,
      storeIds: stores
        .filter((_, storeIndex) => (storeIndex + index) % (3 + (index % 3)) === 0)
        .map((store) => store.id),
      updatedAt: date(Math.floor(index / 2), index < 2 ? index + 3 : 5),
    }
  })
  const completed = planograms.filter(
    (item) => item.status === 'published' || item.status === 'executed',
  )
  const publications: Publication[] = completed.map((item, index) => ({
    id: `${id}-pub-${index + 1}`,
    planogramId: item.id,
    planogram: item.name,
    version: item.version,
    owner: item.owner,
    storeIds: item.storeIds,
    publishedAt: item.updatedAt,
    dueAt: date(Math.floor(index / 3) - 12),
    executionRate: index < (secondary ? 11 : 36) ? 20 + ((index * 13) % 74) : 100,
    status: index < (secondary ? 11 : 36) ? 'active' : 'closed',
  }))
  const notifications: Activity[] = [
    {
      id: `${id}-n-1`,
      kind: 'published',
      title: 'Planograma publicado',
      description: planograms[0].name,
      createdAt: date(0, 1),
      target: `/planogramas/${planograms[0].id}`,
      read: false,
    },
    {
      id: `${id}-n-2`,
      kind: 'approved',
      title: 'Planograma aprovado',
      description: planograms[1].name,
      createdAt: date(0, 3),
      target: `/planogramas/${planograms[1].id}`,
      read: false,
    },
    {
      id: `${id}-n-3`,
      kind: 'imported',
      title: 'Importação concluída',
      description: 'Atualização do catálogo de produtos',
      createdAt: date(0, 5),
      read: true,
    },
    {
      id: `${id}-n-4`,
      kind: 'executed',
      title: 'Execução finalizada',
      description: stores[0].name,
      createdAt: date(1),
      target: '/publicacoes',
      read: true,
    },
    {
      id: `${id}-n-5`,
      kind: 'review',
      title: 'Revisão solicitada',
      description: planograms[3].name,
      createdAt: date(2),
      target: `/planogramas/${planograms[3].id}`,
      read: true,
    },
  ]
  const referenceStore = stores[1]
  const referenceId = `${id}-planograma-referencia`
  const referenceCategory = tenantCategories[0]
  const product = products.find(
    (item) => item.category === referenceCategory && item.active && item.dimensions,
  )
  const referenceFixture = fixtures[1]
  const referenceModules = defaultModules(referenceFixture)
  const drafts = new Map<string, DraftDocument>()
  if (product?.dimensions) {
    drafts.set(referenceId, {
      schemaVersion: 1,
      units: 'mm',
      revision: 1,
      storeId: referenceStore.id,
      equipment: {
        name: 'Estrutura do planograma',
        geometry: {
          revision: `${referenceId}-1`,
          dimensions: referenceFixture.dimensions,
          modules: referenceModules,
        },
      },
      placements: [
        {
          id: `${referenceId}-exposicao`,
          productId: product.id,
          product: { name: product.name, sku: product.sku, dimensions: product.dimensions },
          shelfId: referenceModules[0].shelves[0].id,
          rotation: 0,
          x: 0,
          facings: 2,
          rows: 1,
          stacks: 1,
        },
      ],
    })
    planograms.unshift({
      id: referenceId,
      code: 'PL-REF-01',
      name: `${referenceCategory} – Modelo de referência`,
      category: referenceCategory,
      owner: owners[0],
      version: 1,
      status: 'approved',
      updatedAt: date(1),
      storeIds: [referenceStore.id],
      hasDocument: true,
    })
    const exampleCategory = tenantCategories[1]
    const exampleProduct = products.find(
      (item) => item.category === exampleCategory && item.active && item.dimensions,
    )
    if (exampleProduct?.dimensions) {
      const exampleId = `${id}-planograma-edicao`
      const dimensions = { width: 1300, height: 1800, depth: 450 }
      const modules = defaultModules({ id: exampleId, dimensions, shelfCount: 5 })
      drafts.set(exampleId, {
        schemaVersion: 1,
        units: 'mm',
        revision: 1,
        storeId: stores[0].id,
        equipment: {
          name: 'Estrutura do planograma',
          geometry: { revision: exampleId, dimensions, modules },
        },
        placements: [
          {
            id: `${exampleId}-exposicao`,
            productId: exampleProduct.id,
            shelfId: modules[0].shelves[0].id,
            product: {
              name: exampleProduct.name,
              sku: exampleProduct.sku,
              dimensions: exampleProduct.dimensions,
            },
            x: 0,
            rotation: 0,
            facings: 2,
            rows: 1,
            stacks: 1,
          },
        ],
      })
      planograms.unshift({
        id: exampleId,
        code: 'PL-EDIT-01',
        name: `${exampleCategory} – Rascunho de demonstração`,
        category: exampleCategory,
        owner: owners[0],
        version: 1,
        status: 'draft',
        updatedAt: date(1),
        storeIds: [stores[0].id],
        hasDocument: true,
      })
    }
  }
  return {
    workspace: { stores, owners },
    clusters,
    products,
    categories: tenantCategories.map((name, index) => ({
      id: `${id}-categoria-${index + 1}`,
      name,
      description: '',
      active: true,
      updatedAt: date(0),
    })),
    images: [],
    extraImageLinks: [],
    imports: [],
    fixtures,
    fixtureLayouts: new Map([
      [
        fixtures[1].id,
        {
          revision: `${id}-demo-geometry-1`,
          modules: defaultModules(fixtures[1]),
        },
      ],
    ]),
    ...assignments,
    planograms,
    projects: [
      {
        id: `${id}-projeto-1`,
        name: 'Revisão de exposição',
        description: 'Organização do sortimento e da exposição nas lojas de referência.',
        objective: 'Revisar frentes e aproveitar o espaço nas prateleiras.',
        category: tenantCategories[0],
        storeIds: stores.slice(0, 2).map((store) => store.id),
        clusterIds: [],
        owners: owners.slice(0, 1),
        priority: 'normal',
        status: 'in_progress',
        startDate: '',
        dueDate: '',
        revision: 1,
        updatedAt: date(2),
      },
    ],
    drafts,
    nextDraftNumber: 1,
    approvals: [],
    publications,
    notifications,
  }
}

const completedSeries = [20, 34, 29, 47, 42, 58, 52, 69, 65, 79, 74, 91]
const scheduledSeries = [35, 43, 39, 58, 54, 69, 66, 78, 77, 90, 86, 100]
const week = new Intl.DateTimeFormat('pt-BR', {
  day: '2-digit',
  month: 'short',
  timeZone: 'America/Sao_Paulo',
})

export function summarize(
  tenant: DemoTenant,
  filters: DashboardFilters,
  selected: string[],
): Dashboard {
  const stores = tenant.workspace.stores.filter(
    (store) =>
      store.active &&
      (!filters.region || store.region === filters.region) &&
      (!filters.banner || store.banner === filters.banner) &&
      (!filters.cluster || store.clusterIds.includes(filters.cluster)) &&
      (!selected.length || selected.includes(store.id)),
  )
  const storeIds = new Set(stores.map((store) => store.id))
  const scoped = tenant.planograms.filter(
    (item) =>
      item.storeIds.some((id) => storeIds.has(id)) &&
      (!filters.owner || item.owner === filters.owner) &&
      (!filters.category || item.category === filters.category),
  )
  const cutoff = new Date(date(filters.days)).getTime()
  const recent = scoped.filter((item) => new Date(item.updatedAt).getTime() >= cutoff)
  const distribution: Record<PlanogramStatus, number> = {
    approved: 0,
    draft: 0,
    review: 0,
    published: 0,
    executed: 0,
  }
  for (const item of scoped) distribution[item.status]++
  const scopeIds = new Set(scoped.map((item) => item.id))
  const pending = tenant.publications.filter(
    (item) => scopeIds.has(item.planogramId) && item.status === 'active',
  ).length
  const isFiltered = scoped.length !== tenant.planograms.length
  const factor = scoped.length / 248
  const points = filters.days === 7 ? 7 : 12
  const trend = Array.from({ length: points }, (_, index) => {
    const seriesIndex = index + completedSeries.length - points
    const daysAgo = Math.round(((points - index - 1) * (filters.days - 1)) / (points - 1))
    return {
      label: week
        .format(new Date(date(daysAgo)))
        .replace('.', '')
        .replace(' de ', ' '),
      completed: Math.round(completedSeries[seriesIndex] * factor),
      scheduled: Math.round(scheduledSeries[seriesIndex] * factor),
    }
  })
  const delta = (value: number) => (isFiltered ? null : value)
  const restrictedActivity = Boolean(
    selected.length ||
    filters.region ||
    filters.banner ||
    filters.cluster ||
    filters.category ||
    filters.owner,
  )
  return {
    updatedAt: date(0),
    metrics: {
      stores: { value: stores.length, delta: delta(2) },
      published: { value: distribution.published, delta: delta(12) },
      pending: { value: pending, delta: delta(-4) },
      compliance: {
        value: scoped.length ? (tenant.workspace.stores.length > 10 ? 94.2 : 88.6) : 0,
        delta: delta(2.4),
      },
    },
    distribution,
    trend,
    recent: recent.slice(0, 5),
    activity: tenant.notifications
      .filter(
        (item) =>
          new Date(item.createdAt).getTime() >= cutoff &&
          (!restrictedActivity ||
            scoped.some((planogram) => item.target === `/planogramas/${planogram.id}`)),
      )
      .slice(0, 4),
    attention: {
      'Em desenvolvimento': distribution.draft,
      'Aguardando aprovação': distribution.review,
      'Importações com erros': tenant.imports.filter(
        ({ job }) =>
          (job.status === 'failed' || job.status === 'completed_with_errors') &&
          new Date(job.updatedAt).getTime() >= cutoff,
      ).length,
      'Projetos próximos do prazo': Math.round(5 * factor),
      'Produtos sem imagem': Math.round(32 * factor),
      'Produtos sem dimensões': Math.round(19 * factor),
      'Categorias a revisar': Math.round(4 * factor),
    },
  }
}
