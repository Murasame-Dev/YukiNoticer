import { getPlatformMeta } from '@/lib/platforms'
import { cn } from '@/lib/utils'

interface PlatformIconProps {
  platform: string
  alt?: string
  className?: string
  framed?: boolean
  frameClassName?: string
}

export function PlatformIcon({
  platform,
  alt,
  className,
  framed = false,
  frameClassName,
}: PlatformIconProps) {
  const meta = getPlatformMeta(platform)
  const isRaster = meta.icon.endsWith('.png')
  const img = (
    <img
      src={meta.icon}
      alt={alt ?? meta.id}
      loading="lazy"
      decoding="async"
      className={cn(
        'shrink-0 object-contain',
        isRaster && 'rounded-md',
        framed ? 'size-5' : 'size-4',
        className,
      )}
    />
  )

  if (!framed) return img

  return (
    <span
      className={cn(
        'flex size-10 shrink-0 items-center justify-center rounded-xl border bg-muted/30',
        frameClassName,
      )}
    >
      {img}
    </span>
  )
}
