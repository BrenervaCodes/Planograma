import { useState } from 'react'
import { useMutation } from '@tanstack/react-query'
import { ArrowLeft, Upload } from 'lucide-react'
import { Link, useNavigate } from 'react-router-dom'
import { Button, Select } from '../../components/ui/controls'
import { csvUploadLimit } from '../../contracts/imports'
import type { CsvOptions } from '../../contracts/imports'
import { importsApi } from '../../services/api/imports'
import { useImportCache } from './import-cache'

const defaults: CsvOptions = { delimiter: ';', decimal: ',', encoding: 'utf-8' }

export default function NewImportPage() {
  const navigate = useNavigate()
  const cache = useImportCache()
  const [file, setFile] = useState<File | null>(null)
  const [message, setMessage] = useState('')
  const [options, setOptions] = useState(defaults)
  const mutation = useMutation({
    mutationFn: (selected: File) => importsApi.upload(cache.scope, selected, options),
  })

  return (
    <div className="page-container">
      <Link className="panel-link detail-back" to="/importacoes">
        <ArrowLeft size={15} /> Importações
      </Link>
      <div className="page-heading">
        <div>
          <h1>Importar produtos por CSV</h1>
          <p>Envie o arquivo para conferir as colunas e revisar as linhas antes de importar.</p>
        </div>
      </div>
      <section className="panel detail-panel" aria-labelledby="import-upload-title">
        <div className="panel-heading">
          <h2 id="import-upload-title">Arquivo e formato</h2>
        </div>
        <form
          className="store-form"
          noValidate
          onSubmit={(event) => {
            event.preventDefault()
            setMessage('')
            if (!file) {
              setMessage('Selecione um arquivo CSV.')
              return
            }
            if (!file.name.toLowerCase().endsWith('.csv')) {
              setMessage('O arquivo deve ter a extensão .csv.')
              return
            }
            if (file.size > csvUploadLimit) {
              setMessage('O CSV pode ter até 5 MB neste fluxo.')
              return
            }
            mutation.mutate(file, {
              onSuccess: (job) => {
                if (cache.remember(job)) navigate(`/importacoes/${job.id}`, { replace: true })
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
            Arquivo CSV
            <input
              className="field-input import-file"
              type="file"
              accept=".csv,text/csv"
              aria-describedby="import-file-hint"
              disabled={mutation.isPending}
              onChange={(event) => {
                setFile(event.target.files?.[0] ?? null)
                setMessage('')
                mutation.reset()
              }}
            />
          </label>
          <p className="form-hint" id="import-file-hint">
            Use um CSV de até 5 MB com cabeçalho na primeira linha. O SKU e o GTIN são lidos como
            texto.
          </p>
          <div className="store-form__grid">
            <label>
              Separador de colunas
              <Select
                value={options.delimiter}
                disabled={mutation.isPending}
                onChange={(event) =>
                  setOptions({
                    ...options,
                    delimiter: event.target.value as CsvOptions['delimiter'],
                  })
                }
              >
                <option value=";">Ponto e vírgula (;)</option>
                <option value=",">Vírgula (,)</option>
              </Select>
            </label>
            <label>
              Separador decimal
              <Select
                value={options.decimal}
                disabled={mutation.isPending}
                onChange={(event) =>
                  setOptions({ ...options, decimal: event.target.value as CsvOptions['decimal'] })
                }
              >
                <option value=",">Vírgula (,)</option>
                <option value=".">Ponto (.)</option>
              </Select>
            </label>
            <label>
              Codificação
              <Select
                value={options.encoding}
                disabled={mutation.isPending}
                onChange={(event) =>
                  setOptions({ ...options, encoding: event.target.value as CsvOptions['encoding'] })
                }
              >
                <option value="utf-8">UTF-8</option>
                <option value="windows-1252">Windows-1252</option>
              </Select>
            </label>
          </div>
          <div className="form-actions">
            <Link className="button button--secondary" to="/importacoes">
              Cancelar
            </Link>
            <Button type="submit" variant="primary" disabled={mutation.isPending}>
              <Upload size={16} /> {mutation.isPending ? 'Enviando…' : 'Enviar e mapear colunas'}
            </Button>
          </div>
        </form>
      </section>
    </div>
  )
}
