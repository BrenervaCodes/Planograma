import { number, formatDimensions } from '../../app/config/locale'
import { ListToolbar } from '../../components/tables/list-tools'
import { PagedTable } from '../../components/tables/PagedTable'
import { useListControls } from '../../components/tables/use-list-controls'
import { Badge } from '../../components/ui/controls'
import { productImportFields } from '../../contracts/imports'
import type { ImportJob, ImportRow, ImportValidation } from '../../contracts/imports'
import { useCompanyQuery } from '../../hooks/use-company-query'
import { importsApi } from '../../services/api/imports'

const rowStatuses = { valid: 'Válidas', invalid: 'Com erros' }
const rowLabels = { insert: 'Inserir', update: 'Atualizar', invalid: 'Inválida' } as const

function ProductValues({ row }: { row: ImportRow }) {
  const product = row.product
  return (
    <div className="import-product-values">
      {row.name || '—'}
      {product && (
        <details>
          <summary>Ver dados mapeados</summary>
          <dl>
            <dt>GTIN</dt>
            <dd>{product.ean ?? '—'}</dd>
            <dt>Marca</dt>
            <dd>{product.brand}</dd>
            <dt>Fornecedor</dt>
            <dd>{product.supplier}</dd>
            <dt>Unidade</dt>
            <dd>{product.unit}</dd>
            <dt>Dimensões</dt>
            <dd>{product.dimensions ? formatDimensions(product.dimensions) : '—'}</dd>
            <dt>Status</dt>
            <dd>{product.active ? 'Ativo' : 'Inativo'}</dd>
          </dl>
        </details>
      )}
    </div>
  )
}

export function ImportValidationPanel({
  job,
  validation,
}: {
  job: ImportJob
  validation: ImportValidation
}) {
  const controls = useListControls()
  const filters = { ...controls.filters, revision: validation.revision }
  const query = useCompanyQuery(
    ['imports', 'rows', job.id, filters],
    (scope, signal) => importsApi.rows(scope, job.id, filters, signal),
    false,
  )

  const totals = [
    ['Linhas no arquivo', job.total],
    ['A inserir', validation.inserted],
    ['A atualizar', validation.updated],
    ['Com erros', validation.invalid],
  ] as const

  return (
    <PagedTable
      label="Validação por linha"
      query={query}
      rowKey={(row) => String(row.line)}
      onPageChange={controls.setPage}
      empty="Nenhuma linha encontrada para este filtro."
      columns={[
        { title: 'Linha', cell: (row) => row.line },
        { title: 'SKU', cell: (row) => row.sku || '—' },
        { title: 'Produto', cell: (row) => <ProductValues row={row} /> },
        { title: 'Categoria', cell: (row) => row.category || '—' },
        {
          title: 'Resultado da validação',
          cell: (row) => (
            <Badge
              tone={row.action === 'invalid' ? 'amber' : row.action === 'update' ? 'blue' : 'green'}
            >
              {rowLabels[row.action]}
            </Badge>
          ),
        },
        {
          title: 'Erros da linha',
          cell: (row) =>
            row.errors.length ? (
              <ul className="import-row-errors">
                {row.errors.map((item) => (
                  <li key={`${item.field}:${item.message}`}>
                    {item.field && <strong>{productImportFields[item.field]} · </strong>}
                    {item.message}
                  </li>
                ))}
              </ul>
            ) : (
              '—'
            ),
        },
      ]}
    >
      <div className="panel-heading">
        <div>
          <h2>Validação por linha</h2>
          <p>Confira as ações previstas e os erros encontrados em cada registro.</p>
        </div>
      </div>
      <dl className="detail-grid import-totals">
        {totals.map(([label, total]) => (
          <div key={label}>
            <dt>{label}</dt>
            <dd>{number.format(total)}</dd>
          </div>
        ))}
      </dl>
      <ListToolbar controls={controls} options={rowStatuses} />
    </PagedTable>
  )
}
