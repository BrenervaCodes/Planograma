import { useEffect, useId, useRef, useState } from 'react'
import type { ButtonHTMLAttributes, ReactNode, SelectHTMLAttributes } from 'react'
import { ChevronDown, LoaderCircle, X } from 'lucide-react'

export function Button({
  className = '',
  variant = 'secondary',
  type = 'button',
  ...props
}: ButtonHTMLAttributes<HTMLButtonElement> & { variant?: 'primary' | 'secondary' | 'ghost' }) {
  return <button type={type} className={`button button--${variant} ${className}`} {...props} />
}

export function IconButton({
  label,
  className = '',
  ...props
}: ButtonHTMLAttributes<HTMLButtonElement> & { label: string }) {
  return (
    <button
      type="button"
      aria-label={label}
      title={label}
      className={`icon-button ${className}`}
      {...props}
    />
  )
}

export function Select({
  children,
  className = '',
  ...props
}: SelectHTMLAttributes<HTMLSelectElement>) {
  return (
    <span className={`select-shell ${className}`}>
      <select {...props}>{children}</select>
      <ChevronDown size={14} aria-hidden="true" />
    </span>
  )
}

export function Badge({
  tone = 'neutral',
  children,
}: {
  tone?: 'neutral' | 'green' | 'amber' | 'blue'
  children: ReactNode
}) {
  return (
    <span className={`badge badge--${tone}`}>
      <i aria-hidden="true" />
      {children}
    </span>
  )
}

export function Busy({ label = 'Carregando…' }: { label?: string }) {
  return (
    <div className="feedback" role="status">
      <LoaderCircle size={19} className="spin" />
      {label}
    </div>
  )
}

export function ErrorState({ error, retry }: { error: unknown; retry?: () => void }) {
  const message =
    error instanceof Error ? error.message : 'Não foi possível carregar as informações.'
  return (
    <div className="feedback feedback--error" role="alert">
      <p>{message}</p>
      {retry && <Button onClick={retry}>Tentar novamente</Button>}
    </div>
  )
}

export function EmptyState({ children = 'Nenhum registro encontrado.' }: { children?: ReactNode }) {
  return <div className="feedback">{children}</div>
}

export function Dialog({
  title,
  close,
  children,
  className = '',
}: {
  title: string
  close: () => void
  children: ReactNode
  className?: string
}) {
  const dialog = useRef<HTMLDialogElement>(null)
  const titleId = useId()
  useEffect(() => {
    const element = dialog.current
    element?.showModal()
    return () => element?.close()
  }, [])

  return (
    <dialog
      ref={dialog}
      className={`dialog ${className}`}
      aria-labelledby={titleId}
      onCancel={(event) => {
        event.preventDefault()
        close()
      }}
      onClick={(event) => {
        if (event.target === event.currentTarget) close()
      }}
    >
      <section className="dialog__content">
        <div className="dialog__head">
          <h2 id={titleId}>{title}</h2>
          <IconButton label="Fechar" onClick={close}>
            <X size={18} />
          </IconButton>
        </div>
        {children}
      </section>
    </dialog>
  )
}

export function Popover({
  label,
  className = '',
  opener,
  children,
}: {
  label: string
  className?: string
  opener: ReactNode
  children: (close: () => void) => ReactNode
}) {
  const [open, setOpen] = useState(false)
  const container = useRef<HTMLDivElement>(null)
  const trigger = useRef<HTMLButtonElement>(null)
  const id = useId()

  useEffect(() => {
    if (!open) return
    const outside = (event: PointerEvent) => {
      if (event.target instanceof Node && !container.current?.contains(event.target)) setOpen(false)
    }
    const escape = (event: KeyboardEvent) => {
      if (event.key !== 'Escape') return
      setOpen(false)
      trigger.current?.focus()
    }
    document.addEventListener('pointerdown', outside)
    document.addEventListener('keydown', escape)
    return () => {
      document.removeEventListener('pointerdown', outside)
      document.removeEventListener('keydown', escape)
    }
  }, [open])

  return (
    <div className={`popover ${className}`} ref={container}>
      <button
        type="button"
        ref={trigger}
        className="popover__trigger"
        aria-label={label}
        aria-expanded={open}
        aria-controls={open ? id : undefined}
        onClick={() => setOpen(!open)}
      >
        {opener}
      </button>
      {open && (
        <div className="popover__panel" id={id}>
          {children(() => {
            setOpen(false)
            trigger.current?.focus()
          })}
        </div>
      )}
    </div>
  )
}
