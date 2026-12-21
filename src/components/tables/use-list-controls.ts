import { useEffect, useState } from 'react'

export function useListControls() {
  const [text, setText] = useState('')
  const [search, setSearch] = useState('')
  const [status, setStatus] = useState('')
  const [page, setPage] = useState(1)
  useEffect(() => {
    const timer = window.setTimeout(() => {
      setSearch(text.trim())
      setPage(1)
    }, 250)
    return () => window.clearTimeout(timer)
  }, [text])
  return {
    text,
    setText,
    setStatus: (value: string) => {
      setStatus(value)
      setPage(1)
    },
    setPage,
    filters: { search, status, page, pageSize: 10 },
  }
}
