import { http, HttpResponse } from 'msw'
import { z } from 'zod'
import { imageFileLimit, imagePositions, imageTypeFromName } from '../contracts/catalog-library'
import type { ImagePosition } from '../contracts/catalog-library'
import type { Permission } from '../contracts/workspace'
import type { DemoTenant } from './data'
import { error, matches, matchesParam, normalize, page, route, statusMatches } from './http'
import {
  catalogImage,
  detectImageType,
  imageUsages,
  productImageAssets,
  productImageIds,
} from './catalog-library-data'
import type { StoredCategory, StoredImage } from './catalog-library-data'

type ResolveCompany = (
  request: Request,
  permission?: Permission | readonly Permission[],
) => DemoTenant | Response
const categoryFields = z.object({
  name: z.string().trim().min(1).max(120),
  description: z.string().trim().max(500),
  active: z.boolean(),
})
const imageFields = z.object({
  name: z.string().trim().min(1).max(120),
  altText: z.string().trim().max(200),
  active: z.boolean(),
})
const uploadFields = imageFields.omit({ active: true })
const positionSchema = z.enum(Object.keys(imagePositions) as ImagePosition[])
const imageLinkSchema = z.object({ imageId: z.string().min(1).nullable() })
const status = (active: boolean) => (active ? 'active' : 'inactive')
const imageNotFound = () => error(404, 'IMAGE_NOT_FOUND', 'Imagem não encontrada na empresa ativa.')
const categoryNotFound = () =>
  error(404, 'CATEGORY_NOT_FOUND', 'Categoria não encontrada na empresa ativa.')
const productNotFound = () => error(404, 'PRODUCT_NOT_FOUND', 'Produto não encontrado.')

function categoryView(tenant: DemoTenant, record: StoredCategory) {
  return {
    ...record,
    productCount: tenant.products.filter((product) => product.category === record.name).length,
  }
}

export function catalogLibraryHandlers(company: ResolveCompany) {
  async function saveCategory(request: Request, id?: string) {
    const tenant = company(request, ['CATEGORY_VIEW', 'CATEGORY_MANAGE'])
    if (tenant instanceof Response) return tenant
    const parsed = categoryFields.safeParse(await request.json().catch(() => null))
    if (!parsed.success)
      return error(422, 'INVALID_CATEGORY', 'Revise o nome, a descrição e a situação da categoria.')
    const index = tenant.categories.findIndex((category) => category.id === id)
    if (id && index === -1) return categoryNotFound()
    const { name } = parsed.data
    if (
      tenant.categories.some(
        (category) => category.id !== id && normalize(category.name) === normalize(name),
      )
    ) {
      return error(
        409,
        'DUPLICATE_CATEGORY_NAME',
        'Já existe uma categoria com esse nome na empresa.',
      )
    }
    const updatedAt = new Date().toISOString()
    const record = { ...parsed.data, id: id ?? crypto.randomUUID(), updatedAt }
    const previous = tenant.categories[index]

    if (previous) {
      tenant.categories[index] = record
      if (previous.name !== name) {
        tenant.products = tenant.products.map((product) =>
          product.category === previous.name ? { ...product, category: name, updatedAt } : product,
        )
        tenant.planograms = tenant.planograms.map((planogram) =>
          planogram.category === previous.name ? { ...planogram, category: name } : planogram,
        )
        tenant.projects = tenant.projects.map((project) =>
          project.category === previous.name
            ? { ...project, category: name, updatedAt, revision: project.revision + 1 }
            : project,
        )
        tenant.fixtureAssignments = tenant.fixtureAssignments.map((assignment) =>
          assignment.category === previous.name
            ? { ...assignment, category: name, revision: assignment.revision + 1 }
            : assignment,
        )
      }
    } else tenant.categories.unshift(record)

    return HttpResponse.json(categoryView(tenant, record), { status: previous ? 200 : 201 })
  }

  async function uploadImage(request: Request) {
    const tenant = company(request, ['IMAGE_VIEW', 'IMAGE_MANAGE'])
    if (tenant instanceof Response) return tenant
    const form = await request.formData().catch(() => null)
    const file = form?.get('file')
    if (!file || typeof file === 'string' || !imageTypeFromName(file.name)) {
      return error(415, 'UNSUPPORTED_IMAGE', 'Selecione um arquivo PNG, JPEG ou WebP.')
    }
    if (file.size > imageFileLimit)
      return error(413, 'IMAGE_TOO_LARGE', 'O arquivo de imagem deve ter até 5 MB.')
    const metadata = uploadFields.safeParse({
      name: form?.get('name'),
      altText: form?.get('altText'),
    })
    if (!metadata.success)
      return error(422, 'INVALID_IMAGE_FIELDS', 'Revise o nome e o texto alternativo da imagem.')
    const content = await file.arrayBuffer()
    const mimeType = detectImageType(content)
    if (!mimeType || mimeType !== imageTypeFromName(file.name)) {
      return error(
        415,
        'INVALID_IMAGE_CONTENT',
        'O conteúdo da imagem não corresponde ao formato declarado no arquivo.',
      )
    }

    const timestamp = new Date().toISOString()
    const record: StoredImage = {
      ...metadata.data,
      id: crypto.randomUUID(),
      active: true,
      fileName: file.name,
      mimeType,
      content,
      size: file.size,
      createdAt: timestamp,
      updatedAt: timestamp,
    }
    tenant.images.unshift(record)
    return HttpResponse.json(catalogImage(tenant, record), { status: 201 })
  }

  // Envio em lote (POST /images/by-sku): a imagem entra já vinculada ao produto
  // cujo SKU, ou na falta dele o GTIN, é o campo sku. Mesma ordem de conferência
  // da API; sem produto, nada é gravado.
  async function uploadForProduct(request: Request) {
    const tenant = company(request, ['IMAGE_VIEW', 'IMAGE_MANAGE', 'PRODUCT_VIEW', 'PRODUCT_EDIT'])
    if (tenant instanceof Response) return tenant
    const form = await request.formData().catch(() => null)
    const file = form?.get('file')
    if (!file || typeof file === 'string' || !imageTypeFromName(file.name)) {
      return error(415, 'UNSUPPORTED_IMAGE', 'Selecione um arquivo PNG, JPEG ou WebP.')
    }
    if (file.size > imageFileLimit)
      return error(413, 'IMAGE_TOO_LARGE', 'O arquivo de imagem deve ter até 5 MB.')
    const metadata = uploadFields.safeParse({
      name: form?.get('name'),
      altText: form?.get('altText'),
    })
    if (!metadata.success)
      return error(422, 'INVALID_IMAGE_FIELDS', 'Revise o nome e o texto alternativo da imagem.')
    const sku = form?.get('sku')
    const identifier = typeof sku === 'string' ? sku.trim() : ''
    const position = positionSchema.safeParse(form?.get('position') ?? 'front')
    if (!identifier || [...identifier].length > 40 || !position.success)
      return error(422, 'INVALID_IMAGE_LINK', 'Informe o SKU do produto e uma posição válida.')
    const content = await file.arrayBuffer()
    const mimeType = detectImageType(content)
    if (!mimeType || mimeType !== imageTypeFromName(file.name)) {
      return error(
        415,
        'INVALID_IMAGE_CONTENT',
        'O conteúdo da imagem não corresponde ao formato declarado no arquivo.',
      )
    }
    const key = normalize(identifier)
    const index = [
      tenant.products.findIndex((item) => normalize(item.sku) === key),
      tenant.products.findIndex((item) => item.ean === identifier),
    ].find((found) => found !== -1)
    const product = index === undefined ? undefined : tenant.products[index]
    if (index === undefined || !product) {
      return error(
        404,
        'PRODUCT_NOT_FOUND',
        `Nenhum produto com o SKU ou GTIN ${identifier} na empresa.`,
      )
    }

    const timestamp = new Date().toISOString()
    const record: StoredImage = {
      ...metadata.data,
      id: crypto.randomUUID(),
      active: true,
      fileName: file.name,
      mimeType,
      content,
      size: file.size,
      createdAt: timestamp,
      updatedAt: timestamp,
    }
    const slot = position.data
    const replaced = Boolean(productImageIds(tenant, product)[slot])
    tenant.images.unshift(record)
    const updated = { ...product, updatedAt: timestamp }
    if (slot === 'front') updated.imageId = record.id
    else {
      tenant.extraImageLinks = tenant.extraImageLinks.filter(
        (link) => link.productId !== product.id || link.position !== slot,
      )
      tenant.extraImageLinks.push({ productId: product.id, position: slot, imageId: record.id })
    }
    tenant.products[index] = updated
    return HttpResponse.json(
      {
        image: catalogImage(tenant, record),
        product: { id: product.id, sku: product.sku, name: product.name },
        position: slot,
        replaced,
      },
      { status: 201 },
    )
  }

  async function linkImage(request: Request, id: string, position: string) {
    const tenant = company(request, ['PRODUCT_VIEW', 'PRODUCT_EDIT', 'IMAGE_VIEW'])
    if (tenant instanceof Response) return tenant
    const body = imageLinkSchema.safeParse(await request.json().catch(() => null))
    const view = positionSchema.safeParse(position)
    if (!body.success || !view.success)
      return error(422, 'INVALID_IMAGE_LINK', 'Selecione uma posição e uma imagem válidas.')
    const index = tenant.products.findIndex((product) => product.id === id)
    if (index === -1) return productNotFound()
    const product = tenant.products[index]
    const { imageId } = body.data
    const currentId = productImageIds(tenant, product)[view.data] ?? null
    if (imageId === currentId) return HttpResponse.json(productImageAssets(tenant, product))
    if (imageId && !tenant.images.some((image) => image.id === imageId && image.active)) {
      return error(422, 'IMAGE_UNAVAILABLE', 'Selecione uma imagem ativa da empresa atual.')
    }

    const slot = view.data
    const updated = { ...product, updatedAt: new Date().toISOString() }
    if (slot === 'front') updated.imageId = imageId
    else {
      tenant.extraImageLinks = tenant.extraImageLinks.filter(
        (link) => link.productId !== id || link.position !== slot,
      )
      if (imageId) tenant.extraImageLinks.push({ productId: id, position: slot, imageId })
    }
    tenant.products[index] = updated
    return HttpResponse.json(productImageAssets(tenant, updated))
  }

  return [
    http.get(route('/categories'), ({ request }) => {
      const tenant = company(request, 'CATEGORY_VIEW')
      if (tenant instanceof Response) return tenant
      const url = new URL(request.url)
      const records = tenant.categories
        .filter(
          (item) =>
            matches(`${item.name} ${item.description}`, url) &&
            statusMatches(status(item.active), url),
        )
        .sort((first, second) => first.name.localeCompare(second.name, 'pt-BR'))
      const result = page(records, url)
      return HttpResponse.json({
        ...result,
        items: result.items.map((record) => categoryView(tenant, record)),
      })
    }),
    http.get(route('/categories/:id'), ({ request, params }) => {
      const tenant = company(request, 'CATEGORY_VIEW')
      if (tenant instanceof Response) return tenant
      const category = tenant.categories.find((record) => record.id === params.id)
      return category ? HttpResponse.json(categoryView(tenant, category)) : categoryNotFound()
    }),
    http.post(route('/categories'), ({ request }) => saveCategory(request)),
    http.patch(route('/categories/:id'), ({ request, params }) =>
      saveCategory(request, String(params.id)),
    ),
    http.get(route('/images'), ({ request }) => {
      const tenant = company(request, 'IMAGE_VIEW')
      if (tenant instanceof Response) return tenant
      const url = new URL(request.url)
      const linked = new Set([
        ...tenant.products.map((product) => product.imageId),
        ...tenant.extraImageLinks.map((link) => link.imageId),
      ])
      const records = tenant.images.filter(
        (image) =>
          matches(`${image.name} ${image.fileName} ${image.altText}`, url) &&
          statusMatches(status(image.active), url) &&
          matchesParam(linked.has(image.id) ? 'linked' : 'unused', 'usage', url),
      )
      const result = page(records, url)
      return HttpResponse.json({
        ...result,
        items: result.items.map((record) => catalogImage(tenant, record)),
      })
    }),
    http.post(route('/images/by-sku'), ({ request }) => uploadForProduct(request)),
    http.post(route('/images'), ({ request }) => uploadImage(request)),
    http.get(route('/images/:id'), ({ request, params }) => {
      const tenant = company(request, 'IMAGE_VIEW')
      if (tenant instanceof Response) return tenant
      const image = tenant.images.find((item) => item.id === params.id)
      return image ? HttpResponse.json(catalogImage(tenant, image)) : imageNotFound()
    }),
    http.patch(route('/images/:id'), async ({ request, params }) => {
      const tenant = company(request, ['IMAGE_VIEW', 'IMAGE_MANAGE'])
      if (tenant instanceof Response) return tenant
      const parsed = imageFields.safeParse(await request.json().catch(() => null))
      if (!parsed.success)
        return error(
          422,
          'INVALID_IMAGE_FIELDS',
          'Revise o nome, o texto alternativo e a situação da imagem.',
        )
      const index = tenant.images.findIndex((item) => item.id === params.id)
      if (index === -1) return imageNotFound()
      const image = { ...tenant.images[index], ...parsed.data, updatedAt: new Date().toISOString() }
      tenant.images[index] = image
      return HttpResponse.json(catalogImage(tenant, image))
    }),
    http.get(route('/images/:id/content'), ({ request, params }) => {
      const tenant = company(request, 'IMAGE_VIEW')
      if (tenant instanceof Response) return tenant
      const image = tenant.images.find((item) => item.id === params.id)
      return image
        ? new HttpResponse(image.content, {
            headers: {
              'Content-Type': image.mimeType,
              'Cache-Control': 'private, no-store',
              'X-Content-Type-Options': 'nosniff',
            },
          })
        : imageNotFound()
    }),
    http.get(route('/images/:id/products'), ({ request, params }) => {
      const tenant = company(request, ['IMAGE_VIEW', 'PRODUCT_VIEW'])
      if (tenant instanceof Response) return tenant
      const id = String(params.id)
      if (!tenant.images.some((image) => image.id === id)) return imageNotFound()
      const url = new URL(request.url)
      return HttpResponse.json(
        page(
          imageUsages(tenant, id).filter((usage) =>
            matches(`${usage.sku} ${usage.productName}`, url),
          ),
          url,
        ),
      )
    }),
    http.get(route('/products/:id/images'), ({ request, params }) => {
      const tenant = company(request, ['PRODUCT_VIEW', 'IMAGE_VIEW'])
      if (tenant instanceof Response) return tenant
      const product = tenant.products.find((item) => item.id === params.id)
      return product ? HttpResponse.json(productImageAssets(tenant, product)) : productNotFound()
    }),
    http.patch(route('/products/:id/images/:position'), ({ request, params }) =>
      linkImage(request, String(params.id), String(params.position)),
    ),
  ]
}
