import { imagePositions } from '../contracts/catalog-library'
import type {
  CatalogImage,
  Category,
  ImageMimeType,
  ImagePosition,
  ImageUsage,
  ProductImage,
} from '../contracts/catalog-library'
import type { Product } from '../contracts/operations'
import type { DemoTenant } from './data'

export type StoredCategory = Omit<Category, 'productCount'>
export type StoredImage = Omit<CatalogImage, 'productCount'> & { content: ArrayBuffer }
export interface ExtraImageLink {
  productId: string
  imageId: string
  position: Exclude<ImagePosition, 'front'>
}

export function allowsCategory(category: StoredCategory | undefined, currentName?: string) {
  return Boolean(category && (category.active || category.name === currentName))
}

export function productImageIds(
  tenant: DemoTenant,
  product: Product,
): Partial<Record<ImagePosition, string>> {
  const links: Partial<Record<ImagePosition, string>> = product.imageId
    ? { front: product.imageId }
    : {}
  for (const link of tenant.extraImageLinks)
    if (link.productId === product.id) links[link.position] = link.imageId
  return links
}

export function imageUsages(tenant: DemoTenant, imageId: string): ImageUsage[] {
  const products = new Map(tenant.products.map((product) => [product.id, product]))
  const usages = new Map<string, ImageUsage>()
  function add(product: Product, position: ImagePosition) {
    const usage = usages.get(product.id)
    if (usage) usage.positions.push(position)
    else
      usages.set(product.id, {
        productId: product.id,
        sku: product.sku,
        productName: product.name,
        positions: [position],
      })
  }
  for (const product of tenant.products) if (product.imageId === imageId) add(product, 'front')
  for (const link of tenant.extraImageLinks) {
    const product = products.get(link.productId)
    if (link.imageId === imageId && product) add(product, link.position)
  }
  return [...usages.values()].sort((first, second) => first.sku.localeCompare(second.sku, 'pt-BR'))
}

export function catalogImage(tenant: DemoTenant, stored: StoredImage): CatalogImage {
  return {
    id: stored.id,
    name: stored.name,
    altText: stored.altText,
    active: stored.active,
    fileName: stored.fileName,
    mimeType: stored.mimeType,
    size: stored.size,
    createdAt: stored.createdAt,
    updatedAt: stored.updatedAt,
    productCount: imageUsages(tenant, stored.id).length,
  }
}

export function productImageAssets(tenant: DemoTenant, product: Product): ProductImage[] {
  const ids = productImageIds(tenant, product)
  return (Object.keys(imagePositions) as ImagePosition[]).flatMap((position) => {
    const stored = tenant.images.find((image) => image.id === ids[position])
    return stored ? [{ position, image: catalogImage(tenant, stored) }] : []
  })
}

export function detectImageType(content: ArrayBuffer): ImageMimeType | undefined {
  const header = new Uint8Array(content, 0, Math.min(12, content.byteLength))
  const at = (signature: number[], offset = 0) =>
    signature.every((byte, index) => header[offset + index] === byte)
  if (at([137, 80, 78, 71, 13, 10, 26, 10])) return 'image/png'
  if (at([255, 216, 255])) return 'image/jpeg'
  if (at([82, 73, 70, 70]) && at([87, 69, 66, 80], 8)) return 'image/webp'
}
