import { useEffect, useMemo, useRef, useState } from 'react'
import { useMutation } from '@tanstack/react-query'
import {
  ArrowLeft,
  Maximize,
  Minimize,
  Minus,
  PanelLeft,
  Plus,
  Redo2,
  Scan,
  Save,
  Send,
  SlidersHorizontal,
  Undo2,
  X,
} from 'lucide-react'
import { Link, useParams } from 'react-router-dom'
import { queryClient } from '../../app/providers/session'
import { Busy, Button, Dialog, ErrorState, IconButton, Select } from '../../components/ui/controls'
import { approvalPermissions } from '../../contracts/approvals'
import type { FixtureModule, FixtureShelf } from '../../contracts/fixture-geometry'
import type { Product } from '../../contracts/operations'
import type {
  DraftDocument,
  DraftGeometry,
  DraftPlacementWrite,
  Placement,
  PlanogramDraft,
} from '../../contracts/planning'
import {
  defaultDraftDimensions,
  defaultModules,
  draftBounds,
  draftGeometryError,
  newShelf,
  removeModuleAndCloseGap,
  reorderModules,
} from '../../engine/fixture-geometry'
import {
  adjustPlacementsFacings,
  catalogPlacement,
  clampPlacementX,
  closePlacementGaps,
  insertShelfPlacement,
  insertShelfPlacements,
  layoutIssue,
  nextFreePlacement,
  noShelfSpace,
  orderPlacementsVisually,
  reorderShelfPlacements,
  shelfIndex,
  setPlacementsFacings,
  transferShelfPlacements,
} from '../../engine/planogram'
import { useCompanyQuery, useCompanyScope } from '../../hooks/use-company-query'
import { ApiError } from '../../services/api/client'
import { approvalsApi } from '../../services/api/approvals'
import { planningApi } from '../../services/api/planning'
import { workspaceApi } from '../../services/api/workspace'
import { useMembership, useWorkspace } from '../../stores/workspace'
import { statusLabels } from '../dashboard/labels'
import { PlanogramBadge } from '../dashboard/status'
import { EditorCatalog, EditorInspector } from './EditorPanels'
import { EditorStructure } from './EditorStructure'
import { PlanogramPdfButton } from './PlanogramPdfButton'
import { PlanogramStage } from './PlanogramStage'
import type { CatalogDrag, PlacementSelectionMode, StructureSelection } from './PlanogramStage'
import { limitStageZoom, stagePixelsPerMillimeter, stageZoomSteps } from './stage-scale'

type EditablePlacement = Placement & Pick<DraftPlacementWrite, 'copiedFrom'>

type EditorClipboard =
  | { kind: 'placement' | 'group' | 'shelf'; items: EditablePlacement[] }
  | { kind: 'cut'; ids: string[] }

interface EditorLayout {
  geometry: DraftGeometry
  placements: EditablePlacement[]
}

interface History {
  past: EditorLayout[]
  current: EditorLayout
  future: EditorLayout[]
}

function documentLayout(document: DraftDocument): EditorLayout {
  const { dimensions, modules } = document.equipment.geometry
  return { geometry: { dimensions, modules }, placements: document.placements }
}

function positions(items: EditablePlacement[]): DraftPlacementWrite[] {
  return items.map(
    ({ id, productId, shelfId, x, facings, rows, stacks, rotation, copiedFrom }) => ({
      id,
      productId,
      shelfId,
      x,
      facings,
      rows,
      stacks,
      rotation,
      copiedFrom,
    }),
  )
}

type EditorArea = 'catalog' | 'inspector' | 'stage'

function DraftEditor({
  record,
  storeName,
  reload,
}: {
  record: PlanogramDraft
  storeName?: string
  reload: () => Promise<PlanogramDraft | undefined>
}) {
  const { planogram, document } = record
  const session = useWorkspace((state) => state.session)
  const scope = useCompanyScope()
  const permissions = useMembership()?.permissions ?? []
  const canReview = approvalPermissions.every((permission) => permissions.includes(permission))
  const draftKey = ['company', scope.companyId, 'draft', planogram.id, scope.storeIds ?? []]
  const editable =
    permissions.includes('PLANOGRAM_EDIT') &&
    planogram.status === 'draft' &&
    record.projectStatus !== 'archived'
  const [baseline, setBaseline] = useState(document)
  const [history, setHistory] = useState<History>(() => ({
    past: [],
    current: documentLayout(document),
    future: [],
  }))
  const [selectedIds, setSelectedIds] = useState<string[]>([])
  const selectionAnchor = useRef('')
  const [selection, setStructure] = useState<StructureSelection | null>(null)
  const [deleting, setDeleting] = useState<StructureSelection | null>(null)
  const [clipboard, setClipboard] = useState<EditorClipboard | null>(null)
  const [activeShelf, setShelf] = useState('')
  const [zoom, setZoom] = useState(100)
  const [fullScreen, setFullScreen] = useState(false)
  const [catalogOpen, setCatalogOpen] = useState<boolean>()
  const [wideEditor, setWideEditor] = useState(() => window.innerWidth >= 680)
  const [inspectorOpen, setInspectorOpen] = useState(false)
  const [focusMode, setFocusMode] = useState(false)
  const editorRef = useRef<HTMLDivElement>(null)
  const viewportRef = useRef<HTMLDivElement>(null)
  const catalogRef = useRef<HTMLDivElement>(null)
  const inspectorRef = useRef<HTMLDivElement>(null)
  const showCatalog = (catalogOpen ?? wideEditor) && !focusMode
  const showInspector = inspectorOpen && !focusMode
  const catalogDrag = useRef<CatalogDrag>(null)
  const revealModule = useRef('')
  const [message, setMessage] = useState<{ text: string; error: boolean; area?: EditorArea }>()
  const [reloading, setReloading] = useState(false)
  const { geometry, placements } = history.current
  const ordered = useMemo(() => [...geometry.modules].sort((a, b) => a.x - b.x), [geometry.modules])
  const shelves = useMemo(() => shelfIndex(geometry.modules), [geometry.modules])
  const shelfId = shelves.has(activeShelf) ? activeShelf : (shelves.keys().next().value ?? '')
  const geometryChanged =
    JSON.stringify(geometry) !== JSON.stringify(documentLayout(baseline).geometry)
  const dirty =
    geometryChanged ||
    JSON.stringify(positions(placements)) !== JSON.stringify(positions(baseline.placements))
  const activeSelectedIds = selectedIds.filter((id) => placements.some((item) => item.id === id))
  const selectedId = activeSelectedIds.at(-1) ?? ''
  const selected = placements.find((item) => item.id === selectedId)
  const selectedShelf = selection?.kind === 'shelf' ? shelves.get(selection.id) : undefined
  const selectedModule =
    selectedShelf?.module ??
    (selection?.kind === 'module'
      ? ordered.find((module) => module.id === selection.id)
      : undefined)
  const mutation = useMutation({
    mutationFn: () =>
      planningApi.saveDraft(scope, planogram.id, {
        revision: baseline.revision,
        placements: positions(placements),
        ...(geometryChanged ? { geometry } : {}),
      }),
    onSuccess: (result) => {
      const current = useWorkspace.getState()
      if (current.phase !== 'ready' || current.session !== session) return
      const saved = new Map(result.document.placements.map((item) => [item.id, item]))
      function refreshProducts(items: EditablePlacement[]) {
        return items.map((item) => {
          const canonical = saved.get(item.id)
          return canonical?.productId === item.productId
            ? { ...item, product: canonical.product }
            : item
        })
      }
      setBaseline(result.document)
      function refreshLayout(layout: EditorLayout) {
        return { ...layout, placements: refreshProducts(layout.placements) }
      }
      setHistory((previous) => ({
        past: previous.past.map(refreshLayout),
        current: documentLayout(result.document),
        future: previous.future.map(refreshLayout),
      }))
      setMessage({ text: 'Rascunho salvo com sucesso.', error: false })
      queryClient.setQueryData(draftKey, result)
      void queryClient.invalidateQueries({ queryKey: ['company', scope.companyId] })
    },
  })
  const submission = useMutation({
    mutationFn: () => approvalsApi.submit(scope, planogram.id, baseline.revision),
    onSuccess: (approval) => {
      const current = useWorkspace.getState()
      if (current.phase !== 'ready' || current.session !== session) return
      const latest = { ...baseline, revision: approval.draftRevision + 1 }
      setBaseline(latest)
      setMessage({ text: 'Planograma enviado para aprovação.', error: false })
      queryClient.setQueryData<PlanogramDraft>(draftKey, {
        ...record,
        document: latest,
        planogram: {
          ...planogram,
          status: 'review',
          updatedAt: approval.submittedAt,
          latestApproval: { id: approval.id, status: approval.status, comment: approval.comment },
        },
      })
      void queryClient.invalidateQueries({ queryKey: ['company', scope.companyId] })
    },
  })
  const requestError = submission.error ?? mutation.error
  const hasNewerRevision = document.revision > baseline.revision
  const stale =
    (dirty && hasNewerRevision) ||
    (requestError instanceof ApiError && requestError.code === 'STALE_DRAFT')
  const canWork =
    editable && !hasNewerRevision && !mutation.isPending && !submission.isPending && !reloading

  useEffect(() => {
    const editor = editorRef.current
    if (!editor) return
    const observer = new ResizeObserver(([entry]) => setWideEditor(entry.contentRect.width >= 660))
    observer.observe(editor)
    return () => observer.disconnect()
  }, [])

  useEffect(() => {
    if (!selection || selection.id !== revealModule.current) return
    revealModule.current = ''
    const viewport = viewportRef.current
    const handle = viewport?.querySelector(`[data-module-id="${CSS.escape(selection.id)}"]`)
    if (!viewport || !handle) return
    const overflow = handle.getBoundingClientRect().right - viewport.getBoundingClientRect().right
    if (overflow > 0) viewport.scrollLeft += overflow + 12
  }, [selection])

  useEffect(() => {
    const editor = editorRef.current
    let native = false
    const sync = () => {
      const active = window.document.fullscreenElement === editor
      if (native && !active) setFullScreen(false)
      native = active
    }
    window.document.addEventListener('fullscreenchange', sync)
    return () => window.document.removeEventListener('fullscreenchange', sync)
  }, [])

  async function toggleFullScreen() {
    if (fullScreen) {
      if (window.document.fullscreenElement === editorRef.current)
        await window.document.exitFullscreen()
      setFullScreen(false)
    } else {
      setFullScreen(true)
      if (window.document.fullscreenEnabled)
        await editorRef.current?.requestFullscreen?.().catch(() => undefined)
    }
  }

  function toggleCatalog() {
    if (focusMode) setInspectorOpen(false)
    setFocusMode(false)
    setCatalogOpen(!showCatalog)
    if (!showCatalog) {
      requestAnimationFrame(() => {
        catalogRef.current?.querySelector<HTMLInputElement>('input[type="search"]')?.focus()
      })
    }
  }

  function closeInspector() {
    setInspectorOpen(false)
    editorRef.current
      ?.querySelector<HTMLButtonElement>('[aria-controls="planogram-inspector"]')
      ?.focus()
  }

  function toggleInspector() {
    if (focusMode) setCatalogOpen(false)
    setFocusMode(false)
    if (showInspector) closeInspector()
    else {
      setInspectorOpen(true)
      requestAnimationFrame(() => {
        inspectorRef.current
          ?.querySelector<HTMLButtonElement>('button')
          ?.focus({ preventScroll: true })
      })
    }
  }

  function fitDrawing() {
    const viewport = viewportRef.current
    if (!viewport || !geometry.modules.length) return
    const style = getComputedStyle(viewport)
    const width =
      viewport.clientWidth - parseFloat(style.paddingLeft) - parseFloat(style.paddingRight)
    const height =
      viewport.clientHeight - parseFloat(style.paddingTop) - parseFloat(style.paddingBottom)
    const scale = Math.min(width / geometry.dimensions.width, height / geometry.dimensions.height)
    setZoom(limitStageZoom(Math.floor((100 * scale) / stagePixelsPerMillimeter)))
    viewport.scrollTo(0, 0)
  }

  useEffect(() => {
    if (dirty || !hasNewerRevision) return
    setBaseline(document)
    setHistory({ past: [], current: documentLayout(document), future: [] })
  }, [dirty, document, hasNewerRevision])

  useEffect(() => {
    if (!dirty) return
    const warn = (event: BeforeUnloadEvent) => event.preventDefault()
    window.addEventListener('beforeunload', warn)
    return () => window.removeEventListener('beforeunload', warn)
  }, [dirty])

  function recordLayout(next: EditorLayout) {
    setMessage(undefined)
    if (!stale) {
      mutation.reset()
      submission.reset()
    }
    if (
      JSON.stringify(next.geometry) !== JSON.stringify(geometry) ||
      JSON.stringify(positions(next.placements)) !== JSON.stringify(positions(placements))
    )
      setHistory({ past: [...history.past.slice(-59), history.current], current: next, future: [] })
  }

  function commit(next: EditablePlacement[], area?: EditorArea) {
    if (!canWork) return false
    const arranged = closePlacementGaps(placements, next)
    const issue = layoutIssue(shelves, arranged)
    if (issue) {
      setMessage({ text: issue, error: true, area })
      return false
    }
    recordLayout({ geometry, placements: arranged })
    return true
  }

  function commitStructure(
    modules: FixtureModule[],
    nextPlacements = placements,
    area: EditorArea = 'stage',
  ) {
    if (!canWork) return false
    const dimensions = draftBounds(modules)
    const issue =
      draftGeometryError(dimensions, modules) ?? layoutIssue(shelfIndex(modules), nextPlacements)
    if (issue) {
      setMessage({ text: issue, error: true, area })
      return false
    }
    recordLayout({ geometry: { dimensions, modules }, placements: nextPlacements })
    return true
  }

  function selectPlacement(id: string, mode: PlacementSelectionMode = 'replace') {
    if (id && (mode === 'range' || mode === 'range-add')) {
      const ids = orderPlacementsVisually(placements, shelves).map((item) => item.id)
      const anchor = ids.includes(selectionAnchor.current)
        ? selectionAnchor.current
        : selectedId || id
      const start = ids.indexOf(anchor)
      const end = ids.indexOf(id)
      if (start < 0 || end < 0) return
      const range = ids.slice(Math.min(start, end), Math.max(start, end) + 1)
      selectionAnchor.current = anchor
      setSelectedIds((previous) => {
        const next =
          mode === 'range-add'
            ? [...new Set([...previous.filter((key) => ids.includes(key)), ...range])]
            : range
        return [...next.filter((key) => key !== id), id]
      })
      setStructure(null)
      const item = placements.find((placement) => placement.id === id)
      if (item) setShelf(item.shelfId)
      return
    }
    if (mode !== 'preserve' || !activeSelectedIds.includes(id)) selectionAnchor.current = id
    setSelectedIds((previous) => {
      const retained = previous.filter(
        (key) => key !== id && placements.some((item) => item.id === key),
      )
      if (!id) return []
      if (mode === 'toggle') return previous.includes(id) ? retained : [...retained, id]
      return mode === 'preserve' && previous.includes(id) ? [...retained, id] : [id]
    })
    setStructure(null)
    const item = placements.find((placement) => placement.id === id)
    if (item) setShelf(item.shelfId)
  }

  function selectStructure(target: StructureSelection) {
    selectionAnchor.current = ''
    setSelectedIds([])
    setStructure(target)
    if (target.kind === 'shelf') setShelf(target.id)
  }

  function focusDrawing() {
    requestAnimationFrame(() => viewportRef.current?.focus())
  }

  function addModule(source?: FixtureModule) {
    const id = crypto.randomUUID()
    const [standard] = defaultModules({ id, dimensions: defaultDraftDimensions, shelfCount: 5 })
    let number = geometry.modules.length + 1
    const names = new Set(geometry.modules.map((module) => module.name))
    while (names.has(`Módulo ${number}`)) number++
    const module = {
      ...(source ?? standard),
      id,
      name: `Módulo ${number}`,
      x: ordered.length ? draftBounds(ordered).width : 0,
      shelves: source
        ? source.shelves.map((shelf) => ({ ...shelf, id: crypto.randomUUID() }))
        : standard.shelves,
    }
    if (commitStructure([...ordered, module])) {
      revealModule.current = id
      selectStructure({ kind: 'module', id })
    }
  }

  function addShelf(module: FixtureModule) {
    const shelf = newShelf(module, crypto.randomUUID())
    if (!shelf) {
      setMessage({
        text: 'Ajuste a altura da gôndola para abrir espaço para outra prateleira.',
        error: true,
        area: 'inspector',
      })
      return
    }
    if (
      commitStructure(
        ordered.map((item) =>
          item.id === module.id ? { ...item, shelves: [...item.shelves, shelf] } : item,
        ),
        placements,
        'inspector',
      )
    )
      selectStructure({ kind: 'shelf', id: shelf.id })
  }

  function updateModule(next: FixtureModule) {
    const index = ordered.findIndex((item) => item.id === next.id)
    if (index < 0) return
    const change = next.width - ordered[index].width
    commitStructure(
      ordered.map((item, position) => {
        if (position === index) return next
        return position > index ? { ...item, x: Math.round((item.x + change) * 100) / 100 } : item
      }),
      placements,
      'inspector',
    )
  }

  function updateShelf(next: FixtureShelf, area: EditorArea = 'inspector') {
    const parent = shelves.get(next.id)?.module
    if (!parent) return
    commitStructure(
      ordered.map((item) =>
        item.id === parent.id
          ? { ...item, shelves: item.shelves.map((shelf) => (shelf.id === next.id ? next : shelf)) }
          : item,
      ),
      placements,
      area,
    )
  }

  function moveModule(id: string, index: number) {
    const next = reorderModules(ordered, id, index)
    if (next !== ordered) commitStructure(next)
  }

  function moveShelf(id: string, amount: number) {
    const shelf = shelves.get(id)?.shelf
    if (shelf)
      updateShelf(
        { ...shelf, elevation: Math.round((shelf.elevation + amount) * 100) / 100 },
        'stage',
      )
  }

  function moveProduct(id: string, x: number, destination: string) {
    const item = placements.find((candidate) => candidate.id === id)
    const shelf = shelves.get(destination)?.shelf
    if (
      item &&
      shelf &&
      commit(
        placements.map((candidate) =>
          candidate.id === id
            ? { ...candidate, x: clampPlacementX(candidate, shelf, x), shelfId: destination }
            : candidate,
        ),
        'stage',
      )
    )
      setShelf(destination)
  }

  function applyPlacement(updated: Placement) {
    const original = placements.find((item) => item.id === updated.id)
    const shelf = shelves.get(updated.shelfId)?.shelf
    if (!original || !shelf) return
    const next =
      original.shelfId === updated.shelfId
        ? { ...original, ...updated, x: clampPlacementX(updated, shelf) }
        : nextFreePlacement(
            shelves,
            placements.filter((item) => item.id !== updated.id),
            { ...original, ...updated },
          )
    if (!next) {
      setMessage({ text: noShelfSpace(updated.product.name), error: true, area: 'inspector' })
      return
    }
    if (
      commit(
        placements.map((item) => (item.id === updated.id ? next : item)),
        'inspector',
      )
    )
      setShelf(next.shelfId)
  }

  function setSelectedFacings(facings: number) {
    if (!canWork || !activeSelectedIds.length) return
    const next = setPlacementsFacings(placements, activeSelectedIds, facings)
    if (next === placements) return
    if (commit(next, 'stage')) {
      setMessage({
        text: `${facings} ${facings === 1 ? 'frente definida' : 'frentes definidas'}${activeSelectedIds.length > 1 ? ` em ${activeSelectedIds.length} exposições` : ''}.`,
        error: false,
      })
    }
  }

  function adjustSelectedFacings(direction: -1 | 1) {
    if (!canWork || !activeSelectedIds.length) return
    const next = adjustPlacementsFacings(placements, activeSelectedIds, direction)
    if (next === placements) return
    if (commit(next, 'stage')) {
      setMessage({
        text: `Frentes ${direction === 1 ? 'aumentadas' : 'reduzidas'}${activeSelectedIds.length > 1 ? ` em ${activeSelectedIds.length} exposições` : ''}.`,
        error: false,
      })
    }
  }

  function transferProduct(ids: readonly string[], destination: string, index: number) {
    if (commit(transferShelfPlacements(placements, ids, destination, index), 'stage'))
      setShelf(destination)
  }

  function affectedShelves(target: StructureSelection) {
    if (target.kind === 'shelf') return new Set([target.id])
    return new Set(ordered.find((item) => item.id === target.id)?.shelves.map((shelf) => shelf.id))
  }

  function removeStructure(target: StructureSelection, confirmed = false) {
    if (!canWork) return
    const affected = affectedShelves(target)
    const retained = placements.filter((item) => !affected.has(item.shelfId))
    if (!confirmed && retained.length < placements.length) {
      setDeleting(target)
      return
    }
    const modules =
      target.kind === 'module'
        ? removeModuleAndCloseGap(ordered, target.id)
        : ordered.map((item) => ({
            ...item,
            shelves: item.shelves.filter((shelf) => shelf.id !== target.id),
          }))
    if (commitStructure(modules, retained)) {
      setStructure(null)
      setDeleting(null)
      focusDrawing()
    }
  }

  function copyProducts() {
    if (!canWork) return
    const items = selectedShelf
      ? placements.filter((item) => item.shelfId === selectedShelf.shelf.id)
      : orderPlacementsVisually(
          placements.filter((item) => activeSelectedIds.includes(item.id)),
          shelves,
        )
    if (!items.length) {
      setMessage({
        text: 'Selecione uma exposição ou uma prateleira com produtos para copiar.',
        error: true,
      })
      return
    }
    setClipboard({
      kind: selectedShelf ? 'shelf' : items.length > 1 ? 'group' : 'placement',
      items: structuredClone(items),
    })
    setMessage({
      text: items.length === 1 ? '1 exposição copiada.' : `${items.length} exposições copiadas.`,
      error: false,
    })
  }

  function cutProducts() {
    if (!canWork || !activeSelectedIds.length) return
    const ids = orderPlacementsVisually(
      placements.filter((item) => activeSelectedIds.includes(item.id)),
      shelves,
    ).map((item) => item.id)
    setClipboard({ kind: 'cut', ids })
    setMessage({
      text: `${ids.length === 1 ? '1 exposição pronta' : `${ids.length} exposições prontas`} para recortar. Selecione o destino e use Ctrl+V.`,
      error: false,
    })
  }

  function cancelCut() {
    if (clipboard?.kind !== 'cut') return
    setClipboard(null)
    setMessage({ text: 'Recorte cancelado.', error: false })
  }

  function pasteIndex(destination: string, excludedIds: readonly string[] = []) {
    const neighbors = placements
      .filter((item) => item.shelfId === destination && !excludedIds.includes(item.id))
      .sort((a, b) => a.x - b.x)
    return selectedShelf
      ? 0
      : Math.max(
          0,
          neighbors.findIndex((item) => activeSelectedIds.includes(item.id)),
        )
  }

  function pasteProducts() {
    const destination = selectedShelf?.shelf.id ?? selected?.shelfId
    if (!canWork || !clipboard) return
    if (!destination) {
      setMessage({ text: 'Selecione a prateleira de destino.', error: true })
      return
    }
    if (clipboard.kind === 'cut') {
      const currentIds = new Set(placements.map((item) => item.id))
      if (clipboard.ids.some((id) => !currentIds.has(id))) {
        setClipboard(null)
        setMessage({
          text: 'Uma exposição do recorte não está mais disponível. Selecione os produtos novamente.',
          error: true,
          area: 'stage',
        })
        return
      }
      const next = transferShelfPlacements(
        placements,
        clipboard.ids,
        destination,
        pasteIndex(destination, clipboard.ids),
      )
      if (commit(next, 'stage')) {
        selectionAnchor.current = clipboard.ids.at(-1) ?? ''
        setSelectedIds([...clipboard.ids])
        setStructure(null)
        setShelf(destination)
        setClipboard(null)
        setMessage({
          text:
            clipboard.ids.length === 1
              ? '1 exposição movida.'
              : `${clipboard.ids.length} exposições movidas.`,
          error: false,
        })
        focusDrawing()
      }
      return
    }
    let copied: EditablePlacement[] = clipboard.items.map((item) => ({
      ...item,
      id: crypto.randomUUID(),
      shelfId: destination,
      copiedFrom: item.copiedFrom ?? item.id,
    }))
    if (
      clipboard.kind === 'placement' &&
      clipboard.items[0].shelfId === destination &&
      layoutIssue(shelves, [...placements, ...copied])
    ) {
      const free = nextFreePlacement(shelves, placements, copied[0])
      if (free) copied = [{ ...copied[0], ...free }]
    }
    let next = [...placements, ...copied]
    if (clipboard.kind === 'group') {
      next = insertShelfPlacements(placements, copied, pasteIndex(destination))
    }
    if (commit(next, 'stage')) {
      if (clipboard.kind === 'group') {
        selectionAnchor.current = copied.at(-1)?.id ?? ''
        setSelectedIds(copied.map((item) => item.id))
        setStructure(null)
        setShelf(destination)
        focusDrawing()
      }
      setMessage({
        text: copied.length === 1 ? '1 exposição colada.' : `${copied.length} exposições coladas.`,
        error: false,
      })
    }
  }

  function undo() {
    const previous = history.past.at(-1)
    if (!canWork || !previous) return
    setHistory({
      past: history.past.slice(0, -1),
      current: previous,
      future: [history.current, ...history.future],
    })
    setMessage(undefined)
  }

  function redo() {
    const next = history.future[0]
    if (!canWork || !next) return
    setHistory({
      past: [...history.past, history.current],
      current: next,
      future: history.future.slice(1),
    })
    setMessage(undefined)
  }

  function insertProduct(item: Placement, area: 'catalog' | 'stage', index?: number) {
    const next =
      index === undefined ? [...placements, item] : insertShelfPlacement(placements, item, index)
    if (!commit(next, area)) return
    selectionAnchor.current = item.id
    setSelectedIds([item.id])
    setStructure(null)
    setShelf(item.shelfId)
  }

  function add(product: Product) {
    if (!canWork || !shelfId) return
    const candidate = catalogPlacement(product, shelfId)
    if (!candidate) return
    const item = nextFreePlacement(shelves, placements, candidate)
    if (!item) {
      setMessage({
        text: noShelfSpace(product.name),
        error: true,
        area: 'catalog',
      })
      return
    }
    insertProduct(item, 'catalog')
  }

  function save() {
    if (!canWork || !dirty || stale) return
    const issue = layoutIssue(shelves, placements)
    if (issue) setMessage({ text: issue, error: true })
    else {
      setMessage(undefined)
      submission.reset()
      mutation.mutate()
    }
  }

  function sendForApproval() {
    if (!canWork || dirty || stale || !placements.length) return
    setMessage(undefined)
    mutation.reset()
    submission.mutate()
  }

  async function loadLatest() {
    setReloading(true)
    try {
      const latest = await reload()
      if (!latest) return
      setBaseline(latest.document)
      setHistory({ past: [], current: documentLayout(latest.document), future: [] })
      setSelectedIds([])
      selectionAnchor.current = ''
      setStructure(null)
      setClipboard(null)
      setShelf('')
      mutation.reset()
      submission.reset()
      setMessage({ text: 'Versão atual carregada.', error: false })
    } finally {
      setReloading(false)
    }
  }

  const count = placements.reduce((sum, item) => sum + item.facings * item.rows * item.stacks, 0)
  const zoomOptions = stageZoomSteps.includes(zoom)
    ? stageZoomSteps
    : [...stageZoomSteps, zoom].sort((a, b) => a - b)
  const lowerZoom = stageZoomSteps.filter((step) => step < zoom).at(-1)
  const higherZoom = stageZoomSteps.find((step) => step > zoom)
  const fullScreenLabel = fullScreen ? 'Sair da tela cheia' : 'Tela cheia'
  return (
    <div
      ref={editorRef}
      className={`page-container planogram-editor${fullScreen ? ' planogram-editor--fullscreen' : ''}`}
      onKeyDown={(event) => {
        const target = event.target as HTMLElement
        if (event.key === 'Escape' && !target.closest('dialog')) {
          if (clipboard?.kind === 'cut') {
            event.preventDefault()
            cancelCut()
          } else if (showInspector) {
            event.preventDefault()
            closeInspector()
          } else if (focusMode) {
            event.preventDefault()
            setFocusMode(false)
          } else if (fullScreen && !window.document.fullscreenElement) {
            setFullScreen(false)
          }
          return
        }
        if (
          event.defaultPrevented ||
          target.closest('input, select, textarea, [contenteditable], dialog')
        )
          return
        const command = event.ctrlKey || event.metaKey
        const key = event.key.toLowerCase()
        const canChangeFacings =
          !command && !event.altKey && !event.shiftKey && canWork && activeSelectedIds.length > 0
        if (canChangeFacings && (key === 'arrowleft' || key === 'arrowright')) {
          event.preventDefault()
          adjustSelectedFacings(key === 'arrowright' ? 1 : -1)
        } else if (canChangeFacings && /^[1-9]$/.test(key)) {
          event.preventDefault()
          if (!event.repeat) setSelectedFacings(Number(key))
        } else if (command && ['z', 's', 'y'].includes(key)) {
          event.preventDefault()
          if (key === 's') save()
          else if (key === 'y' || event.shiftKey) redo()
          else undo()
        } else if (
          command &&
          (key === 'c' || key === 'x') &&
          canWork &&
          (key === 'c' ? selected || selectedShelf : activeSelectedIds.length > 0) &&
          !window.getSelection()?.toString()
        ) {
          event.preventDefault()
          if (key === 'x') cutProducts()
          else copyProducts()
        } else if (command && key === 'v' && canWork && clipboard) {
          event.preventDefault()
          pasteProducts()
        } else if (!command && key === 'delete' && canWork) {
          if (activeSelectedIds.length) {
            event.preventDefault()
            const ids = new Set(activeSelectedIds)
            if (
              commit(
                placements.filter((item) => !ids.has(item.id)),
                'stage',
              )
            ) {
              setMessage({
                text:
                  ids.size === 1 ? '1 exposição removida.' : `${ids.size} exposições removidas.`,
                error: false,
              })
              focusDrawing()
            }
          } else if (selection && selectedModule) {
            event.preventDefault()
            removeStructure(selection)
          }
        }
      }}
    >
      <header className="planogram-editor__header">
        <Link
          to={
            planogram.projectId
              ? `/projetos/${planogram.projectId}`
              : `/planogramas?loja=${encodeURIComponent(document.storeId)}`
          }
          className="panel-link detail-back"
          onClick={(event) => {
            if (dirty && !window.confirm('Descartar as alterações que ainda não foram salvas?'))
              event.preventDefault()
          }}
        >
          <ArrowLeft size={15} /> {planogram.projectId ? 'Projeto' : 'Planogramas'}
        </Link>
        <div className="page-heading">
          <div>
            <h1>{planogram.name}</h1>
            <p>
              {[planogram.code, storeName, planogram.category, planogram.owner]
                .filter(Boolean)
                .join(' · ')}
            </p>
          </div>
          <div className="planning-actions">
            {editable ? (
              <>
                <Button variant="primary" disabled={!canWork || !dirty || stale} onClick={save}>
                  <Save size={16} /> {mutation.isPending ? 'Salvando…' : 'Salvar rascunho'}
                </Button>
                <Button
                  disabled={!canWork || dirty || stale || !placements.length}
                  onClick={sendForApproval}
                >
                  <Send size={16} /> {submission.isPending ? 'Enviando…' : 'Enviar para aprovação'}
                </Button>
              </>
            ) : (
              <PlanogramBadge status={planogram.status} />
            )}
            <PlanogramPdfButton
              storeId={document.storeId}
              input={{
                name: planogram.name,
                code: planogram.code,
                store: storeName ?? '',
                category: planogram.category,
                revisionLabel: `v${planogram.version} / Revisão ${baseline.revision} / ${dirty ? 'Rascunho com alterações locais' : statusLabels[planogram.status]}`,
                geometry,
                placements,
              }}
            />
            {canReview && planogram.latestApproval && planogram.status !== 'draft' && (
              <Link
                className="button button--secondary"
                to={`/aprovacoes/${planogram.latestApproval.id}`}
              >
                Ver aprovação
              </Link>
            )}
          </div>
        </div>
      </header>
      <div className="panel planogram-toolbar">
        <div className="planning-actions">
          <Button
            className="planogram-toolbar__compact-action"
            aria-label={fullScreenLabel}
            title={fullScreenLabel}
            aria-pressed={fullScreen}
            onClick={() => void toggleFullScreen()}
          >
            {fullScreen ? <Minimize size={16} /> : <Maximize size={16} />}
            <span>{fullScreenLabel}</span>
          </Button>
          <Button
            aria-expanded={showCatalog}
            aria-controls="planogram-catalog"
            onClick={toggleCatalog}
          >
            <PanelLeft size={16} /> Produtos
          </Button>
          <Button
            aria-expanded={showInspector}
            aria-controls="planogram-inspector"
            onClick={toggleInspector}
          >
            <SlidersHorizontal size={16} /> Propriedades
          </Button>
          <Button aria-pressed={focusMode} onClick={() => setFocusMode(!focusMode)}>
            <Scan size={16} /> Modo foco
          </Button>
          <Button
            className="planogram-toolbar__compact-action"
            aria-label="Desfazer"
            title="Desfazer"
            disabled={!canWork || !history.past.length}
            onClick={undo}
          >
            <Undo2 size={16} /> <span>Desfazer</span>
          </Button>
          <Button
            className="planogram-toolbar__compact-action"
            aria-label="Refazer"
            title="Refazer"
            disabled={!canWork || !history.future.length}
            onClick={redo}
          >
            <Redo2 size={16} /> <span>Refazer</span>
          </Button>
        </div>
        <div
          className="planning-actions planogram-zoom"
          role="group"
          aria-label="Controles de zoom"
        >
          <IconButton
            label="Reduzir zoom"
            disabled={lowerZoom === undefined}
            onClick={() => lowerZoom !== undefined && setZoom(lowerZoom)}
          >
            <Minus size={16} />
          </IconButton>
          <Select
            aria-label="Zoom do planograma"
            value={zoom}
            onChange={(event) => setZoom(Number(event.target.value))}
          >
            {zoomOptions.map((value) => (
              <option value={value} key={value}>
                {value}%
              </option>
            ))}
          </Select>
          <IconButton
            label="Ampliar zoom"
            disabled={higherZoom === undefined}
            onClick={() => higherZoom !== undefined && setZoom(higherZoom)}
          >
            <Plus size={16} />
          </IconButton>
          <Button onClick={fitDrawing} disabled={!geometry.modules.length}>
            Ajustar à tela
          </Button>
        </div>
        <span className="form-hint" role="status">
          {!editable ? 'Somente leitura' : dirty ? 'Alterações pendentes' : 'Rascunho salvo'} ·
          Revisão {baseline.revision}
        </span>
      </div>
      {requestError && (
        <p className="alert" role="alert">
          {requestError.message}
        </p>
      )}
      {planogram.latestApproval?.status === 'returned' && (
        <p className="alert" role="status">
          <strong>Ajustes solicitados</strong> · {planogram.latestApproval.comment}
        </p>
      )}
      {stale && (
        <Button disabled={reloading} onClick={() => void loadLatest()}>
          Descartar alterações e carregar versão atual
        </Button>
      )}
      {message && !message.area && (
        <p
          className={message.error ? 'alert' : 'success'}
          role={message.error ? 'alert' : 'status'}
        >
          {message.text}
        </p>
      )}
      <div className="planogram-workspace" data-catalog-open={showCatalog}>
        <PlanogramStage
          equipment={{
            ...baseline.equipment,
            geometry: { ...geometry, revision: baseline.equipment.geometry.revision },
          }}
          placements={placements}
          shelves={shelves}
          selected={selectedId}
          selectedIds={activeSelectedIds}
          cut={clipboard?.kind === 'cut' ? { ids: clipboard.ids, cancel: cancelCut } : undefined}
          zoom={zoom}
          onZoomChange={setZoom}
          editable={canWork}
          select={selectPlacement}
          issue={message?.area === 'stage' ? message.text : undefined}
          move={moveProduct}
          transfer={transferProduct}
          reorder={(id, index) => commit(reorderShelfPlacements(placements, id, index), 'stage')}
          catalogDrag={catalogDrag}
          viewportRef={viewportRef}
          dropProduct={(item, index) => insertProduct(item, 'stage', index)}
          report={(text) => setMessage({ text, error: true, area: 'stage' })}
          structure={
            canWork
              ? {
                  selection,
                  select: selectStructure,
                  addModule: () => addModule(),
                  moveModule,
                  moveShelf,
                }
              : undefined
          }
        />
        <div
          className="planogram-catalog-dock"
          id="planogram-catalog"
          ref={catalogRef}
          hidden={!showCatalog}
        >
          <EditorCatalog
            category={baseline.equipment.assignmentId ? undefined : planogram.category}
            shelves={shelves}
            shelfId={shelfId}
            setShelf={(id) => selectStructure({ kind: 'shelf', id })}
            add={add}
            drag={catalogDrag}
            editable={canWork}
            issue={message?.area === 'catalog' ? message.text : undefined}
          />
        </div>
        <div
          className="planogram-inspector"
          id="planogram-inspector"
          ref={inspectorRef}
          hidden={!showInspector}
        >
          <IconButton
            className="planogram-inspector__close"
            label="Fechar propriedades"
            onClick={closeInspector}
          >
            <X size={16} />
          </IconButton>
          {selectedModule && selection && canWork ? (
            <EditorStructure
              key={JSON.stringify([selectedModule, selectedShelf?.shelf.id])}
              module={selectedModule}
              shelf={selectedShelf?.shelf}
              addShelf={() => addShelf(selectedModule)}
              duplicate={() => addModule(selectedModule)}
              remove={() => removeStructure(selection)}
              move={(direction) =>
                moveModule(selectedModule.id, ordered.indexOf(selectedModule) + direction)
              }
              applyModule={updateModule}
              applyShelf={updateShelf}
              copy={copyProducts}
              paste={pasteProducts}
              canPaste={canWork && Boolean(clipboard)}
              issue={message?.area === 'inspector' ? message.text : undefined}
            />
          ) : (
            <EditorInspector
              placements={placements}
              selected={selected}
              shelves={shelves}
              editable={canWork}
              issue={message?.area === 'inspector' ? message.text : undefined}
              select={selectPlacement}
              apply={applyPlacement}
              remove={(id) => commit(placements.filter((item) => item.id !== id))}
            />
          )}
        </div>
      </div>
      <div className="panel planogram-summary">
        <strong>
          {placements.length} {placements.length === 1 ? 'exposição' : 'exposições'}
        </strong>
        <span>
          {count} {count === 1 ? 'unidade' : 'unidades'}
        </span>
        <span>
          {shelves.size} {shelves.size === 1 ? 'prateleira' : 'prateleiras'}
        </span>
      </div>
      {deleting && (
        <Dialog
          title={deleting.kind === 'shelf' ? 'Excluir prateleira' : 'Excluir gôndola'}
          close={() => setDeleting(null)}
        >
          <p>
            As exposições dessa estrutura serão removidas junto com ela. Você pode desfazer a
            alteração no editor.
          </p>
          <div className="form-actions">
            <Button onClick={() => setDeleting(null)}>Cancelar</Button>
            <Button variant="primary" onClick={() => removeStructure(deleting, true)}>
              Confirmar exclusão
            </Button>
          </div>
        </Dialog>
      )}
    </div>
  )
}

export default function PlanogramEditorPage() {
  const { id = '' } = useParams()
  const query = useCompanyQuery(['draft', id], (scope, signal) =>
    planningApi.draft(scope, id, signal),
  )
  const context = useCompanyQuery(['context'], workspaceApi.context, false)
  if (!query.data)
    return (
      <div className="page-container">
        <Link to={`/planogramas/${id}`} className="panel-link detail-back">
          <ArrowLeft size={15} /> Planograma
        </Link>
        {query.isError ? (
          <ErrorState error={query.error} retry={() => void query.refetch()} />
        ) : (
          <Busy />
        )}
      </div>
    )
  return (
    <>
      {query.isError && (
        <div className="page-container">
          <ErrorState error={query.error} retry={() => void query.refetch()} />
        </div>
      )}
      <DraftEditor
        key={id}
        record={query.data}
        storeName={
          context.data?.stores.find((store) => store.id === query.data?.document.storeId)?.name
        }
        reload={async () => {
          const latest = await query.refetch()
          return latest.isSuccess ? latest.data : undefined
        }}
      />
    </>
  )
}
