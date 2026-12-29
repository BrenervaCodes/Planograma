import type {
  CatalogImage,
  Category,
  CategoryFields,
  ImageFields,
  ImagePosition,
  ImageUsage,
  ProductImage,
  ProductImageUpload,
} from '../../contracts/catalog-library'
import type { ListFilters, Page } from '../../contracts/workspace'
import { request } from './client'
import type { CompanyScope } from './client'

const categoryPath = (id: string) => `/categories/${encodeURIComponent(id)}`
const imagePath = (id: string) => `/images/${encodeURIComponent(id)}`
const productImagesPath = (id: string) => `/products/${encodeURIComponent(id)}/images`

export const libraryApi = {
  categories: (scope: CompanyScope, filters: ListFilters, signal?: AbortSignal) =>
    request<Page<Category>>('/categories', { scope, params: { ...filters }, signal }),
  category: (scope: CompanyScope, id: string, signal?: AbortSignal) =>
    request<Category>(categoryPath(id), { scope, signal }),
  saveCategory: (scope: CompanyScope, fields: CategoryFields, id?: string) =>
    request<Category>(id ? categoryPath(id) : '/categories', {
      scope,
      method: id ? 'PATCH' : 'POST',
      body: fields,
    }),
  images: (scope: CompanyScope, filters: ListFilters & { usage?: string }, signal?: AbortSignal) =>
    request<Page<CatalogImage>>('/images', { scope, params: { ...filters }, signal }),
  image: (scope: CompanyScope, id: string, signal?: AbortSignal) =>
    request<CatalogImage>(imagePath(id), { scope, signal }),
  content: (
    scope: CompanyScope,
    id: string,
    variant: 'thumbnail' | 'original',
    signal?: AbortSignal,
  ) =>
    request<Blob>(`${imagePath(id)}/content`, {
      scope,
      params: { variant },
      responseType: 'blob',
      signal,
    }),
  upload: (scope: CompanyScope, file: File, fields: Pick<ImageFields, 'name' | 'altText'>) => {
    const body = new FormData()
    body.set('file', file)
    body.set('name', fields.name)
    body.set('altText', fields.altText)
    return request<CatalogImage>('/images', { scope, method: 'POST', body })
  },
  uploadForProduct: (
    scope: CompanyScope,
    file: File,
    fields: { sku: string; position: ImagePosition; name: string },
    signal?: AbortSignal,
  ) => {
    const body = new FormData()
    body.set('file', file)
    body.set('name', fields.name)
    body.set('altText', '')
    body.set('sku', fields.sku)
    body.set('position', fields.position)
    return request<ProductImageUpload>('/images/by-sku', {
      scope,
      method: 'POST',
      body,
      signal,
    })
  },
  saveImage: (scope: CompanyScope, id: string, body: ImageFields) =>
    request<CatalogImage>(imagePath(id), { scope, method: 'PATCH', body }),
  imageUsages: (scope: CompanyScope, id: string, filters: ListFilters, signal?: AbortSignal) =>
    request<Page<ImageUsage>>(`${imagePath(id)}/products`, {
      scope,
      params: { ...filters },
      signal,
    }),
  productImages: (scope: CompanyScope, productId: string, signal?: AbortSignal) =>
    request<ProductImage[]>(productImagesPath(productId), { scope, signal }),
  linkImage: (
    scope: CompanyScope,
    productId: string,
    position: ImagePosition,
    imageId: string | null,
  ) =>
    request<ProductImage[]>(`${productImagesPath(productId)}/${position}`, {
      scope,
      method: 'PATCH',
      body: { imageId },
    }),
}
