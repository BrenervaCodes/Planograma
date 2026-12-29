export interface CategoryFields {
  name: string
  description: string
  active: boolean
}

export interface Category extends CategoryFields {
  id: string
  productCount: number
  updatedAt: string
}

export const imageMimeTypes = ['image/jpeg', 'image/png', 'image/webp'] as const
export type ImageMimeType = (typeof imageMimeTypes)[number]
export const imageFileLimit = 5 * 1024 * 1024

export function imageTypeFromName(name: string): ImageMimeType | undefined {
  if (/\.jpe?g$/i.test(name)) return 'image/jpeg'
  if (/\.png$/i.test(name)) return 'image/png'
  if (/\.webp$/i.test(name)) return 'image/webp'
}

export const imagePositions = {
  front: 'Frontal',
  side: 'Lateral',
  top: 'Superior',
  back: 'Traseira',
} as const
export type ImagePosition = keyof typeof imagePositions

export interface ImageFields {
  name: string
  altText: string
  active: boolean
}

export interface CatalogImage extends ImageFields {
  id: string
  fileName: string
  mimeType: ImageMimeType
  size: number
  productCount: number
  createdAt: string
  updatedAt: string
}

export interface ProductImage {
  position: ImagePosition
  image: CatalogImage
}

export function preferredProductImage(images: ProductImage[]) {
  return (images.find(({ position }) => position === 'front') ?? images[0])?.image
}

/** Resposta de POST /images/by-sku: a imagem já vinculada ao produto do SKU. */
export interface ProductImageUpload {
  image: CatalogImage
  product: { id: string; sku: string; name: string }
  position: ImagePosition
  /** A posição já tinha outra imagem, que continua na biblioteca. */
  replaced: boolean
}

/** No envio em lote, o nome do arquivo sem a extensão é o SKU (ou o GTIN). */
export function skuFromFileName(fileName: string) {
  return fileName.replace(/\.[^.]+$/, '').trim()
}

export interface ImageUsage {
  productId: string
  sku: string
  productName: string
  positions: ImagePosition[]
}
