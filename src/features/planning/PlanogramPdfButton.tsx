import { useEffect, useRef, useState } from 'react'
import { Download } from 'lucide-react'
import { Button } from '../../components/ui/controls'
import { draftGeometryError } from '../../engine/fixture-geometry'
import { layoutIssue, shelfIndex } from '../../engine/planogram'
import { useCompanyScope } from '../../hooks/use-company-query'
import { workspaceApi } from '../../services/api/workspace'
import { useMembership, useWorkspace } from '../../stores/workspace'
import type { PlanogramPdfInput } from './planogram-pdf'

function downloadPdf(blob: Blob, name: string) {
  const filename = name
    .normalize('NFD')
    .replace(/\p{Diacritic}/gu, '')
    .toLowerCase()
    .replace(/[^\p{L}\p{N}]+/gu, '-')
    .replace(/^-+|-+$/g, '')
    .slice(0, 100)
  const url = URL.createObjectURL(blob)
  const link = document.createElement('a')
  link.href = url
  link.download = `${filename || 'planograma'}.pdf`
  link.hidden = true
  document.body.append(link)
  link.click()
  link.remove()
  window.setTimeout(() => URL.revokeObjectURL(url), 30_000)
}

export function PlanogramPdfButton({
  input,
  storeId,
}: {
  input: PlanogramPdfInput
  storeId: string
}) {
  const scope = useCompanyScope(false)
  const session = useWorkspace((state) => state.session)
  const permissions = useMembership()?.permissions ?? []
  const active = useRef<AbortController | null>(null)
  const [pending, setPending] = useState(false)
  const [message, setMessage] = useState<{ text: string; error?: boolean }>()

  useEffect(
    () => () => {
      active.current?.abort()
      active.current = null
    },
    [session],
  )

  if (!permissions.includes('PLANOGRAM_EXPORT')) return null

  async function exportPdf() {
    if (active.current || !input.geometry.modules.length) return
    const { dimensions, modules } = input.geometry
    const issue =
      draftGeometryError(dimensions, modules) ?? layoutIssue(shelfIndex(modules), input.placements)
    if (issue) {
      setMessage({ text: issue, error: true })
      return
    }

    const controller = new AbortController()
    active.current = controller
    setPending(true)
    setMessage(undefined)
    try {
      const { createPlanogramPdf } = await import('./planogram-pdf')
      const includePhotos =
        permissions.includes('IMAGE_VIEW') && permissions.includes('PRODUCT_VIEW')
      const store =
        input.store || (await workspaceApi.store(scope, storeId, controller.signal)).name
      const { blob, unavailable } = await createPlanogramPdf(
        { ...input, store },
        scope,
        includePhotos,
        controller.signal,
      )
      const current = useWorkspace.getState()
      if (controller.signal.aborted || current.phase !== 'ready' || current.session !== session)
        return
      downloadPdf(blob, `${input.code} ${input.name}`)
      setMessage({
        text: unavailable
          ? 'PDF gerado. Algumas fotos ficaram indisponíveis e foram identificadas pelo SKU.'
          : 'PDF gerado.',
      })
    } catch {
      if (!controller.signal.aborted)
        setMessage({ text: 'Não foi possível gerar o PDF. Tente novamente.', error: true })
    } finally {
      if (active.current === controller) {
        active.current = null
        setPending(false)
      }
    }
  }

  return (
    <div className="planogram-export">
      <Button
        onClick={() => void exportPdf()}
        disabled={pending || input.geometry.modules.length === 0}
      >
        <Download size={16} /> {pending ? 'Gerando PDF…' : 'Exportar PDF'}
      </Button>
      {message && (
        <span
          className={message.error ? 'planogram-export__error' : 'form-hint'}
          role={message.error ? 'alert' : 'status'}
        >
          {message.text}
        </span>
      )}
    </div>
  )
}
