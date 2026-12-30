import type { ReactNode } from 'react'
import { BrandLogo } from '@/components/common/BrandLogo'
import { Toaster } from '@/components/ui/sonner'
import { LanguageToggle } from '@/components/language-toggle'
import { ThemeToggle } from '@/components/theme-toggle'
import { WallpaperBackdrop } from '@/components/layout/WallpaperBackdrop'
import { DEFAULT_AUTH_WALLPAPERS } from '@/config'
import { useAppSettings } from '@/context/app-settings'
import type { AuthWallpapersConfig } from '@/types'

interface AuthStageProps {
  wallpapers?: AuthWallpapersConfig | null
  children: ReactNode
}

export function AuthStage({ wallpapers, children }: AuthStageProps) {
  const { settings } = useAppSettings()
  const resolved = wallpapers?.items?.length ? wallpapers : DEFAULT_AUTH_WALLPAPERS

  return (
    <div
      data-auth-stage=""
      className="relative flex min-h-screen w-full overflow-hidden"
    >
      {/* Full-bleed wallpaper with progressive Gaussian blur (desktop: L->R, mobile: radial) */}
      <WallpaperBackdrop
        config={resolved}
        interactive
        blurMode="responsive"
        className="absolute inset-0 size-full"
      />

      {/* Seamless diffusion veil reaching solid background before the input area */}
      <div
        aria-hidden="true"
        className="app-auth-veil pointer-events-none absolute inset-0"
      />

      {/* Floating top-right language & theme controls */}
      <div className="absolute top-5 right-5 z-20 flex items-center gap-1 lg:top-6 lg:right-6">
        <LanguageToggle />
        <ThemeToggle />
      </div>

      {/* Right-aligned top-anchored form area */}
      <div className="relative z-10 flex min-h-screen w-full flex-col lg:ml-auto lg:w-1/2">
        <main className="flex flex-1 items-start justify-center px-6 pt-[9vh] pb-12 sm:pt-[10vh] lg:px-10 lg:pt-[10vh]">
          <div className="app-auth-enter flex w-full max-w-[360px] flex-col gap-6">
            <div className="flex flex-col items-center gap-2.5 text-center">
              <div className="flex size-11 items-center justify-center overflow-hidden rounded-2xl shadow-sm">
                <BrandLogo src={settings.logoUrl} alt={settings.siteName} />
              </div>
              <span className="text-base font-semibold tracking-tight">
                {settings.siteName}
              </span>
            </div>
            {children}
          </div>
        </main>
      </div>

      <Toaster position={settings.toastPosition} closeButton richColors />
    </div>
  )
}
