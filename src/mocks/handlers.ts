import { delay, http, HttpResponse } from 'msw'
import { z } from 'zod'
import type { DashboardFilters, Permission, Store } from '../contracts/workspace'
import { demoAutoStart } from '../app/config/env'
import {
  demoPassword,
  demoUser,
  makeSession,
  seedTenant,
  storeUser,
  summarize,
  workflowSession,
} from './data'
import type { DemoTenant } from './data'
import {
  error,
  inStores,
  matches,
  matchesParam,
  normalize,
  page,
  route,
  selectedStores,
  statusMatches,
} from './http'
import { operationalHandlers } from './operations-handlers'
import { fixtureHandlers } from './fixture-handlers'
import { planningHandlers } from './planning-handlers'
import { approvalHandlers } from './approval-handlers'
import { importHandlers } from './imports/handlers'
import { advanceImports } from './imports/model'
import { queryHandlers } from './query-handlers'
import { catalogLibraryHandlers } from './catalog-library-handlers'

let session = demoAutoStart ? makeSession() : null
const tenants = new Map<string, DemoTenant>()

export function resetDemo(autoStart = demoAutoStart) {
  session = autoStart ? makeSession() : null
  tenants.set('horizonte', seedTenant('horizonte', false))
  tenants.set('aurora', seedTenant('aurora', true))
}
resetDemo()

const unauthenticated = () => error(401, 'UNAUTHENTICATED', 'Entre na sua conta para continuar.')
const forbidden = () => error(403, 'FORBIDDEN', 'Você não tem permissão para acessar este recurso.')

function company(request: Request, permission?: Permission | readonly Permission[]) {
  if (!session) return unauthenticated()
  const id = request.headers.get('X-Company-Id')
  const membership = session.companies.find((item) => item.id === id)
  if (
    !membership ||
    id !== session.activeCompanyId ||
    (permission &&
      (typeof permission === 'string' ? [permission] : permission).some(
        (item) => !membership.permissions.includes(item),
      ))
  )
    return forbidden()
  const tenant = tenants.get(membership.id)
  if (!tenant) return forbidden()
  advanceImports(tenant)
  return tenant
}

const storeSchema = z.object({
  code: z.string().trim().min(1).max(30),
  name: z.string().trim().min(2).max(120),
  banner: z.string().trim().min(1),
  region: z.string().trim().min(1),
  city: z.string().trim().min(1),
  state: z.string().regex(/^[A-Z]{2}$/),
  format: z.string().trim().min(1),
  salesArea: z.number().finite().positive(),
  owner: z.string().trim().min(1),
  active: z.boolean(),
  notes: z.string().max(500),
})

async function saveStore(request: Request, storeId?: string) {
  const tenant = company(request, 'STORE_MANAGE')
  if (tenant instanceof Response) return tenant
  const result = storeSchema.safeParse(await request.json().catch(() => null))
  if (!result.success) return error(422, 'INVALID_STORE', 'Revise os dados da loja.')
  const stores = tenant.workspace.stores
  const index = stores.findIndex((store) => store.id === storeId)
  if (storeId && index === -1) return error(404, 'STORE_NOT_FOUND', 'Loja não encontrada.')
  if (
    stores.some(
      (store) => store.id !== storeId && normalize(store.code) === normalize(result.data.code),
    )
  ) {
    return error(409, 'DUPLICATE_STORE_CODE', 'Já existe uma loja com esse código ERP.')
  }
  const store: Store = {
    ...result.data,
    id: storeId ?? crypto.randomUUID(),
    clusterIds: stores[index]?.clusterIds ?? [],
  }
  if (storeId) stores[index] = store
  else stores.unshift(store)
  return HttpResponse.json(store, { status: storeId ? 200 : 201 })
}

export const handlers = [
  http.get(route('/auth/session'), async () => {
    await delay(120)
    return session ? HttpResponse.json(session) : unauthenticated()
  }),
  http.post(route('/auth/demo-session'), async () => {
    await delay(180)
    session = makeSession()
    return HttpResponse.json(session)
  }),
  http.post(route('/auth/login'), async ({ request }) => {
    await delay(300)
    const data = z
      .object({ email: z.email(), password: z.string() })
      .safeParse(await request.json().catch(() => null))
    if (!data.success || data.data.password !== demoPassword)
      return error(401, 'INVALID_CREDENTIALS', 'Confira seu e-mail e sua senha.')
    switch (data.data.email.toLowerCase()) {
      case 'bloqueada@demo.prateleira.test':
        return error(423, 'ACCOUNT_LOCKED', 'A conta está bloqueada.')
      case 'mfa@demo.prateleira.test':
        return error(403, 'MFA_REQUIRED', 'Confirme o código de segurança.')
      case 'verificar@demo.prateleira.test':
        return error(403, 'EMAIL_VERIFICATION_REQUIRED', 'Confirme seu e-mail para continuar.')
      case storeUser.email:
        session = makeSession(true)
        break
      case demoUser.email:
        session = makeSession()
        break
      default: {
        const workflow = workflowSession(data.data.email.toLowerCase())
        if (!workflow) return error(401, 'INVALID_CREDENTIALS', 'Confira seu e-mail e sua senha.')
        session = workflow
      }
    }
    return HttpResponse.json(session)
  }),
  http.post(route('/auth/logout'), () => {
    session = null
    return new HttpResponse(null, { status: 204 })
  }),
  http.post(route('/auth/company'), async ({ request }) => {
    await delay(300)
    if (!session) return unauthenticated()
    const body = z
      .object({ companyId: z.string() })
      .safeParse(await request.json().catch(() => null))
    if (!body.success || !session.companies.some((item) => item.id === body.data.companyId))
      return forbidden()
    session = { ...session, activeCompanyId: body.data.companyId }
    return HttpResponse.json(session)
  }),
  http.post(route('/auth/:action'), async ({ request, params }) => {
    await delay(260)
    const parsed = z
      .object({
        email: z.email().optional(),
        code: z.string().optional(),
        token: z.string().optional(),
        password: z.string().optional(),
      })
      .safeParse(await request.json().catch(() => null))
    if (!parsed.success) return error(422, 'INVALID_FORM', 'Revise os dados enviados.')
    const body = parsed.data
    if (params.action === 'forgot-password' && body.email)
      return HttpResponse.json({
        message:
          'Se o e-mail estiver cadastrado, serão enviadas instruções de recuperação pelo serviço de autenticação.',
      })
    if (params.action === 'mfa' && body.code === '123456') {
      session = makeSession()
      return HttpResponse.json({ session })
    }
    if (
      ['reset-password', 'verify-email', 'first-access', 'accept-invite'].includes(
        String(params.action),
      ) &&
      body.token === 'demonstracao'
    ) {
      return HttpResponse.json({
        message: 'Etapa concluída no ambiente de demonstração. Volte ao login para continuar.',
      })
    }
    return error(
      422,
      'INVALID_CHALLENGE',
      'O código ou link de demonstração é inválido ou expirou.',
    )
  }),
  http.get(route('/workspace'), async ({ request }) => {
    const tenant = company(request)
    await delay(120)
    return tenant instanceof Response
      ? tenant
      : HttpResponse.json({
          ...tenant.workspace,
          categories: tenant.categories.map(({ name }) => name),
          activeCategories: tenant.categories
            .filter(({ active }) => active)
            .map(({ name }) => name),
          clusters: tenant.clusters.map(({ id, name }) => ({ id, name })),
        })
  }),
  http.get(route('/dashboard'), async ({ request }) => {
    const tenant = company(request, 'DASHBOARD_VIEW')
    if (tenant instanceof Response) return tenant
    const url = new URL(request.url)
    const days = Number(url.searchParams.get('days'))
    const get = (key: string) => url.searchParams.get(key) ?? undefined
    const filters: DashboardFilters = {
      days: days === 7 || days === 90 ? days : 30,
      region: get('region'),
      banner: get('banner'),
      cluster: get('cluster'),
      category: get('category'),
      owner: get('owner'),
    }
    await delay(180)
    return HttpResponse.json(summarize(tenant, filters, selectedStores(url)))
  }),
  http.get(route('/planograms'), ({ request }) => {
    const tenant = company(request, 'PLANOGRAM_VIEW')
    if (tenant instanceof Response) return tenant
    const url = new URL(request.url)
    const clusterId = url.searchParams.get('clusterId')
    const projectId = url.searchParams.get('projectId')
    if (projectId && company(request, 'PROJECT_VIEW') instanceof Response) return forbidden()
    if (clusterId && company(request, 'CLUSTER_VIEW') instanceof Response) return forbidden()
    const members = clusterId
      ? new Set(
          tenant.workspace.stores
            .filter((item) => item.clusterIds.includes(clusterId))
            .map((item) => item.id),
        )
      : null
    return HttpResponse.json(
      page(
        tenant.planograms.filter(
          (item) =>
            inStores(item.storeIds, url) &&
            (!members || item.storeIds.some((id) => members.has(id))) &&
            (!projectId || item.projectId === projectId) &&
            statusMatches(item.status, url) &&
            matches(`${item.name} ${item.code} ${item.category} ${item.owner}`, url),
        ),
        url,
      ),
    )
  }),
  http.get(route('/planograms/:id'), ({ request, params }) => {
    const tenant = company(request, 'PLANOGRAM_VIEW')
    if (tenant instanceof Response) return tenant
    const item = tenant.planograms.find(
      (row) => row.id === params.id && inStores(row.storeIds, new URL(request.url)),
    )
    return item
      ? HttpResponse.json(item)
      : error(404, 'NOT_FOUND', 'Planograma indisponível no contexto selecionado.')
  }),
  http.get(route('/publications'), ({ request }) => {
    const tenant = company(request, 'PUBLICATION_VIEW')
    if (tenant instanceof Response) return tenant
    const url = new URL(request.url)
    return HttpResponse.json(
      page(
        tenant.publications.filter(
          (item) =>
            inStores(item.storeIds, url) &&
            statusMatches(item.status, url) &&
            matches(`${item.planogram} ${item.owner}`, url),
        ),
        url,
      ),
    )
  }),
  http.get(route('/stores'), ({ request }) => {
    const tenant = company(request, 'STORE_VIEW')
    if (tenant instanceof Response) return tenant
    const url = new URL(request.url)
    const clusterId = url.searchParams.get('clusterId')
    return HttpResponse.json(
      page(
        tenant.workspace.stores.filter(
          (store) =>
            inStores([store.id], url) &&
            matchesParam(store.region, 'region', url) &&
            matchesParam(store.banner, 'banner', url) &&
            (!clusterId || store.clusterIds.includes(clusterId)) &&
            statusMatches(store.active ? 'active' : 'inactive', url) &&
            matches(
              `${store.name} ${store.code} ${store.city} ${store.region} ${store.banner}`,
              url,
            ),
        ),
        url,
      ),
    )
  }),
  http.get(route('/stores/:id'), ({ request, params }) => {
    const tenant = company(request, 'STORE_VIEW')
    if (tenant instanceof Response) return tenant
    const store = tenant.workspace.stores.find(
      (record) => record.id === params.id && inStores([record.id], new URL(request.url)),
    )
    return store
      ? HttpResponse.json(store)
      : error(404, 'STORE_NOT_FOUND', 'Loja indisponível no contexto selecionado.')
  }),
  http.post(route('/stores'), ({ request }) => saveStore(request)),
  http.patch(route('/stores/:id'), ({ request, params }) => saveStore(request, String(params.id))),
  ...operationalHandlers(company),
  ...fixtureHandlers(company),
  ...planningHandlers(company, () => session?.user.name ?? 'Usuário'),
  ...approvalHandlers(company, () => session?.user.name ?? 'Usuário'),
  ...importHandlers(company, () => session?.user.name ?? 'Usuário'),
  ...queryHandlers(company),
  ...catalogLibraryHandlers(company),
  http.get(route('/notifications'), ({ request }) => {
    const tenant = company(request)
    return tenant instanceof Response ? tenant : HttpResponse.json(tenant.notifications)
  }),
  http.patch(route('/notifications/read-all'), ({ request }) => {
    const tenant = company(request)
    if (tenant instanceof Response) return tenant
    tenant.notifications.forEach((item) => {
      item.read = true
    })
    return new HttpResponse(null, { status: 204 })
  }),
  http.patch(route('/notifications/:id/read'), ({ request, params }) => {
    const tenant = company(request)
    if (tenant instanceof Response) return tenant
    const notification = tenant.notifications.find((item) => item.id === params.id)
    if (!notification) return error(404, 'NOT_FOUND', 'Notificação não encontrada.')
    notification.read = true
    return new HttpResponse(null, { status: 204 })
  }),
]
