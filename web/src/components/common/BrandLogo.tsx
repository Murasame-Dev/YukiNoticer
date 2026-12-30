import { useEffect, useState } from 'react'
import { cn } from '@/lib/utils'

interface BrandLogoProps {
  src?: string | null
  alt?: string
  className?: string
}

const DEFAULT_LOGO = '/brand-logo.svg'

export function BrandLogo({ src, alt = 'YukiNoticer', className }: BrandLogoProps) {
  const [resolved, setResolved] = useState(src?.trim() || DEFAULT_LOGO)

  useEffect(() => {
    setResolved(src?.trim() || DEFAULT_LOGO)
  }, [src])

  return (
    <img
      src={resolved}
      alt={alt}
      className={cn('size-full rounded-[inherit] object-cover', className)}
      onError={() => {
        if (resolved !== DEFAULT_LOGO) setResolved(DEFAULT_LOGO)
      }}
    />
  )
}
