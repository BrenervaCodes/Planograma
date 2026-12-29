import { useState } from 'react'
import { ArrowLeft, LayoutGrid, List, Plus, Upload } from 'lucide-react'
import { Link } from 'react-router-dom'
import { number } from '../../app/config/locale'
import { ListToolbar, Pagination } from '../../components/tables/list-tools'
import { PagedTable } from '../../components/tables/PagedTable'
import { useListControls } from '../../components/tables/use-list-controls'
import {
  Badge,
  Busy,
  EmptyState,
  ErrorState,
  IconButton,
  Select,
} from '../../components/ui/controls'
import type { CatalogImage } from '../../contracts/catalog-library'
import { useCompanyQuery } from '../../hooks/use-company-query'
import { libraryApi } from '../../services/api/catalog-library'
import { useMembership } from '../../stores/workspace'
import { ImagePreview } from './ImagePreview'

const statuses = { active: 'Ativa', inactive: 'Arquivada' }

function ImageCard({ image }: { image: CatalogImage }) {
  return (
    <li className="library-image-card">
      <Link to={`/imagens/${image.id}`}>
        <ImagePreview id={image.id} alt="" />
        <span className="library-card-caption">
          <strong>{image.name}</strong>
          <small>
            {number.format(image.productCount)}{' '}
            {image.productCount === 1 ? 'produto vinculado' : 'produtos vinculados'}
          </small>
          {!image.active && <Badge>Arquivada</Badge>}
        </span>
      </Link>
    </li>
  )
}

export default function ImagesPage() {
  const [view, setView] = useState<'grid' | 'list'>('grid')
  const [usage, setUsage] = useState('')
  const controls = useListControls()
  const filters = { ...controls.filters, usage, pageSize: 12 }
  const permissions = useMembership()?.permissions
  const canManage = permissions?.includes('IMAGE_MANAGE')
  const canSendBatch = canManage && permissions?.includes('PRODUCT_EDIT')
  const query = useCompanyQuery(
    ['images', filters],
    (scope, signal) => libraryApi.images(scope, filters, signal),
    false,
  )
  const toolbar = (
    <ListToolbar controls={controls} options={statuses}>
      <Select
        aria-label="Filtrar imagens por vínculo"
        value={usage}
        onChange={(event) => {
          setUsage(event.target.value)
          controls.setPage(1)
        }}
      >
        <option value="">Todos os vínculos</option>
        <option value="linked">Com produto vinculado</option>
        <option value="unused">Sem produto vinculado</option>
      </Select>
      <div className="library-view-toggle" role="group" aria-label="Visualização da biblioteca">
        <IconButton
          label="Visualizar em grade"
          aria-pressed={view === 'grid'}
          onClick={() => setView('grid')}
        >
          <LayoutGrid size={16} />
        </IconButton>
        <IconButton
          label="Visualizar em lista"
          aria-pressed={view === 'list'}
          onClick={() => setView('list')}
        >
          <List size={17} />
        </IconButton>
      </div>
    </ListToolbar>
  )

  return (
    <div className="page-container">
      {permissions?.includes('IMPORT_VIEW') && (
        <Link className="panel-link detail-back" to="/importacoes">
          <ArrowLeft size={15} /> Importação de produtos
        </Link>
      )}
      <div className="page-heading">
        <div>
          <h1>Biblioteca de imagens</h1>
          <p>Consulte as imagens da empresa e vincule-as aos produtos do catálogo.</p>
        </div>
        {canManage && (
          <div className="planning-actions">
            {canSendBatch && (
              <Link className="button button--secondary" to="/imagens/lote">
                <Upload size={16} /> Enviar várias
              </Link>
            )}
            <Link className="button button--primary" to="/imagens/nova">
              <Plus size={16} /> Enviar imagem
            </Link>
          </div>
        )}
      </div>
      {view === 'list' ? (
        <PagedTable
          label="Biblioteca de imagens"
          query={query}
          rowKey={(row) => row.id}
          onPageChange={controls.setPage}
          empty="Nenhuma imagem encontrada."
          columns={[
            {
              title: 'Prévia',
              cell: (row) => <ImagePreview id={row.id} alt="" className="library-preview--small" />,
            },
            {
              title: 'Imagem',
              cell: (row) => (
                <>
                  <Link className="record-link" to={`/imagens/${row.id}`}>
                    {row.name}
                  </Link>
                  <small className="table-secondary">{row.fileName}</small>
                </>
              ),
            },
            {
              title: 'Situação',
              cell: (row) => (
                <Badge tone={row.active ? 'green' : 'neutral'}>
                  {row.active ? statuses.active : statuses.inactive}
                </Badge>
              ),
            },
            { title: 'Produtos vinculados', cell: (row) => number.format(row.productCount) },
          ]}
        >
          {toolbar}
        </PagedTable>
      ) : (
        <section className="panel detail-panel" aria-label="Biblioteca de imagens">
          {toolbar}
          {query.isError ? (
            <ErrorState error={query.error} retry={() => void query.refetch()} />
          ) : !query.data ? (
            <Busy />
          ) : (
            <>
              {query.data.items.length ? (
                <ul className="image-library-grid">
                  {query.data.items.map((image) => (
                    <ImageCard key={image.id} image={image} />
                  ))}
                </ul>
              ) : (
                <EmptyState>Nenhuma imagem encontrada.</EmptyState>
              )}
              <Pagination result={query.data} change={controls.setPage} />
            </>
          )}
        </section>
      )}
    </div>
  )
}
