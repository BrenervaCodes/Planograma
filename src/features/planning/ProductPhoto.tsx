import { useEffect, useState } from 'react'
import { Image as ImageIcon } from 'lucide-react'
import { preferredProductImage } from '../../contracts/catalog-library'
import { useImageContent, usePreviewVisibility } from '../../hooks/use-catalog-image'
import { useCompanyQuery } from '../../hooks/use-company-query'
import { libraryApi } from '../../services/api/catalog-library'
import { useMembership } from '../../stores/workspace'

type PhotoSource =
  | { productId: string; imageId: string | null }
  | { productId: string; sku: string; facings: number; stacks: number }

function Thumbnail({ id, sku, tiles }: { id: string; sku?: string; tiles?: string }) {
  const { data: blob } = useImageContent(id, 'thumbnail')
  const [loaded, setLoaded] = useState<{ blob: Blob; url: string }>()

  useEffect(() => {
    if (!blob) return
    const url = URL.createObjectURL(blob)
    const image = new Image()
    image.onload = () => setLoaded({ blob, url })
    image.src = url
    return () => {
      image.onload = null
      URL.revokeObjectURL(url)
    }
  }, [blob])

  return blob && loaded?.blob === blob ? (
    <span
      className="planogram-photo-content"
      style={{
        backgroundImage: `url("${loaded.url}")`,
        backgroundSize: tiles ?? 'contain',
        backgroundRepeat: tiles ? 'repeat' : 'no-repeat',
      }}
    />
  ) : sku ? (
    <span>{sku}</span>
  ) : (
    <ImageIcon size={16} />
  )
}

function LinkedPhoto({
  productId,
  sku,
  tiles,
}: {
  productId: string
  sku?: string
  tiles?: string
}) {
  const { data: images } = useCompanyQuery(
    ['product-images', productId],
    (scope, signal) => libraryApi.productImages(scope, productId, signal),
    false,
  )
  const imageId = preferredProductImage(images ?? [])?.id
  return imageId ? (
    <Thumbnail key={imageId} id={imageId} sku={sku} tiles={tiles} />
  ) : sku ? (
    <span>{sku}</span>
  ) : (
    <ImageIcon size={16} />
  )
}

export function ProductPhoto(source: PhotoSource) {
  const permissions = useMembership()?.permissions ?? []
  const authorized = permissions.includes('IMAGE_VIEW') && permissions.includes('PRODUCT_VIEW')
  const { element, visible } = usePreviewVisibility<HTMLSpanElement>()
  const placement = 'sku' in source
  const sku = placement ? source.sku : undefined
  const tiles = placement ? `${100 / source.facings}% ${100 / source.stacks}%` : undefined
  return (
    <span
      ref={element}
      className={placement ? 'planogram-photo-placement' : 'planogram-photo-catalog'}
      aria-hidden="true"
    >
      {authorized && visible ? (
        'imageId' in source && source.imageId ? (
          <Thumbnail key={source.imageId} id={source.imageId} />
        ) : (
          <LinkedPhoto productId={source.productId} sku={sku} tiles={tiles} />
        )
      ) : sku ? (
        <span>{sku}</span>
      ) : (
        <ImageIcon size={16} />
      )}
    </span>
  )
}
