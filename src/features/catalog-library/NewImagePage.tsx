import { useState } from 'react'
import { useMutation } from '@tanstack/react-query'
import { ArrowLeft, Upload } from 'lucide-react'
import { Link, useNavigate } from 'react-router-dom'
import { queryClient } from '../../app/providers/session'
import { Button } from '../../components/ui/controls'
import { imageFileLimit, imageMimeTypes, imageTypeFromName } from '../../contracts/catalog-library'
import { useCompanyScope } from '../../hooks/use-company-query'
import { libraryApi } from '../../services/api/catalog-library'
import { useWorkspace } from '../../stores/workspace'
import { BlobImage } from './ImagePreview'

export default function NewImagePage() {
  const scope = useCompanyScope(false)
  const session = useWorkspace((state) => state.session)
  const navigate = useNavigate()
  const [file, setFile] = useState<File | null>(null)
  const [name, setName] = useState('')
  const [altText, setAltText] = useState('')
  const [message, setMessage] = useState('')
  const mutation = useMutation({
    mutationFn: (selected: File) =>
      libraryApi.upload(scope, selected, { name: name.trim(), altText }),
  })
  const preview = file && imageTypeFromName(file.name) && file.size && file.size <= imageFileLimit

  return (
    <div className="page-container">
      <Link className="panel-link detail-back" to="/imagens">
        <ArrowLeft size={15} /> Imagens
      </Link>
      <div className="page-heading">
        <div>
          <h1>Enviar imagem</h1>
          <p>Envie o arquivo para selecionar a imagem nos produtos do catálogo.</p>
        </div>
      </div>
      <section className="panel detail-panel" aria-labelledby="upload-image-title">
        <div className="panel-heading">
          <h2 id="upload-image-title">Arquivo e identificação</h2>
        </div>
        <form
          className="store-form library-form"
          noValidate
          onSubmit={(event) => {
            event.preventDefault()
            setMessage('')
            if (!file || !imageTypeFromName(file.name)) {
              setMessage('Selecione um arquivo PNG, JPEG ou WebP.')
              return
            }
            if (!file.size || file.size > imageFileLimit) {
              setMessage('Selecione uma imagem com conteúdo e até 5 MB.')
              return
            }
            if (!name.trim()) {
              setMessage('Informe o nome da imagem.')
              return
            }
            mutation.mutate(file, {
              onSuccess: (image) => {
                const current = useWorkspace.getState()
                if (current.phase !== 'ready' || current.session !== session) return
                queryClient.setQueryData(['company', scope.companyId, 'image', image.id, []], image)
                void queryClient.invalidateQueries({
                  queryKey: ['company', scope.companyId, 'images'],
                })
                navigate(`/imagens/${image.id}`, {
                  replace: true,
                  state: { imageSaved: 'Imagem enviada com sucesso.' },
                })
              },
            })
          }}
        >
          {(message || mutation.error) && (
            <p className="alert" role="alert">
              {message || mutation.error?.message}
            </p>
          )}
          <label>
            Arquivo de imagem
            <input
              className="field-input library-file"
              type="file"
              accept={imageMimeTypes.join(',')}
              disabled={mutation.isPending}
              aria-describedby="image-file-hint"
              onChange={(event) => {
                const selected = event.target.files?.[0] ?? null
                setMessage('')
                mutation.reset()
                setFile(selected)
                if (selected && !name) setName(selected.name.replace(/\.[^.]+$/, '').slice(0, 120))
              }}
            />
          </label>
          <p id="image-file-hint" className="form-hint">
            Use PNG, JPEG ou WebP de até 5 MB.
          </p>
          {Boolean(preview) && file && (
            <div className="library-preview library-preview--upload">
              <BlobImage blob={file} alt="Prévia do arquivo selecionado" />
            </div>
          )}
          <label>
            Nome da imagem
            <input
              className="field-input"
              maxLength={120}
              value={name}
              onChange={(event) => setName(event.target.value)}
            />
          </label>
          <label>
            Texto alternativo
            <input
              className="field-input"
              maxLength={200}
              value={altText}
              onChange={(event) => setAltText(event.target.value)}
            />
          </label>
          <div className="form-actions">
            <Link className="button button--secondary" to="/imagens">
              Cancelar
            </Link>
            <Button type="submit" variant="primary" disabled={mutation.isPending}>
              <Upload size={16} /> {mutation.isPending ? 'Enviando…' : 'Enviar arquivo'}
            </Button>
          </div>
        </form>
      </section>
    </div>
  )
}
