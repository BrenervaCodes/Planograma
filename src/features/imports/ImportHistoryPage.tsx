import { useEffect } from 'react'
import { Images, Plus } from 'lucide-react'
import { Link } from 'react-router-dom'
import { formatDateTime, number } from '../../app/config/locale'
import { ListToolbar } from '../../components/tables/list-tools'
import { PagedTable } from '../../components/tables/PagedTable'
import { useListControls } from '../../components/tables/use-list-controls'
import { importStatuses } from '../../contracts/imports'
import { useCompanyQuery, useCompanyScope } from '../../hooks/use-company-query'
import { importsApi } from '../../services/api/imports'
import { useMembership } from '../../stores/workspace'
import { refreshImportedProducts } from './import-cache'
import { ImportStatusBadge } from './ImportStatusBadge'

export default function ImportHistoryPage() {
  const controls = useListControls()
  const permissions = useMembership()?.permissions ?? []
  const canCreate = permissions.includes('IMPORT_CREATE')
  const { companyId } = useCompanyScope(false)
  const query = useCompanyQuery(
    ['imports', 'history', controls.filters],
    (scope, signal) => importsApi.list(scope, controls.filters, signal),
    false,
    ({ state }) => (state.data?.items.some((item) => item.status === 'processing') ? 1200 : false),
  )

  const confirmed = query.data?.items
    .filter((item) => item.result && item.finishedAt)
    .map((item) => `${item.id}:${item.finishedAt}`)
    .join('|')
  useEffect(() => {
    if (companyId && confirmed) refreshImportedProducts(companyId)
  }, [companyId, confirmed])

  return (
    <div className="page-container">
      <div className="page-heading">
        <div>
          <h1>Importações</h1>
          <p>Acompanhe os arquivos de produtos enviados e o resultado de cada importação.</p>
        </div>
        <div className="planning-actions">
          {permissions.includes('PRODUCT_VIEW') && (
            <Link className="button button--secondary" to="/produtos">
              Consultar produtos
            </Link>
          )}
          {permissions.includes('IMAGE_VIEW') && (
            <Link className="button button--secondary" to="/imagens">
              <Images size={16} /> Imagens
            </Link>
          )}
          {canCreate && (
            <Link className="button button--primary" to="/importacoes/nova">
              <Plus size={16} /> Nova importação
            </Link>
          )}
        </div>
      </div>
      <PagedTable
        label="Histórico de importações"
        query={query}
        rowKey={(row) => row.id}
        onPageChange={controls.setPage}
        empty="Nenhuma importação encontrada."
        columns={[
          {
            title: 'Arquivo',
            cell: (row) => (
              <div className="import-file-cell">
                <Link className="record-link" to={`/importacoes/${row.id}`}>
                  {row.fileName}
                </Link>
                <small className="table-secondary">Produtos · CSV</small>
              </div>
            ),
          },
          { title: 'Status', cell: (row) => <ImportStatusBadge status={row.status} /> },
          { title: 'Linhas', cell: (row) => number.format(row.total) },
          {
            title: 'Inseridos',
            cell: (row) => (row.result ? number.format(row.result.inserted) : '—'),
          },
          {
            title: 'Atualizados',
            cell: (row) => (row.result ? number.format(row.result.updated) : '—'),
          },
          {
            title: 'Ignorados',
            cell: (row) => (row.result ? number.format(row.result.skipped) : '—'),
          },
          { title: 'Enviado por', cell: (row) => row.createdBy },
          { title: 'Enviado em', cell: (row) => formatDateTime(row.createdAt) },
        ]}
      >
        <ListToolbar controls={controls} options={importStatuses} />
      </PagedTable>
    </div>
  )
}
