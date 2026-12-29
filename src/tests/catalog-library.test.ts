// @vitest-environment node
import { setupServer } from 'msw/node'
import { afterAll, beforeAll, beforeEach, describe, expect, it, vi } from 'vitest'
import { handlers, resetDemo } from '../mocks/handlers'
import { authApi } from '../services/api/auth'
import { skuFromFileName } from '../contracts/catalog-library'
import { libraryApi } from '../services/api/catalog-library'
import { importsApi } from '../services/api/imports'
import { operationsApi } from '../services/api/operations'
import { queriesApi } from '../services/api/queries'
import { workspaceApi } from '../services/api/workspace'

const server = setupServer(...handlers)
const scope = { companyId: 'horizonte' }
const paging = { page: 1, pageSize: 100 }
const png = Buffer.from(
  'iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR4nGPQSnP5DwADZgHU8mu8OwAAAABJRU5ErkJggg==',
  'base64',
)
const testImage = () => new File([png], 'embalagem.png', { type: 'image/png' })
const imageFields = { name: 'Embalagem de teste', altText: 'Frente da embalagem' }
const productId = 'horizonte-produto-101'

beforeAll(() => {
  vi.stubGlobal('window', { location: { origin: 'http://localhost' } })
  server.listen({ onUnhandledRequest: 'error' })
})
beforeEach(() => resetDemo(true))
afterAll(() => {
  server.close()
  vi.unstubAllGlobals()
})

describe('manutenção de categorias', () => {
  it('cria categorias, evita duplicidade por nome e disponibiliza a categoria ativa no cadastro', async () => {
    const fields = {
      name: 'Bebidas artesanais',
      description: 'Bebidas da linha artesanal',
      active: true,
    }
    const created = await libraryApi.saveCategory(scope, fields)
    expect(created).toMatchObject({ name: fields.name, productCount: 0 })
    expect((await workspaceApi.context(scope)).activeCategories).toContain(fields.name)
    expect((await libraryApi.categories(scope, { ...paging, search: 'artesanais' })).items).toEqual(
      [created],
    )
    await expect(
      libraryApi.saveCategory(scope, { ...fields, name: '  BEBIDAS ARTESANAIS ' }),
    ).rejects.toMatchObject({ status: 409, code: 'DUPLICATE_CATEGORY_NAME' })
  })

  it('reflete a renomeação e preserva os vínculos após inativar', async () => {
    const current = (await libraryApi.categories(scope, { ...paging, search: 'Refrigerantes' }))
      .items[0]
    const renamed = await libraryApi.saveCategory(
      scope,
      { name: 'Bebidas com gás', description: '', active: true },
      current.id,
    )
    const product = await operationsApi.product(scope, productId)
    expect(product.category).toBe(renamed.name)
    const query = await queriesApi.run(scope, {
      source: 'products',
      columns: ['sku', 'category'],
      filters: { category: renamed.name },
      sort: { column: 'sku', direction: 'asc' },
      ...paging,
    })
    expect(query.total).toBe(current.productCount)
    expect(query.items.every((item) => item.values.category === renamed.name)).toBe(true)
    const planograms = await workspaceApi.planograms(scope, { ...paging })
    expect(planograms.items.some((item) => item.category === renamed.name)).toBe(true)
    expect(planograms.items.some((item) => item.category === current.name)).toBe(false)

    await libraryApi.saveCategory(scope, { ...renamed, active: false }, current.id)
    const workspace = await workspaceApi.context(scope)
    expect(workspace.categories).toContain(renamed.name)
    expect(workspace.activeCategories).not.toContain(renamed.name)
    expect((await libraryApi.category(scope, current.id)).productCount).toBe(current.productCount)
    await expect(
      operationsApi.saveProduct(scope, { ...product, sku: 'PRODUTO-NOVO', ean: null }),
    ).rejects.toMatchObject({ status: 422, code: 'INVALID_PRODUCT_CATEGORY' })
    expect(
      (await operationsApi.saveProduct(scope, { ...product, name: 'Cola atualizada' }, productId))
        .category,
    ).toBe(renamed.name)
    await libraryApi.saveCategory(scope, { ...renamed, active: true }, current.id)
    expect((await workspaceApi.context(scope)).activeCategories).toContain(renamed.name)
  })

  it('aplica as regras de categoria inativa também na importação CSV', async () => {
    const [category] = (await libraryApi.categories(scope, { ...paging, search: 'Refrigerantes' }))
      .items
    await libraryApi.saveCategory(scope, { ...category, active: false }, category.id)
    const file = new File(
      [
        'SKU;Nome;Categoria;Marca;Fornecedor\n010001;Cola revisada;Refrigerantes;Marca;Fornecedor\n010099;Outra cola;Refrigerantes;Marca;Fornecedor',
      ],
      'categorias.csv',
      { type: 'text/csv' },
    )
    const job = await importsApi.upload(scope, file, {
      delimiter: ';',
      decimal: ',',
      encoding: 'utf-8',
    })
    const validated = await importsApi.validate(scope, job.id, job.suggestedMapping)
    expect(validated.validation).toMatchObject({ updated: 1, inserted: 0, invalid: 1 })
  })
})

describe('biblioteca de imagens e vínculos', () => {
  it('serve o binário, vincula posições independentes e preserva a imagem frontal ao salvar metadados', async () => {
    const image = await libraryApi.upload(scope, testImage(), imageFields)
    expect(image).toMatchObject({ mimeType: 'image/png', productCount: 0 })
    const blob = await libraryApi.content(scope, image.id, 'thumbnail')
    expect(blob.type).toBe('image/png')
    expect(Buffer.from(await blob.arrayBuffer())).toEqual(png)
    await libraryApi.linkImage(scope, productId, 'front', image.id)
    await libraryApi.linkImage(scope, productId, 'side', image.id)
    expect((await libraryApi.productImages(scope, productId)).map((item) => item.position)).toEqual(
      ['front', 'side'],
    )
    expect((await libraryApi.imageUsages(scope, image.id, paging)).items).toEqual([
      {
        productId,
        sku: '010001',
        productName: 'Cola original 350 ml',
        positions: ['front', 'side'],
      },
    ])
    expect((await libraryApi.image(scope, image.id)).productCount).toBe(1)
    const product = await operationsApi.product(scope, productId)
    expect(product.imageId).toBe(image.id)
    expect(
      (
        await operationsApi.saveProduct(
          scope,
          { ...product, name: 'Cola alterada', imageId: undefined },
          productId,
        )
      ).imageId,
    ).toBe(image.id)

    await libraryApi.linkImage(scope, productId, 'front', null)
    expect((await operationsApi.product(scope, productId)).imageId).toBeNull()
    expect((await libraryApi.imageUsages(scope, image.id, paging)).items[0].positions).toEqual([
      'side',
    ])
    expect(
      (
        await operationsApi.products(scope, {
          ...paging,
          identifier: product.ean ?? '',
          image: 'missing',
        })
      ).items[0].id,
    ).toBe(productId)
  })

  it('permite substituir uma posição e arquivar sem romper vínculos existentes', async () => {
    const image = await libraryApi.upload(scope, testImage(), imageFields)
    const replacement = await libraryApi.upload(scope, testImage(), {
      ...imageFields,
      name: 'Outra embalagem',
    })
    await libraryApi.linkImage(scope, productId, 'front', image.id)
    await libraryApi.linkImage(scope, productId, 'front', replacement.id)
    expect((await libraryApi.image(scope, image.id)).productCount).toBe(0)
    await libraryApi.saveImage(scope, replacement.id, { ...imageFields, active: false })
    expect((await libraryApi.productImages(scope, productId))[0].image).toMatchObject({
      id: replacement.id,
      active: false,
    })
    await expect(
      libraryApi.linkImage(scope, productId, 'top', replacement.id),
    ).rejects.toMatchObject({ status: 422, code: 'IMAGE_UNAVAILABLE' })
    expect(
      (await libraryApi.images(scope, { ...paging, usage: 'unused' })).items.map((item) => item.id),
    ).toEqual([image.id])
  })

  it('envia pelo SKU do nome do arquivo e vincula na mesma operação, como a API', async () => {
    const file = (name: string) => new File([png], name, { type: 'image/png' })
    const sent = await libraryApi.uploadForProduct(scope, file('010001.png'), {
      sku: skuFromFileName('010001.png'),
      position: 'front',
      name: '010001',
    })
    expect(sent).toMatchObject({
      product: { id: productId, sku: '010001', name: 'Cola original 350 ml' },
      position: 'front',
      replaced: false,
      image: { name: '010001', productCount: 1 },
    })
    expect((await libraryApi.productImages(scope, productId))[0].image.id).toBe(sent.image.id)

    const again = await libraryApi.uploadForProduct(scope, file('010001.png'), {
      sku: ' 010001 ',
      position: 'front',
      name: '010001',
    })
    expect(again.replaced).toBe(true)
    expect((await libraryApi.image(scope, sent.image.id)).productCount).toBe(0)

    const byGtin = await libraryApi.uploadForProduct(scope, file('2000000001029.png'), {
      sku: '2000000001029',
      position: 'side',
      name: '2000000001029',
    })
    expect(byGtin.product.id).toBe('horizonte-produto-102')

    const total = (await libraryApi.images(scope, paging)).total
    await expect(
      libraryApi.uploadForProduct(scope, file('999999.png'), {
        sku: '999999',
        position: 'front',
        name: '999999',
      }),
    ).rejects.toMatchObject({ status: 404, code: 'PRODUCT_NOT_FOUND' })
    await expect(
      libraryApi.uploadForProduct(scope, file('vazio.png'), {
        sku: '  ',
        position: 'front',
        name: 'vazio',
      }),
    ).rejects.toMatchObject({ status: 422, code: 'INVALID_IMAGE_LINK' })
    expect((await libraryApi.images(scope, paging)).total).toBe(total)
    expect(skuFromFileName(' 000070 .webp')).toBe('000070')
  })

  it('rejeita um arquivo disfarçado e protege binários e mutações por empresa e permissão', async () => {
    await expect(
      libraryApi.upload(
        scope,
        new File(['<svg></svg>'], 'imagem.png', { type: 'image/png' }),
        imageFields,
      ),
    ).rejects.toMatchObject({ status: 415 })
    const image = await libraryApi.upload(scope, testImage(), imageFields)
    await authApi.switchCompany('aurora')
    const other = { companyId: 'aurora' }
    await expect(libraryApi.content(other, image.id, 'original')).rejects.toMatchObject({
      status: 404,
    })
    await expect(libraryApi.content(scope, image.id, 'original')).rejects.toMatchObject({
      status: 403,
    })
    await expect(libraryApi.upload(other, testImage(), imageFields)).rejects.toMatchObject({
      status: 403,
    })
    await expect(
      libraryApi.linkImage(other, 'aurora-produto-101', 'front', image.id),
    ).rejects.toMatchObject({ status: 403 })
    await expect(
      libraryApi.saveCategory(other, { name: 'Nova', description: '', active: true }),
    ).rejects.toMatchObject({ status: 403 })
  })
})
