import { http, HttpResponse } from 'msw'
import { z } from 'zod'
import { draftViewPermissions } from '../contracts/planning'
import type {
  DraftCreate,
  DraftDocument,
  DraftEquipment,
  Placement,
  PlanogramDraft,
} from '../contracts/planning'
import {
  draftCreateSchema,
  draftDuplicateSchema,
  draftRevisionSchema,
  draftWriteSchema,
  projectFieldsSchema,
} from '../contracts/planning-validation'
import type { Permission, Planogram } from '../contracts/workspace'
import { layoutIssue, shelfIndex } from '../engine/planogram'
import { defaultModules, draftGeometryError } from '../engine/fixture-geometry'
import { allowsCategory } from './catalog-library-data'
import type { DemoTenant } from './data'
import { fixtureGeometry } from './fixture-handlers'
import { error, inStores, matches, normalize, page, route, statusMatches } from './http'

type ResolveCompany = (
  request: Request,
  permission: Permission | readonly Permission[],
) => DemoTenant | Response
const projectPermissions = ['PROJECT_VIEW', 'STORE_VIEW'] as const
const projectUpdate = projectFieldsSchema.extend({ revision: z.number().int().positive() })

function projectInScope(tenant: DemoTenant, id: string, request: Request) {
  return tenant.projects.find(
    (item) => item.id === id && inStores(item.storeIds, new URL(request.url)),
  )
}

export function draftInScope(
  tenant: DemoTenant,
  id: string,
  request: Request,
): PlanogramDraft | null {
  const document = tenant.drafts.get(id)
  const planogram = tenant.planograms.find((item) => item.id === id)
  const project = tenant.projects.find((item) => item.id === planogram?.projectId)
  if (
    !document ||
    !planogram ||
    (planogram.projectId && !project) ||
    !inStores([document.storeId], new URL(request.url))
  )
    return null
  return { document, planogram, projectStatus: project?.status }
}

const projectUnavailable = () =>
  error(404, 'PROJECT_NOT_FOUND', 'Projeto indisponível no contexto selecionado.')
const draftUnavailable = () =>
  error(404, 'DRAFT_NOT_FOUND', 'Rascunho indisponível no contexto selecionado.')

const referenceUnavailable = () =>
  error(404, 'REFERENCE_NOT_FOUND', 'O planograma de referência está indisponível nesta loja.')
const staleDraft = () =>
  error(409, 'STALE_DRAFT', 'O planograma mudou. Atualize a página para obter a revisão atual.')

function copyLayout(reference: DraftDocument) {
  const { equipment, placements, storeId, revision } = structuredClone(reference)
  return {
    equipment: {
      name: 'Estrutura do planograma',
      geometry: { ...equipment.geometry, revision: crypto.randomUUID() },
    },
    placements: placements.map((item) => ({ ...item, id: crypto.randomUUID() })),
    storeId,
    revision,
  }
}

function nextCode(tenant: DemoTenant) {
  return `PL-R${String(tenant.nextDraftNumber++).padStart(4, '0')}`
}

function productCategories(tenant: DemoTenant) {
  const active = new Set(tenant.categories.filter((item) => item.active).map((item) => item.name))
  const names = tenant.products
    .filter((item) => item.active && active.has(item.category))
    .map((item) => item.category)
  return [...new Set(names)].sort((left, right) => left.localeCompare(right, 'pt-BR'))
}

function hasShelves(document: DraftDocument | undefined) {
  return document?.equipment.geometry.modules.some((module) => module.shelves.length > 0)
}

function assignedEquipment(tenant: DemoTenant, storeId: string, assignmentId: string) {
  const allocation = tenant.fixtureAssignments.find(
    (item) => item.id === assignmentId && item.storeId === storeId && item.active,
  )
  const fixture = tenant.fixtures.find((item) => item.id === allocation?.fixtureId && item.active)
  if (!fixture || !allocation)
    return error(422, 'INVALID_DRAFT_EQUIPMENT', 'Selecione uma alocação ativa da loja.')
  const geometry = fixtureGeometry(tenant, fixture)
  if (!geometry.configured || !geometry.modules.some((module) => module.shelves.length))
    return error(
      422,
      'INVALID_DRAFT_EQUIPMENT',
      'O equipamento precisa de geometria configurada com prateleiras.',
    )
  return {
    category: allocation.category || 'Sem categoria',
    equipment: {
      fixtureId: fixture.id,
      assignmentId,
      name: fixture.name,
      aisle: allocation.aisle,
      position: allocation.position,
      geometry: structuredClone({
        revision: geometry.revision,
        dimensions: geometry.dimensions,
        modules: geometry.modules,
      }),
    },
    placements: [],
  }
}

export function planningHandlers(company: ResolveCompany, currentUser: () => string) {
  function createLayout(
    tenant: DemoTenant,
    fields: DraftCreate,
    request: Request,
  ):
    | {
        equipment: DraftEquipment
        placements: Placement[]
        category: string
        source?: DraftDocument['source']
      }
    | Response {
    if (!fields.origin) {
      if (company(request, 'FIXTURE_VIEW') instanceof Response)
        return error(403, 'FORBIDDEN', 'Você não tem acesso à alocação.')
      return assignedEquipment(tenant, fields.storeId, fields.assignmentId)
    }

    const { category, origin } = fields
    if (!productCategories(tenant).includes(category))
      return error(
        422,
        'INVALID_DRAFT_CATEGORY',
        'Selecione uma categoria dos produtos disponíveis.',
      )
    if (origin.kind === 'blank') {
      const dimensions = { width: 1300, height: 1800, depth: 450 }
      return {
        category,
        placements: [],
        equipment: {
          name: 'Estrutura do planograma',
          geometry: {
            revision: crypto.randomUUID(),
            dimensions,
            modules: defaultModules({ id: crypto.randomUUID(), dimensions, shelfCount: 5 }),
          },
        },
      }
    }

    const reference = draftInScope(tenant, origin.planogramId, request)
    if (
      !reference ||
      reference.document.storeId !== origin.storeId ||
      reference.planogram.category !== category ||
      !hasShelves(reference.document) ||
      !tenant.workspace.stores.some((store) => store.id === origin.storeId && store.active)
    )
      return referenceUnavailable()
    if (reference.planogram.projectId && company(request, 'PROJECT_VIEW') instanceof Response)
      return referenceUnavailable()
    if (reference.document.revision !== origin.revision)
      return error(
        409,
        'STALE_REFERENCE',
        'O planograma de referência mudou. Atualize a lista e selecione a revisão atual.',
      )
    const { equipment, placements } = copyLayout(reference.document)
    return { category, equipment, placements, source: origin }
  }

  async function saveProject(request: Request, id?: string) {
    const payload: unknown = await request.json().catch(() => null)
    const tenant = company(request, [...projectPermissions, 'PROJECT_MANAGE'])
    if (tenant instanceof Response) return tenant
    const current = id ? projectInScope(tenant, id, request) : undefined
    if (id && !current) return projectUnavailable()
    const parsed = (id ? projectUpdate : projectFieldsSchema).safeParse(payload)
    if (!parsed.success)
      return error(
        422,
        'INVALID_PROJECT',
        'Revise os dados, os responsáveis e as lojas do projeto.',
      )
    if (current && (!('revision' in parsed.data) || parsed.data.revision !== current.revision))
      return error(
        409,
        'STALE_PROJECT',
        'O projeto foi alterado. Reabra o cadastro para obter a versão atual.',
      )
    const fields = parsed.data
    const storeIds = [...new Set(fields.storeIds)]
    const clusterIds = [...new Set(fields.clusterIds)]
    const owners = [...new Set(fields.owners)]
    const clustersChanged =
      clusterIds.length !== (current?.clusterIds.length ?? 0) ||
      clusterIds.some((clusterId) => !current?.clusterIds.includes(clusterId))
    if (clustersChanged && company(request, 'CLUSTER_VIEW') instanceof Response)
      return error(403, 'FORBIDDEN', 'Você não tem permissão para vincular clusters.')
    if (
      storeIds.some(
        (storeId) =>
          !tenant.workspace.stores.some(
            (store) =>
              store.id === storeId && (store.active || current?.storeIds.includes(storeId)),
          ),
      ) ||
      clusterIds.some(
        (clusterId) => !tenant.clusters.some((cluster) => cluster.id === clusterId),
      ) ||
      owners.some((owner) => !tenant.workspace.owners.includes(owner)) ||
      !allowsCategory(
        tenant.categories.find((category) => category.name === fields.category),
        current?.category,
      )
    )
      return error(
        422,
        'INVALID_PROJECT_REFERENCES',
        'Selecione lojas, responsáveis, categoria e clusters disponíveis na empresa.',
      )
    if (fields.startDate && fields.dueDate && fields.dueDate < fields.startDate)
      return error(
        422,
        'INVALID_PROJECT_DATES',
        'O prazo deve ser igual ou posterior à data de início.',
      )
    if (
      current &&
      tenant.planograms.some(
        (item) =>
          item.projectId === id && item.storeIds.some((storeId) => !storeIds.includes(storeId)),
      )
    )
      return error(
        422,
        'PROJECT_STORE_IN_USE',
        'Mantenha as lojas com planogramas vinculados a este projeto.',
      )
    if (
      tenant.projects.some(
        (item) => item.id !== id && normalize(item.name) === normalize(fields.name),
      )
    )
      return error(409, 'DUPLICATE_PROJECT', 'Já existe um projeto com esse nome.')

    const record = {
      ...fields,
      storeIds,
      clusterIds,
      owners,
      id: id ?? crypto.randomUUID(),
      revision: (current?.revision ?? 0) + 1,
      updatedAt: new Date().toISOString(),
    }
    if (current) tenant.projects[tenant.projects.indexOf(current)] = record
    else tenant.projects.unshift(record)
    return HttpResponse.json(record, { status: current ? 200 : 201 })
  }

  async function createDraft(request: Request) {
    const payload: unknown = await request.json().catch(() => null)
    const tenant = company(request, [...draftViewPermissions, 'PLANOGRAM_CREATE'])
    if (tenant instanceof Response) return tenant
    const parsed = draftCreateSchema.safeParse(payload)
    if (!parsed.success)
      return error(422, 'INVALID_DRAFT', 'Revise o nome, a loja e a origem do rascunho.')
    const { name, projectId, storeId } = parsed.data
    if (projectId && company(request, 'PROJECT_VIEW') instanceof Response)
      return error(403, 'FORBIDDEN', 'Você não tem permissão para vincular um projeto.')
    const project = projectId ? projectInScope(tenant, projectId, request) : undefined
    if (projectId && !project) return projectUnavailable()
    if (project?.status === 'archived')
      return error(422, 'PROJECT_ARCHIVED', 'Reative o projeto para criar um planograma.')
    if (
      (project && !project.storeIds.includes(storeId)) ||
      !inStores([storeId], new URL(request.url)) ||
      !tenant.workspace.stores.some((store) => store.id === storeId && store.active)
    )
      return error(
        422,
        'INVALID_DRAFT_STORE',
        project
          ? 'Selecione uma loja ativa e vinculada ao projeto.'
          : 'Selecione uma loja ativa do contexto selecionado.',
      )
    const layout = createLayout(tenant, parsed.data, request)
    if (layout instanceof Response) return layout

    const planogram: Planogram = {
      id: crypto.randomUUID(),
      code: nextCode(tenant),
      name,
      projectId,
      hasDocument: true,
      storeIds: [storeId],
      category: parsed.data.category ?? project?.category ?? layout.category,
      owner: project?.owners[0] ?? currentUser(),
      version: 1,
      status: 'draft',
      updatedAt: new Date().toISOString(),
    }
    const document: DraftDocument = {
      schemaVersion: 1,
      units: 'mm',
      revision: 1,
      storeId,
      equipment: layout.equipment,
      placements: layout.placements,
      source: layout.source,
    }
    tenant.planograms.unshift(planogram)
    tenant.drafts.set(planogram.id, document)
    return HttpResponse.json(
      { planogram, document, projectStatus: project?.status },
      { status: 201 },
    )
  }

  async function manageDraft(
    request: Request,
    id: string,
    action: 'duplicate' | 'reopen' | 'delete',
  ) {
    const permission = {
      duplicate: 'PLANOGRAM_CREATE',
      reopen: 'PLANOGRAM_EDIT',
      delete: 'PLANOGRAM_DELETE',
    } as const
    const tenant = company(request, [...draftViewPermissions, permission[action]])
    if (tenant instanceof Response) return tenant
    const payload: unknown =
      action === 'delete'
        ? { revision: Number(new URL(request.url).searchParams.get('revision')) }
        : await request.json().catch(() => null)
    const input = draftRevisionSchema.safeParse(payload)
    if (!input.success)
      return error(422, 'INVALID_DRAFT', 'Revise os dados e a revisão do planograma.')
    const current = draftInScope(tenant, id, request)
    if (!current) return draftUnavailable()
    const { planogram, document, projectStatus } = current
    if (planogram.projectId && company(request, 'PROJECT_VIEW') instanceof Response)
      return error(403, 'FORBIDDEN', 'Você não tem acesso ao projeto deste rascunho.')
    if (input.data.revision !== document.revision) return staleDraft()
    const updatedAt = new Date().toISOString()

    if (action === 'duplicate') {
      const duplicate = draftDuplicateSchema.safeParse(payload)
      if (!duplicate.success) return error(422, 'INVALID_DRAFT', 'Informe o nome da cópia.')
      if (!tenant.workspace.stores.some((store) => store.id === document.storeId && store.active))
        return error(422, 'INVALID_DRAFT_STORE', 'A loja precisa estar ativa para receber a cópia.')
      const { equipment, placements, storeId } = copyLayout(document)
      const copy: Planogram = {
        id: crypto.randomUUID(),
        code: nextCode(tenant),
        name: duplicate.data.name,
        category: planogram.category,
        owner: currentUser(),
        version: 1,
        status: 'draft',
        storeIds: [storeId],
        hasDocument: true,
        updatedAt,
      }
      const copied: DraftDocument = {
        schemaVersion: 1,
        units: 'mm',
        revision: 1,
        storeId,
        equipment,
        placements,
        source: { kind: 'copy', storeId, planogramId: id, revision: document.revision },
      }
      tenant.planograms.unshift(copy)
      tenant.drafts.set(copy.id, copied)
      return HttpResponse.json({ planogram: copy, document: copied }, { status: 201 })
    }

    if (projectStatus === 'archived' || tenant.publications.some((item) => item.planogramId === id))
      return error(
        409,
        'DRAFT_READ_ONLY',
        'A publicação ou o projeto arquivado bloqueia esta operação.',
      )
    const index = tenant.planograms.indexOf(planogram)
    if (action === 'reopen' && planogram.status === 'approved') {
      const reopened = {
        ...planogram,
        status: 'draft' as const,
        version: planogram.version + 1,
        updatedAt,
      }
      const nextDocument = { ...document, revision: document.revision + 1 }
      tenant.planograms[index] = reopened
      tenant.drafts.set(id, nextDocument)
      return HttpResponse.json({ planogram: reopened, document: nextDocument, projectStatus })
    }
    if (action === 'delete' && (planogram.status === 'draft' || planogram.status === 'approved')) {
      tenant.planograms.splice(index, 1)
      tenant.drafts.delete(id)
      return new HttpResponse(null, { status: 204 })
    }
    return error(409, 'DRAFT_READ_ONLY', 'O status atual do planograma bloqueia esta operação.')
  }

  async function saveDraft(request: Request, id: string) {
    const payload: unknown = await request.json().catch(() => null)
    const tenant = company(request, [...draftViewPermissions, 'PLANOGRAM_EDIT'])
    if (tenant instanceof Response) return tenant
    const current = draftInScope(tenant, id, request)
    if (!current) return draftUnavailable()
    if (current.planogram.projectId && company(request, 'PROJECT_VIEW') instanceof Response)
      return error(403, 'FORBIDDEN', 'Você não tem acesso ao projeto deste rascunho.')
    if (current.projectStatus === 'archived' || current.planogram.status !== 'draft')
      return error(422, 'DRAFT_READ_ONLY', 'Este rascunho está disponível para consulta.')
    const parsed = draftWriteSchema.safeParse(payload)
    if (!parsed.success)
      return error(422, 'INVALID_DRAFT', 'Revise as posições e quantidades das exposições.')
    if (parsed.data.revision !== current.document.revision)
      return error(
        409,
        'STALE_DRAFT',
        'O rascunho mudou. Carregue a versão atual antes de salvar novamente.',
      )

    const items = new Map(tenant.products.map((item) => [item.id, item]))
    const previous = new Map(current.document.placements.map((item) => [item.id, item]))
    const placements: Placement[] = []
    for (const { copiedFrom, ...fields } of parsed.data.placements) {
      const saved = previous.get(fields.id) ?? (copiedFrom ? previous.get(copiedFrom) : undefined)
      if (saved?.productId === fields.productId) {
        placements.push({ ...fields, product: saved.product })
        continue
      }
      const item = items.get(fields.productId)
      if (!item?.active || !item.dimensions)
        return error(422, 'PRODUCT_UNAVAILABLE', 'Use produtos ativos com dimensões cadastradas.')
      placements.push({
        ...fields,
        product: { sku: item.sku, name: item.name, dimensions: { ...item.dimensions } },
      })
    }
    const currentEquipment = current.document.equipment
    const nextGeometry = parsed.data.geometry
    if (nextGeometry) {
      const issue = draftGeometryError(nextGeometry.dimensions, nextGeometry.modules)
      if (issue) return error(422, 'INVALID_DRAFT_GEOMETRY', issue)
    }
    const equipment = nextGeometry
      ? { ...currentEquipment, geometry: { ...nextGeometry, revision: crypto.randomUUID() } }
      : currentEquipment
    const issue = layoutIssue(shelfIndex(equipment.geometry.modules), placements)
    if (issue) return error(422, 'INVALID_DRAFT_LAYOUT', issue)
    const document = {
      ...current.document,
      revision: current.document.revision + 1,
      equipment,
      placements,
    }
    const planogram = { ...current.planogram, updatedAt: new Date().toISOString() }
    tenant.drafts.set(id, document)
    tenant.planograms[tenant.planograms.indexOf(current.planogram)] = planogram
    return HttpResponse.json({ document, planogram, projectStatus: current.projectStatus })
  }

  return [
    http.get(route('/planogram-categories'), ({ request }) => {
      const tenant = company(request, draftViewPermissions)
      return tenant instanceof Response ? tenant : HttpResponse.json(productCategories(tenant))
    }),
    http.get(route('/stores/:id/planogram-references'), ({ request, params }) => {
      const tenant = company(request, draftViewPermissions)
      if (tenant instanceof Response) return tenant
      const url = new URL(request.url)
      const id = String(params.id)
      const category = url.searchParams.get('category')
      if (
        !inStores([id], url) ||
        !tenant.workspace.stores.some((item) => item.id === id && item.active)
      )
        return referenceUnavailable()
      if (!category || !productCategories(tenant).includes(category))
        return error(
          422,
          'INVALID_DRAFT_CATEGORY',
          'Selecione uma categoria dos produtos disponíveis.',
        )
      const canViewProjects = !(company(request, 'PROJECT_VIEW') instanceof Response)
      const references = tenant.planograms
        .flatMap((item) => {
          if (item.category !== category || (item.projectId && !canViewProjects)) return []
          const document = tenant.drafts.get(item.id)
          if (document?.storeId !== id || !hasShelves(document)) return []
          return [
            {
              id: item.id,
              name: item.name,
              code: item.code,
              updatedAt: item.updatedAt,
              revision: document.revision,
            },
          ]
        })
        .sort(
          (left, right) =>
            right.updatedAt.localeCompare(left.updatedAt) || left.code.localeCompare(right.code),
        )
      return HttpResponse.json(page(references, url))
    }),
    http.get(route('/projects'), ({ request }) => {
      const tenant = company(request, projectPermissions)
      if (tenant instanceof Response) return tenant
      const url = new URL(request.url)
      return HttpResponse.json(
        page(
          tenant.projects.filter(
            (item) =>
              inStores(item.storeIds, url) &&
              statusMatches(item.status, url) &&
              matches(`${item.name} ${item.category} ${item.owners.join(' ')}`, url),
          ),
          url,
        ),
      )
    }),
    http.get(route('/projects/:id'), ({ request, params }) => {
      const tenant = company(request, projectPermissions)
      if (tenant instanceof Response) return tenant
      const project = projectInScope(tenant, String(params.id), request)
      return project ? HttpResponse.json(project) : projectUnavailable()
    }),
    http.post(route('/projects'), ({ request }) => saveProject(request)),
    http.patch(route('/projects/:id'), ({ request, params }) =>
      saveProject(request, String(params.id)),
    ),
    http.post(route('/planograms'), ({ request }) => createDraft(request)),
    http.post(route('/planograms/:id/duplicate'), ({ request, params }) =>
      manageDraft(request, String(params.id), 'duplicate'),
    ),
    http.post(route('/planograms/:id/reopen'), ({ request, params }) =>
      manageDraft(request, String(params.id), 'reopen'),
    ),
    http.delete(route('/planograms/:id'), ({ request, params }) =>
      manageDraft(request, String(params.id), 'delete'),
    ),
    http.get(route('/planograms/:id/draft'), ({ request, params }) => {
      const tenant = company(request, draftViewPermissions)
      if (tenant instanceof Response) return tenant
      const draft = draftInScope(tenant, String(params.id), request)
      if (draft?.planogram.projectId && company(request, 'PROJECT_VIEW') instanceof Response)
        return error(403, 'FORBIDDEN', 'Você não tem acesso ao projeto deste rascunho.')
      return draft ? HttpResponse.json(draft) : draftUnavailable()
    }),
    http.put(route('/planograms/:id/draft'), ({ request, params }) =>
      saveDraft(request, String(params.id)),
    ),
  ]
}
