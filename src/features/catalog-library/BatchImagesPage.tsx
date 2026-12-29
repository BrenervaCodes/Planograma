import { useEffect, useRef, useState } from 'react'
import { ArrowLeft, Upload } from 'lucide-react'
import { Link } from 'react-router-dom'
import { queryClient } from '../../app/providers/session'
import { Badge, Button, Select } from '../../components/ui/controls'
import {
  imageFileLimit,
  imageMimeTypes,
  imagePositions,
  imageTypeFromName,
  skuFromFileName,
} from '../../contracts/catalog-library'
import type { ImagePosition, ProductImageUpload } from '../../contracts/catalog-library'
import { useCompanyScope } from '../../hooks/use-company-query'
import { libraryApi } from '../../services/api/catalog-library'
import { useWorkspace } from '../../stores/workspace'

type ItemState = 'ready' | 'invalid' | 'sending' | 'done' | 'failed'

interface BatchItem {
  key: string
  file: File
  sku: string
  state: ItemState
  message?: string
  result?: ProductImageUpload
}

const skuKey = (sku: string) =>
  sku
    .normalize('NFD')
    .replace(/\p{Diacritic}/gu, '')
    .toLocaleLowerCase('pt-BR')

/** Confere cada arquivo antes do envio. A API refaz as conferências. */
function prepare(files: File[]): BatchItem[] {
  const seen = new Set<string>()
  return files.map((file, index) => {
    const sku = skuFromFileName(file.name)
    const item: BatchItem = { key: `${index}-${file.name}`, file, sku, state: 'ready' }
    const invalid = (message: string): BatchItem => ({ ...item, state: 'invalid', message })
    if (!imageTypeFromName(file.name)) return invalid('Use um arquivo PNG, JPEG ou WebP.')
    if (!file.size || file.size > imageFileLimit)
      return invalid('A imagem precisa ter conteúdo e até 5 MB.')
    if (!sku) return invalid('O nome do arquivo precisa ser o SKU do produto.')
    if ([...sku].length > 40) return invalid('O nome do arquivo passa de 40 caracteres.')
    const key = skuKey(sku)
    if (seen.has(key)) return invalid('Outro arquivo deste envio já usa este SKU.')
    seen.add(key)
    return item
  })
}

function ItemResult({ item }: { item: BatchItem }) {
  if (item.state === 'done' && item.result) {
    const { product, replaced } = item.result
    return (
      <>
        <Badge tone="green">Vinculada</Badge>{' '}
        <Link className="record-link" to={`/produtos/${encodeURIComponent(product.id)}`}>
          {product.sku} – {product.name}
        </Link>
        {replaced && <small className="table-secondary">Substituiu a imagem anterior.</small>}
      </>
    )
  }
  if (item.state === 'sending') return <Badge tone="blue">Enviando…</Badge>
  if (item.state === 'ready') return <Badge>Pronta para enviar</Badge>
  return (
    <>
      <Badge tone="amber">{item.state === 'invalid' ? 'Não será enviada' : 'Não enviada'}</Badge>
      <small className="table-secondary">{item.message}</small>
    </>
  )
}

export default function BatchImagesPage() {
  const scope = useCompanyScope(false)
  const session = useWorkspace((state) => state.session)
  const [position, setPosition] = useState<ImagePosition>('front')
  const [items, setItems] = useState<BatchItem[]>([])
  const [running, setRunning] = useState(false)
  const [progress, setProgress] = useState('')
  const abort = useRef<AbortController | null>(null)
  useEffect(() => () => abort.current?.abort(), [])

  const pending = items.filter(({ state }) => state === 'ready' || state === 'failed')
  const done = items.filter(({ state }) => state === 'done').length
  const failed = items.filter(({ state }) => state === 'failed' || state === 'invalid').length
  const update = (key: string, patch: Partial<BatchItem>) =>
    setItems((current) => current.map((item) => (item.key === key ? { ...item, ...patch } : item)))

  async function send() {
    const controller = new AbortController()
    abort.current = controller
    setRunning(true)
    let sent = 0
    for (const item of pending) {
      const current = useWorkspace.getState()
      if (controller.signal.aborted || current.phase !== 'ready' || current.session !== session)
        break
      sent += 1
      setProgress(`Enviando ${sent} de ${pending.length}…`)
      update(item.key, { state: 'sending', message: undefined })
      try {
        const result = await libraryApi.uploadForProduct(
          scope,
          item.file,
          { sku: item.sku, position, name: skuFromFileName(item.file.name).slice(0, 120) },
          controller.signal,
        )
        update(item.key, { state: 'done', result })
      } catch (error) {
        if (controller.signal.aborted) break
        update(item.key, {
          state: 'failed',
          message: error instanceof Error ? error.message : 'Não foi possível enviar a imagem.',
        })
      }
    }
    if (controller.signal.aborted) return
    setRunning(false)
    setProgress('')
    void queryClient.invalidateQueries({ queryKey: ['company', scope.companyId] })
  }

  return (
    <div className="page-container">
      <Link className="panel-link detail-back" to="/imagens">
        <ArrowLeft size={15} /> Imagens
      </Link>
      <div className="page-heading">
        <div>
          <h1>Enviar várias imagens</h1>
          <p>
            Cada arquivo é vinculado ao produto cujo SKU é o nome do arquivo, sem a extensão: a
            imagem <code>010001.png</code> vai para o produto de SKU 010001. O GTIN também é aceito.
          </p>
        </div>
      </div>
      <section className="panel detail-panel" aria-labelledby="batch-images-title">
        <div className="panel-heading">
          <h2 id="batch-images-title">Arquivos</h2>
        </div>
        <form
          className="store-form library-form"
          noValidate
          onSubmit={(event) => {
            event.preventDefault()
            if (!running && pending.length) void send()
          }}
        >
          <label>
            Arquivos de imagem
            <input
              className="field-input library-file"
              type="file"
              multiple
              accept={imageMimeTypes.join(',')}
              disabled={running}
              aria-describedby="batch-images-hint"
              onChange={(event) => setItems(prepare([...(event.target.files ?? [])]))}
            />
          </label>
          <p id="batch-images-hint" className="form-hint">
            PNG, JPEG ou WebP de até 5 MB cada. Se o produto já tiver imagem na posição escolhida, a
            nova imagem a substitui, e a anterior continua na biblioteca.
          </p>
          <label>
            Posição nos produtos
            <Select
              value={position}
              disabled={running}
              onChange={(event) => setPosition(event.target.value as ImagePosition)}
            >
              {Object.entries(imagePositions).map(([value, label]) => (
                <option key={value} value={value}>
                  {label}
                </option>
              ))}
            </Select>
          </label>
          <div className="form-actions">
            <Link className="button button--secondary" to="/imagens">
              {done ? 'Concluir' : 'Cancelar'}
            </Link>
            <Button type="submit" variant="primary" disabled={running || !pending.length}>
              <Upload size={16} />{' '}
              {running
                ? 'Enviando…'
                : pending.length === 1
                  ? 'Enviar 1 imagem'
                  : `Enviar ${pending.length} imagens`}
            </Button>
          </div>
        </form>
      </section>
      {items.length > 0 && (
        <section className="panel detail-panel" aria-labelledby="batch-results-title">
          <div className="panel-heading">
            <h2 id="batch-results-title">Resultado por arquivo</h2>
            <p className="table-secondary" role="status">
              {progress ||
                `${items.length} ${items.length === 1 ? 'arquivo' : 'arquivos'} · ${done} ${
                  done === 1 ? 'vinculado' : 'vinculados'
                } · ${failed} com problema`}
            </p>
          </div>
          <div className="table-scroll">
            <table className="data-table batch-table">
              <thead>
                <tr>
                  <th scope="col">Arquivo</th>
                  <th scope="col">Resultado</th>
                </tr>
              </thead>
              <tbody>
                {items.map((item) => (
                  <tr key={item.key}>
                    <td>
                      {item.file.name}
                      {item.sku && <small className="table-secondary">SKU {item.sku}</small>}
                    </td>
                    <td>
                      <ItemResult item={item} />
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        </section>
      )}
    </div>
  )
}
