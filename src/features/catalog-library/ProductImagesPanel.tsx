import { useState } from 'react'
import { useMutation } from '@tanstack/react-query'
import { Image as ImageIcon, Link2, Unlink } from 'lucide-react'
import { queryClient } from '../../app/providers/session'
import { ListToolbar } from '../../components/tables/list-tools'
import { PagedTable } from '../../components/tables/PagedTable'
import { useListControls } from '../../components/tables/use-list-controls'
import { Badge, Busy, Button, Dialog, ErrorState } from '../../components/ui/controls'
import { imagePositions } from '../../contracts/catalog-library'
import type { ImagePosition } from '../../contracts/catalog-library'
import { useCompanyQuery, useCompanyScope } from '../../hooks/use-company-query'
import { libraryApi } from '../../services/api/catalog-library'
import { useMembership, useWorkspace } from '../../stores/workspace'
import { ImagePreview } from './ImagePreview'

function ImagePicker({
  position,
  choose,
  pending,
  error,
  close,
}: {
  position: ImagePosition
  choose: (id: string) => void
  pending: boolean
  error?: Error | null
  close: () => void
}) {
  const controls = useListControls()
  const filters = { ...controls.filters, status: 'active', pageSize: 5 }
  const query = useCompanyQuery(
    ['images', 'picker', filters],
    (scope, signal) => libraryApi.images(scope, filters, signal),
    false,
  )
  return (
    <Dialog
      title={`Selecionar imagem ${imagePositions[position].toLocaleLowerCase('pt-BR')}`}
      close={() => {
        if (!pending) close()
      }}
      className="image-picker-dialog"
    >
      {error && (
        <p className="alert" role="alert">
          {error.message}
        </p>
      )}
      <PagedTable
        label="Imagens disponíveis para vínculo"
        query={query}
        rowKey={(row) => row.id}
        onPageChange={controls.setPage}
        empty="Nenhuma imagem ativa encontrada. Envie uma imagem pela biblioteca."
        columns={[
          {
            title: 'Prévia',
            cell: (row) => <ImagePreview id={row.id} alt="" className="library-preview--small" />,
          },
          { title: 'Imagem', cell: (row) => row.name },
          {
            title: 'Ação',
            cell: (row) => (
              <Button
                disabled={pending}
                aria-label={`Selecionar ${row.name}`}
                onClick={() => choose(row.id)}
              >
                Selecionar
              </Button>
            ),
          },
        ]}
      >
        <ListToolbar controls={controls} />
      </PagedTable>
      <div className="form-actions">
        <Button disabled={pending} onClick={close}>
          Cancelar
        </Button>
      </div>
    </Dialog>
  )
}

export function ProductImagesPanel({ id }: { id: string }) {
  const scope = useCompanyScope(false)
  const session = useWorkspace((state) => state.session)
  const canEdit = useMembership()?.permissions.includes('PRODUCT_EDIT')
  const [picker, setPicker] = useState<ImagePosition | null>(null)
  const [confirmation, setConfirmation] = useState('')
  const query = useCompanyQuery(
    ['product-images', id],
    (current, signal) => libraryApi.productImages(current, id, signal),
    false,
  )
  const mutation = useMutation({
    mutationFn: ({ position, imageId }: { position: ImagePosition; imageId: string | null }) =>
      libraryApi.linkImage(scope, id, position, imageId),
  })

  function link(position: ImagePosition, imageId: string | null) {
    setConfirmation('')
    mutation.mutate(
      { position, imageId },
      {
        onSuccess: (images) => {
          const current = useWorkspace.getState()
          if (current.phase !== 'ready' || current.session !== session) return
          queryClient.setQueryData(['company', scope.companyId, 'product-images', id, []], images)
          void queryClient.invalidateQueries({ queryKey: ['company', scope.companyId] })
          setPicker(null)
          const name = imagePositions[position].toLocaleLowerCase('pt-BR')
          setConfirmation(imageId ? `Imagem ${name} vinculada.` : `Imagem ${name} desvinculada.`)
        },
      },
    )
  }

  return (
    <section className="panel detail-panel" aria-labelledby="product-images-title">
      <div className="panel-heading">
        <h2 id="product-images-title">Imagens do produto</h2>
      </div>
      {confirmation && (
        <p className="success image-panel-message" role="status">
          {confirmation}
        </p>
      )}
      {mutation.isError && !picker && (
        <p className="alert image-panel-message" role="alert">
          {mutation.error.message}
        </p>
      )}
      {query.isError ? (
        <ErrorState error={query.error} retry={() => void query.refetch()} />
      ) : !query.data ? (
        <Busy />
      ) : (
        <div className="product-image-slots">
          {(Object.keys(imagePositions) as ImagePosition[]).map((position) => {
            const image = query.data?.find((link) => link.position === position)?.image
            const title = imagePositions[position]
            const slot = title.toLocaleLowerCase('pt-BR')
            return (
              <article className="product-image-slot" key={position}>
                <h3>{title}</h3>
                {image ? (
                  <ImagePreview id={image.id} alt={image.altText || image.name} />
                ) : (
                  <div className="library-preview">
                    <ImageIcon size={25} aria-hidden="true" />
                  </div>
                )}
                <p className="library-wrap">{image?.name || 'Sem imagem'}</p>
                {image && !image.active && <Badge>Arquivada</Badge>}
                {canEdit && (
                  <div className="product-image-actions">
                    <Button
                      disabled={mutation.isPending}
                      aria-label={`${image ? 'Substituir' : 'Vincular'} imagem ${slot}`}
                      onClick={() => {
                        mutation.reset()
                        setPicker(position)
                      }}
                    >
                      <Link2 size={14} /> {image ? 'Substituir' : 'Vincular'}
                    </Button>
                    {image && (
                      <Button
                        variant="ghost"
                        disabled={mutation.isPending}
                        aria-label={`Desvincular imagem ${slot}`}
                        onClick={() => link(position, null)}
                      >
                        <Unlink size={14} /> Remover vínculo
                      </Button>
                    )}
                  </div>
                )}
              </article>
            )
          })}
        </div>
      )}
      {picker && (
        <ImagePicker
          position={picker}
          choose={(imageId) => link(picker, imageId)}
          pending={mutation.isPending}
          error={mutation.error}
          close={() => setPicker(null)}
        />
      )}
    </section>
  )
}
