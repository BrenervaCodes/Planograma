import { useState } from 'react'
import type { ReactNode } from 'react'
import { ArrowLeft, Pencil, Plus } from 'lucide-react'
import { Link, useLocation, useParams } from 'react-router-dom'
import { formatDateTime, formatDimensions, number } from '../../app/config/locale'
import { ListToolbar } from '../../components/tables/list-tools'
import { PagedTable } from '../../components/tables/PagedTable'
import { useListControls } from '../../components/tables/use-list-controls'
import { Badge, Busy, Button, ErrorState, Select } from '../../components/ui/controls'
import { fixtureTypes, productUnits } from '../../contracts/operations'
import { useCompanyQuery } from '../../hooks/use-company-query'
import { operationsApi } from '../../services/api/operations'
import { workspaceApi } from '../../services/api/workspace'
import { useMembership } from '../../stores/workspace'
import { FixtureForm, ProductForm } from './CatalogForms'
import { ProductImagesPanel } from '../catalog-library/ProductImagesPanel'
import { FixtureGeometryPanel } from '../equipment/FixtureGeometryPanel'

const statuses = { active: 'Ativo', inactive: 'Inativo' }
function CatalogStatus({ active }: { active: boolean }) {
  return (
    <Badge tone={active ? 'green' : 'neutral'}>
      {active ? statuses.active : statuses.inactive}
    </Badge>
  )
}

function DetailFields({ rows }: { rows: [string, ReactNode][] }) {
  return (
    <section className="panel detail-panel">
      <div className="panel-heading">
        <h2>Dados cadastrais</h2>
      </div>
      <dl className="detail-grid">
        {rows.map(([label, value]) => (
          <div key={label}>
            <dt>{label}</dt>
            <dd>{value}</dd>
          </div>
        ))}
      </dl>
    </section>
  )
}

export function ProductsPage() {
  const [category, setCategory] = useState('')
  const [image, setImage] = useState<'' | 'linked' | 'missing'>('')
  const controls = useListControls()
  const canEdit = useMembership()?.permissions.includes('PRODUCT_EDIT')
  const context = useCompanyQuery(['context'], workspaceApi.context, false)
  const filters = { ...controls.filters, category, image: image || undefined }
  const query = useCompanyQuery(
    ['products', filters],
    (scope, signal) => operationsApi.products(scope, filters, signal),
    false,
  )
  return (
    <div className="page-container">
      <div className="page-heading">
        <div>
          <h1>Produtos</h1>
          <p>Consulte SKUs, categorias e dimensões das embalagens.</p>
        </div>
        {canEdit && (
          <Link className="button button--primary" to="/produtos/novo">
            <Plus size={16} /> Novo produto
          </Link>
        )}
      </div>
      <PagedTable
        label="Catálogo de produtos"
        query={query}
        rowKey={(row) => row.id}
        onPageChange={controls.setPage}
        columns={[
          { title: 'SKU', cell: (row) => row.sku },
          {
            title: 'Produto',
            cell: (row) => (
              <Link className="record-link" to={`/produtos/${row.id}`}>
                {row.name}
              </Link>
            ),
          },
          { title: 'Categoria', cell: (row) => row.category },
          { title: 'Marca', cell: (row) => row.brand },
          {
            title: 'Imagem frontal',
            cell: (row) => (row.imageId ? 'Vinculada' : <Badge tone="neutral">Sem imagem</Badge>),
          },
          {
            title: 'L × A × P',
            cell: (row) =>
              row.dimensions ? (
                formatDimensions(row.dimensions)
              ) : (
                <Badge tone="amber">Pendente</Badge>
              ),
          },
          { title: 'Status', cell: (row) => <CatalogStatus active={row.active} /> },
        ]}
      >
        <ListToolbar controls={controls} options={statuses}>
          <Select
            aria-label="Filtrar produtos por categoria"
            value={category}
            onChange={(event) => {
              setCategory(event.target.value)
              controls.setPage(1)
            }}
          >
            <option value="">Todas as categorias</option>
            {context.data?.categories.map((option) => (
              <option key={option}>{option}</option>
            ))}
          </Select>
          <Select
            aria-label="Filtrar produtos por imagem frontal"
            value={image}
            onChange={(event) => {
              setImage(
                event.target.value === 'linked'
                  ? 'linked'
                  : event.target.value === 'missing'
                    ? 'missing'
                    : '',
              )
              controls.setPage(1)
            }}
          >
            <option value="">Imagem frontal · Todas</option>
            <option value="linked">Com imagem frontal</option>
            <option value="missing">Sem imagem frontal</option>
          </Select>
        </ListToolbar>
      </PagedTable>
    </div>
  )
}

export function ProductPage() {
  const { id = '' } = useParams()
  const [editing, setEditing] = useState(false)
  const { state } = useLocation()
  const canEdit = useMembership()?.permissions.includes('PRODUCT_EDIT')
  const canViewImages = useMembership()?.permissions.includes('IMAGE_VIEW')
  const context = useCompanyQuery(['context'], workspaceApi.context, false)
  const query = useCompanyQuery(
    ['product', id],
    (scope, signal) => operationsApi.product(scope, id, signal),
    false,
  )
  const product = query.data
  return (
    <div className="page-container">
      <Link className="panel-link detail-back" to="/produtos">
        <ArrowLeft size={15} /> Produtos
      </Link>
      {query.isError ? (
        <ErrorState error={query.error} retry={() => void query.refetch()} />
      ) : !product ? (
        <Busy />
      ) : (
        <>
          <div className="page-heading">
            <div>
              <h1>{product.name}</h1>
              <div className="record-meta">
                <span>
                  {product.sku} · {product.category}
                </span>
                <CatalogStatus active={product.active} />
              </div>
            </div>
            {canEdit && (
              <Button onClick={() => setEditing(!editing)}>
                <Pencil size={15} /> {editing ? 'Fechar edição' : 'Editar produto'}
              </Button>
            )}
          </div>
          {!editing && typeof state?.saved === 'string' && (
            <p className="success save-message" role="status">
              {state.saved}
            </p>
          )}
          {editing && canEdit ? (
            context.isError ? (
              <ErrorState error={context.error} retry={() => void context.refetch()} />
            ) : !context.data ? (
              <Busy />
            ) : (
              <ProductForm
                product={product}
                categories={context.data.activeCategories ?? context.data.categories}
                close={() => setEditing(false)}
              />
            )
          ) : (
            <>
              <DetailFields
                rows={[
                  ['SKU', product.sku],
                  ['GTIN', product.ean ?? '—'],
                  ['Categoria', product.category],
                  ['Marca', product.brand],
                  ['Fornecedor', product.supplier],
                  ['Unidade', productUnits[product.unit]],
                  [
                    'Dimensões (L × A × P)',
                    product.dimensions ? formatDimensions(product.dimensions) : 'Pendente',
                  ],
                  ['Atualização', formatDateTime(product.updatedAt)],
                ]}
              />
              {canViewImages && <ProductImagesPanel id={product.id} />}
            </>
          )}
        </>
      )}
    </div>
  )
}

export function NewProductPage() {
  const context = useCompanyQuery(['context'], workspaceApi.context, false)
  return (
    <div className="page-container">
      <Link className="panel-link detail-back" to="/produtos">
        <ArrowLeft size={15} /> Produtos
      </Link>
      <div className="page-heading">
        <h1>Novo produto</h1>
      </div>
      {context.isError ? (
        <ErrorState error={context.error} retry={() => void context.refetch()} />
      ) : !context.data ? (
        <Busy />
      ) : (
        <ProductForm categories={context.data.activeCategories ?? context.data.categories} />
      )}
    </div>
  )
}

export function FixturesPage() {
  const [type, setType] = useState('')
  const controls = useListControls()
  const canEdit = useMembership()?.permissions.includes('FIXTURE_MANAGE')
  const filters = { ...controls.filters, type }
  const query = useCompanyQuery(
    ['fixtures', filters],
    (scope, signal) => operationsApi.fixtures(scope, filters, signal),
    false,
  )
  return (
    <div className="page-container">
      <div className="page-heading">
        <div>
          <h1>Equipamentos</h1>
          <p>Gerencie os modelos de equipamentos usados pelas lojas.</p>
        </div>
        {canEdit && (
          <Link className="button button--primary" to="/equipamentos/novo">
            <Plus size={16} /> Novo equipamento
          </Link>
        )}
      </div>
      <PagedTable
        label="Biblioteca de equipamentos"
        query={query}
        rowKey={(row) => row.id}
        onPageChange={controls.setPage}
        columns={[
          { title: 'Código', cell: (row) => row.code },
          {
            title: 'Equipamento',
            cell: (row) => (
              <Link className="record-link" to={`/equipamentos/${row.id}`}>
                {row.name}
              </Link>
            ),
          },
          { title: 'Tipo', cell: (row) => fixtureTypes[row.type] },
          { title: 'L × A × P', cell: (row) => formatDimensions(row.dimensions) },
          { title: 'Prateleiras', cell: (row) => number.format(row.shelfCount) },
          { title: 'Status', cell: (row) => <CatalogStatus active={row.active} /> },
        ]}
      >
        <ListToolbar controls={controls} options={statuses}>
          <Select
            aria-label="Filtrar equipamentos por tipo"
            value={type}
            onChange={(event) => {
              setType(event.target.value)
              controls.setPage(1)
            }}
          >
            <option value="">Todos os tipos</option>
            {Object.entries(fixtureTypes).map(([key, label]) => (
              <option key={key} value={key}>
                {label}
              </option>
            ))}
          </Select>
        </ListToolbar>
      </PagedTable>
    </div>
  )
}

export function FixturePage() {
  const { id = '' } = useParams()
  const [editing, setEditing] = useState(false)
  const { state } = useLocation()
  const canEdit = useMembership()?.permissions.includes('FIXTURE_MANAGE')
  const query = useCompanyQuery(
    ['fixture', id],
    (scope, signal) => operationsApi.fixture(scope, id, signal),
    false,
  )
  const fixture = query.data
  return (
    <div className="page-container">
      <Link className="panel-link detail-back" to="/equipamentos">
        <ArrowLeft size={15} /> Equipamentos
      </Link>
      {query.isError ? (
        <ErrorState error={query.error} retry={() => void query.refetch()} />
      ) : !fixture ? (
        <Busy />
      ) : (
        <>
          <div className="page-heading">
            <div>
              <h1>{fixture.name}</h1>
              <div className="record-meta">
                <span>
                  {fixture.code} · {fixtureTypes[fixture.type]}
                </span>
                <CatalogStatus active={fixture.active} />
              </div>
            </div>
            {canEdit && (
              <Button onClick={() => setEditing(!editing)}>
                <Pencil size={15} /> {editing ? 'Fechar edição' : 'Editar equipamento'}
              </Button>
            )}
          </div>
          {!editing && typeof state?.saved === 'string' && (
            <p className="success save-message" role="status">
              {state.saved}
            </p>
          )}
          {editing && canEdit ? (
            <FixtureForm fixture={fixture} close={() => setEditing(false)} />
          ) : (
            <DetailFields
              rows={[
                ['Código', fixture.code],
                ['Tipo', fixtureTypes[fixture.type]],
                ['Dimensões (L × A × P)', formatDimensions(fixture.dimensions)],
                ['Prateleiras', number.format(fixture.shelfCount)],
                ['Atualização', formatDateTime(fixture.updatedAt)],
              ]}
            />
          )}
          {!editing && <FixtureGeometryPanel id={fixture.id} canEdit={Boolean(canEdit)} />}
        </>
      )}
    </div>
  )
}

export function NewFixturePage() {
  return (
    <div className="page-container">
      <Link className="panel-link detail-back" to="/equipamentos">
        <ArrowLeft size={15} /> Equipamentos
      </Link>
      <div className="page-heading">
        <h1>Novo equipamento</h1>
      </div>
      <FixtureForm />
    </div>
  )
}
