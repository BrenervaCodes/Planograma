import { useEffect, useRef, useState } from 'react'
import { useQuery } from '@tanstack/react-query'
import { libraryApi } from '../services/api/catalog-library'
import { useCompanyScope } from './use-company-query'

export function useImageContent(id: string, variant: 'thumbnail' | 'original') {
  const scope = useCompanyScope(false)
  return useQuery({
    queryKey: ['company', scope.companyId, 'image-content', id, variant],
    queryFn: ({ signal }) => libraryApi.content(scope, id, variant, signal),
    enabled: Boolean(scope.companyId && id),
    gcTime: 0,
    staleTime: Infinity,
  })
}

export function usePreviewVisibility<ElementType extends HTMLElement>(eager = false) {
  const element = useRef<ElementType>(null)
  const [visible, setVisible] = useState(() => eager || typeof IntersectionObserver === 'undefined')
  useEffect(() => {
    if (visible || !element.current) return
    const observer = new IntersectionObserver(
      (entries) => {
        if (entries.some((entry) => entry.isIntersecting)) {
          observer.disconnect()
          setVisible(true)
        }
      },
      { rootMargin: '120px' },
    )
    observer.observe(element.current)
    return () => observer.disconnect()
  }, [visible])
  return { element, visible }
}
