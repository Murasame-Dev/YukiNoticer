import { useCallback, useEffect } from 'react'
import { useLocation, useNavigate } from 'react-router-dom'

interface UseHashTabOptions<T extends readonly string[]> {
  aliases?: Partial<Record<string, T[number]>>
  replace?: boolean
}

function decodeHash(hash: string): string {
  const raw = hash.replace(/^#/, '').trim()
  if (!raw) return ''
  try {
    return decodeURIComponent(raw).trim()
  } catch {
    return raw
  }
}

export function useHashTab<const T extends readonly string[]>(
  validTabs: T,
  defaultTab: T[number],
  options?: UseHashTabOptions<T>,
) {
  const location = useLocation()
  const navigate = useNavigate()
  const rawHash = decodeHash(location.hash)
  const aliases = options?.aliases
  const replace = options?.replace ?? false

  const isExact = (validTabs as readonly string[]).includes(rawHash)
  const aliasTarget = !isExact && rawHash && aliases ? aliases[rawHash] : undefined
  const activeTab: T[number] = isExact
    ? (rawHash as T[number])
    : aliasTarget && (validTabs as readonly string[]).includes(aliasTarget)
      ? aliasTarget
      : defaultTab

  useEffect(() => {
    if (!aliasTarget) return
    const nextHash = `#${aliasTarget}`
    if (location.hash === nextHash) return
    navigate(
      {
        pathname: location.pathname,
        search: location.search,
        hash: nextHash,
      },
      { replace: true },
    )
  }, [aliasTarget, location.hash, location.pathname, location.search, navigate])

  const setActiveTab = useCallback(
    (next: string) => {
      if (!(validTabs as readonly string[]).includes(next)) return
      const nextHash = `#${next}`
      // Radix can select on both focus and mousedown before BrowserRouter re-renders.
      if (location.hash === nextHash || window.location.hash === nextHash) return
      navigate(
        {
          pathname: location.pathname,
          search: location.search,
          hash: nextHash,
        },
        { replace },
      )
    },
    [location.hash, location.pathname, location.search, navigate, replace, validTabs],
  )

  return [activeTab, setActiveTab] as const
}
