import { useState } from 'react'
import { useMutation } from '@tanstack/react-query'
import { ArrowLeft, Link2, Pencil, Search } from 'lucide-react'
import { Link, useLocation, useParams } from 'react-router-dom'
import { decimal, formatDateTime } from '../../app/config/locale'
import { queryClient } from '../../app/providers/session'
import { ListToolbar } from '../../components/tables/list-tools'
import { PagedTable } from '../../components/tables/PagedTable'
import { useListControls } from '../../components/tables/use-list-controls'
import {
  Badge,
  Busy,
  Button,
  Dialog,
  EmptyState,
  ErrorState,
  Select,
} from '../../components/ui/controls'
import { imagePositions } from '../../contracts/catalog-library'
import type { CatalogImage, ImageFields, ImagePosition } from '../../contracts/catalog-library'
import type { Product } from '../../contracts/operations'
import { useCompanyQuery, useCompanyScope } from '../../hooks/use-company-query'
import { libraryApi } from '../../services/api/catalog-library'
import { operationsApi } from '../../services/api/operations'
import { useMembership, useWorkspace } from '../../stores/workspace'
import { ImagePreview } from './ImagePreview'

function ImageForm({
  image,
  close,
  saved,
}: {
  image: CatalogImage
  close: () => void
  saved: () => void
}) {
  const scope = useCompanyScope(false)
  const session = useWorkspace((state) => state.session)
  const [fields, setFields] = useState<ImageFields>(() => ({
    name: image.name,
    altText: image.altText,
    active: image.active,
  }))
  const [message, setMessage] = useState('')
  const mutation = useMutation({
    mutationFn: (payload: ImageFields) => libraryApi.saveImage(scope, image.id, payload),
  })

  return (
    <section className="panel detail-panel" aria-labelledby="edit-image-title">
      <div className="panel-heading">
        <h2 id="edit-image-title">Editar dados da imagem</h2>
      </div>
      <form
        className="store-form"
        noValidate
        onSubmit={(event) => {
          event.preventDefault()
          if (!fields.name.trim()) {
            setMessage('Informe o nome da imagem.')
            return
          }
          setMessage('')
          mutation.mutate(
            { ...fields, name: fields.name.trim() },
            {
              onSuccess: (updated) => {
                const current = useWorkspace.getState()
                if (current.phase !== 'ready' || current.session !== session) return
                queryClient.setQueryData(
                  ['company', scope.companyId, 'image', updated.id, []],
                  updated,
                )
                void queryClient.invalidateQueries({ queryKey: ['company', scope.companyId] })
                saved()
              },
            },
          )
        }}
      >
        {(message || mutation.error) && (
          <p className="alert" role="alert">
            {message || mutation.error?.message}
          </p>
        )}
        <label>
          Nome da imagem
          <input
            className="field-input"
            maxLength={120}
            value={fields.name}
            onChange={(event) => {
              setMessage('')
              setFields({ ...fields, name: event.target.value })
            }}
          />
        </label>
        <label>
          Texto alternativo
          <input
            className="field-input"
            maxLength={200}
            value={fields.altText}
            onChange={(event) => setFields({ ...fields, altText: event.target.value })}
          />
        </label>
        <label className="check-label">
          <input
            type="checkbox"
            checked={fields.active}
            onChange={(event) => setFields({ ...fields, active: event.target.checked })}
          />{' '}
          Imagem ativa
        </label>
        {!fields.active && (
          <p className="form-hint">
            A imagem arquivada continua visível nos produtos já vinculados. Para novos vínculos,
            reative a imagem.
          </p>
        )}
        <div className="form-actions">
          <Button disabled={mutation.isPending} onClick={close}>
            Cancelar
          </Button>
          <Button type="submit" variant="primary" disabled={mutation.isPending}>
            {mutation.isPending ? 'Salvando…' : 'Salvar imagem'}
          </Button>
        </div>
      </form>
    </section>
  )
}

function LinkedProducts({ id }: { id: string }) {
  const controls = useListControls()
  const query = useCompanyQuery(
    ['image-usages', id, controls.filters],
    (scope, signal) => libraryApi.imageUsages(scope, id, controls.filters, signal),
    false,
  )
  return (
    <PagedTable
      label="Produtos vinculados à imagem"
      query={query}
      rowKey={(row) => row.productId}
      onPageChange={controls.setPage}
      empty="Nenhum produto vinculado a esta imagem."
      columns={[
        { title: 'SKU', cell: (row) => row.sku },
        {
          title: 'Produto',
          cell: (row) => (
            <Link className="record-link" to={`/produtos/${row.productId}`}>
              {row.productName}
            </Link>
          ),
        },
        {
          title: 'Posições',
          cell: (row) => row.positions.map((key) => imagePositions[key]).join(', '),
        },
      ]}
    >
      <div className="panel-heading">
        <h2>Produtos vinculados</h2>
      </div>
      <ListToolbar controls={controls} />
    </PagedTable>
  )
}

function ProductMatches({
  identifier,
  selected,
  choose,
}: {
  identifier: string
  selected?: Product
  choose: (product: Product) => void
}) {
  // O SKU ou GTIN exato vem primeiro; depois, os produtos cujo SKU, GTIN ou nome
  // contém o termo. Antes só o exato valia, e buscar pelo nome não achava nada.
  const query = useCompanyQuery(
    ['products', 'image-link', identifier],
    async (scope, signal) => {
      const [exact, related] = await Promise.all([
        operationsApi.products(scope, { page: 1, pageSize: 10, identifier }, signal),
        operationsApi.products(scope, { page: 1, pageSize: 10, search: identifier }, signal),
      ])
      const seen = new Set(exact.items.map(({ id }) => id))
      const items = [...exact.items, ...related.items.filter(({ id }) => !seen.has(id))]
      return { items: items.slice(0, 10), more: related.total > related.items.length }
    },
    false,
  )
  if (query.isError) return <ErrorState error={query.error} retry={() => void query.refetch()} />
  if (!query.data) return <Busy />
  if (!query.data.items.length)
    return <EmptyState>Nenhum produto com esse SKU, GTIN ou nome.</EmptyState>
  return (
    <fieldset className="image-product-matches">
      <legend>
        {query.data.items.length === 1 ? 'Produto encontrado' : 'Selecione o produto'}
      </legend>
      {query.data.more && (
        <p className="form-hint">Mostrando os 10 primeiros. Refine a busca para ver outros.</p>
      )}
      {query.data.items.map((product) => (
        <label key={product.id}>
          <input
            type="radio"
            name="image-link-target"
            checked={selected?.id === product.id}
            onChange={() => choose(product)}
          />
          <span>
            <strong>{product.name}</strong>
            <small>
              {product.sku}
              {product.ean && ` · ${product.ean}`}
            </small>
          </span>
        </label>
      ))}
    </fieldset>
  )
}

function LinkTarget({
  imageId,
  product,
  pending,
  save,
}: {
  imageId: string
  product: Product
  pending: boolean
  save: (position: ImagePosition) => void
}) {
  const [position, setPosition] = useState<ImagePosition>('front')
  const query = useCompanyQuery(
    ['product-images', product.id],
    (scope, signal) => libraryApi.productImages(scope, product.id, signal),
    false,
  )
  const current = query.data?.find((link) => link.position === position)?.image
  return (
    <div className="image-link-target">
      <label>
        Posição da imagem
        <Select
          value={position}
          disabled={pending}
          onChange={(event) => setPosition(event.target.value as ImagePosition)}
        >
          {Object.entries(imagePositions).map(([value, label]) => (
            <option key={value} value={value}>
              {label}
            </option>
          ))}
        </Select>
      </label>
      {query.isError && <ErrorState error={query.error} retry={() => void query.refetch()} />}
      {current && (
        <p className="form-hint">
          {current.id === imageId
            ? 'Esta imagem já está vinculada nessa posição.'
            : `Esta ação substitui a imagem atual “${current.name}” nessa posição.`}
        </p>
      )}
      <div className="form-actions">
        <Button
          variant="primary"
          disabled={!query.data || query.isError || pending || current?.id === imageId}
          onClick={() => save(position)}
        >
          {pending
            ? 'Vinculando…'
            : current && current.id !== imageId
              ? 'Substituir vínculo'
              : 'Vincular imagem'}
        </Button>
      </div>
    </div>
  )
}

function ImageLinkDialog({
  imageId,
  close,
  saved,
}: {
  imageId: string
  close: () => void
  saved: () => void
}) {
  const scope = useCompanyScope(false)
  const session = useWorkspace((state) => state.session)
  const [input, setInput] = useState('')
  const [identifier, setIdentifier] = useState('')
  const [product, setProduct] = useState<Product>()
  const mutation = useMutation({
    mutationFn: ({ productId, position }: { productId: string; position: ImagePosition }) =>
      libraryApi.linkImage(scope, productId, position, imageId),
  })
  return (
    <Dialog
      title="Vincular imagem a produto"
      close={() => {
        if (!mutation.isPending) close()
      }}
      className="image-picker-dialog"
    >
      <form
        className="image-product-search"
        onSubmit={(event) => {
          event.preventDefault()
          setProduct(undefined)
          setIdentifier(input.trim())
          mutation.reset()
        }}
      >
        <label>
          SKU, GTIN ou nome
          <input
            className="field-input"
            maxLength={120}
            value={input}
            onChange={(event) => setInput(event.target.value)}
          />
        </label>
        <Button type="submit" disabled={!input.trim() || mutation.isPending}>
          <Search size={15} /> Buscar produto
        </Button>
      </form>
      {identifier && (
        <ProductMatches identifier={identifier} selected={product} choose={setProduct} />
      )}
      {mutation.isError && (
        <p role="alert" className="alert">
          {mutation.error.message}
        </p>
      )}
      {product && (
        <LinkTarget
          key={product.id}
          imageId={imageId}
          product={product}
          pending={mutation.isPending}
          save={(position) => {
            mutation.mutate(
              { productId: product.id, position },
              {
                onSuccess: (images) => {
                  const current = useWorkspace.getState()
                  if (current.phase !== 'ready' || current.session !== session) return
                  queryClient.setQueryData(
                    ['company', scope.companyId, 'product-images', product.id, []],
                    images,
                  )
                  void queryClient.invalidateQueries({ queryKey: ['company', scope.companyId] })
                  saved()
                },
              },
            )
          }}
        />
      )}
    </Dialog>
  )
}

export default function ImageDetailPage() {
  const { id = '' } = useParams()
  const { state } = useLocation()
  const membership = useMembership()
  const canManage = membership?.permissions.includes('IMAGE_MANAGE')
  const canViewProducts = membership?.permissions.includes('PRODUCT_VIEW')
  const canLink = canViewProducts && membership?.permissions.includes('PRODUCT_EDIT')
  const [editing, setEditing] = useState(false)
  const [linking, setLinking] = useState(false)
  const [message, setMessage] = useState('')
  const query = useCompanyQuery(
    ['image', id],
    (scope, signal) => libraryApi.image(scope, id, signal),
    false,
  )
  const image = query.data

  return (
    <div className="page-container">
      <Link className="panel-link detail-back" to="/imagens">
        <ArrowLeft size={15} /> Imagens
      </Link>
      {query.isError ? (
        <ErrorState error={query.error} retry={() => void query.refetch()} />
      ) : !image ? (
        <Busy />
      ) : (
        <>
          <div className="page-heading">
            <div>
              <h1 className="library-wrap">{image.name}</h1>
              <div className="record-meta">
                <Badge tone={image.active ? 'green' : 'neutral'}>
                  {image.active ? 'Ativa' : 'Arquivada'}
                </Badge>
                <span className="library-wrap">{image.fileName}</span>
              </div>
            </div>
            <div className="page-heading__actions">
              {canManage && !editing && (
                <Button onClick={() => setEditing(true)}>
                  <Pencil size={15} /> Editar imagem
                </Button>
              )}
              {canLink && image.active && (
                <Button variant="primary" onClick={() => setLinking(true)}>
                  <Link2 size={15} /> Vincular a produto
                </Button>
              )}
            </div>
          </div>
          {(message || state?.imageSaved) && !editing && (
            <p className="success save-message" role="status">
              {message || state.imageSaved}
            </p>
          )}
          <div className="record-detail-grid">
            <section
              className="panel detail-panel image-original-panel"
              aria-label="Prévia da imagem"
            >
              <ImagePreview
                id={image.id}
                variant="original"
                alt={image.altText || image.name}
                className="library-preview--original"
              />
            </section>
            {editing && canManage ? (
              <ImageForm
                image={image}
                close={() => setEditing(false)}
                saved={() => {
                  setEditing(false)
                  setMessage('Imagem salva com sucesso.')
                }}
              />
            ) : (
              <section className="panel detail-panel">
                <div className="panel-heading">
                  <h2>Dados do arquivo</h2>
                </div>
                <dl className="detail-grid">
                  <div>
                    <dt>Formato</dt>
                    <dd>{image.mimeType.split('/')[1].toUpperCase()}</dd>
                  </div>
                  <div>
                    <dt>Tamanho</dt>
                    <dd>{decimal.format(Math.max(0.1, image.size / 1024))} KB</dd>
                  </div>
                  <div>
                    <dt>Texto alternativo</dt>
                    <dd className="library-wrap">{image.altText || '—'}</dd>
                  </div>
                  <div>
                    <dt>Enviada em</dt>
                    <dd>{formatDateTime(image.createdAt)}</dd>
                  </div>
                </dl>
              </section>
            )}
          </div>
          {canViewProducts && <LinkedProducts id={image.id} />}
          {linking && (
            <ImageLinkDialog
              imageId={image.id}
              close={() => setLinking(false)}
              saved={() => {
                setLinking(false)
                setMessage('Imagem vinculada ao produto.')
              }}
            />
          )}
        </>
      )}
    </div>
  )
}
