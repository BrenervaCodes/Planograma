import { useEffect, useRef } from 'react'
import { Image as ImageIcon } from 'lucide-react'
import { useImageContent, usePreviewVisibility } from '../../hooks/use-catalog-image'

export function BlobImage({ blob, alt }: { blob: Blob; alt: string }) {
  const ref = useRef<HTMLImageElement>(null)
  useEffect(() => {
    const element = ref.current
    if (!element) return
    const source = URL.createObjectURL(blob)
    element.src = source
    return () => {
      element.removeAttribute('src')
      URL.revokeObjectURL(source)
    }
  }, [blob])

  return <img ref={ref} alt={alt} />
}

function RemoteImage({
  id,
  alt,
  variant,
}: {
  id: string
  alt: string
  variant: 'thumbnail' | 'original'
}) {
  const query = useImageContent(id, variant)
  if (query.isError) return <span className="image-preview-message">Prévia indisponível</span>
  return query.data ? (
    <BlobImage blob={query.data} alt={alt} />
  ) : (
    <ImageIcon size={22} aria-hidden="true" />
  )
}

export function ImagePreview({
  id,
  alt,
  variant = 'thumbnail',
  className = '',
}: {
  id: string
  alt: string
  variant?: 'thumbnail' | 'original'
  className?: string
}) {
  const { element, visible } = usePreviewVisibility<HTMLDivElement>(variant === 'original')

  return (
    <div ref={element} className={`library-preview ${className}`}>
      {visible ? (
        <RemoteImage id={id} alt={alt} variant={variant} />
      ) : (
        <ImageIcon size={22} aria-hidden="true" />
      )}
    </div>
  )
}
