import {
  createContext,
  useCallback,
  useContext,
  useEffect,
  useState,
  type ReactNode,
} from 'react'
import {
  API_ENDPOINTS,
  APP_CONFIG,
  DEFAULT_AUTH_WALLPAPERS,
  DEFAULT_SITE_SETTINGS,
} from '@/config'
import { apiFetch } from '@/lib/api'
import type {
  AuthWallpapersConfig,
  SiteSettings,
  WallpaperItem,
  WorkspaceCollection,
} from '@/types'

interface AppSettingsContextValue {
  settings: SiteSettings
  workspaces: WorkspaceCollection[]
  refreshSiteSettings: () => Promise<void>
  refreshWorkspaces: () => Promise<void>
  updateSettings: (patch: Partial<SiteSettings>) => Promise<void>
  updateWallpapers: (next: AuthWallpapersConfig) => Promise<void>
  uploadWallpaper: (file: File) => Promise<WallpaperItem>
  resetWallpapers: () => Promise<AuthWallpapersConfig>
  uploadBrandLogo: (file: File) => Promise<string>
  resetBrandLogo: () => Promise<string>
  addWorkspace: (input: {
    name: string
    description: string
    isDefault?: boolean
  }) => Promise<WorkspaceCollection>
}

const AppSettingsContext = createContext<AppSettingsContextValue | null>(null)

function normalizeSiteSettings(raw: Partial<SiteSettings> | null | undefined): SiteSettings {
  return {
    siteName: raw?.siteName || DEFAULT_SITE_SETTINGS.siteName,
    logoUrl: raw?.logoUrl?.trim() || DEFAULT_SITE_SETTINGS.logoUrl,
    allowRegistration:
      typeof raw?.allowRegistration === 'boolean'
        ? raw.allowRegistration
        : DEFAULT_SITE_SETTINGS.allowRegistration,
    toastPosition: raw?.toastPosition || DEFAULT_SITE_SETTINGS.toastPosition,
    locale:
      raw?.locale === 'en-US'
        ? 'en-US'
        : raw?.locale === 'zh-CN'
          ? 'zh-CN'
          : DEFAULT_SITE_SETTINGS.locale,
    authWallpapers: {
      ...DEFAULT_AUTH_WALLPAPERS,
      ...(raw?.authWallpapers ?? {}),
      items:
        raw?.authWallpapers?.items && raw.authWallpapers.items.length > 0
          ? raw.authWallpapers.items
          : DEFAULT_AUTH_WALLPAPERS.items,
    },
  }
}

export function AppSettingsProvider({ children }: { children: ReactNode }) {
  const [settings, setSettings] = useState<SiteSettings>(DEFAULT_SITE_SETTINGS)
  const [workspaces, setWorkspaces] = useState<WorkspaceCollection[]>([])

  const refreshSiteSettings = useCallback(async () => {
    try {
      const data = await apiFetch<Partial<SiteSettings>>(API_ENDPOINTS.publicSite, {
        skipLoadingBar: true,
      })
      setSettings(normalizeSiteSettings(data))
    } catch {
      // Keep defaults when backend is unreachable
    }
  }, [])

  const refreshWorkspaces = useCallback(async () => {
    try {
      const list = await apiFetch<WorkspaceCollection[]>(API_ENDPOINTS.workspaces, {
        skipLoadingBar: true,
      })
      setWorkspaces(
        list.map((w) => ({
          ...w,
          itemCount: w.item_count,
          isDefault: w.is_default,
        })),
      )
    } catch {
      setWorkspaces([])
    }
  }, [])

  useEffect(() => {
    void refreshSiteSettings()
  }, [refreshSiteSettings])

  useEffect(() => {
    if (typeof document !== 'undefined') {
      document.title = settings.siteName
      const desiredIcon =
        settings.logoUrl && settings.logoUrl !== APP_CONFIG.logo
          ? settings.logoUrl
          : APP_CONFIG.favicon
      let iconLink = document.querySelector<HTMLLinkElement>("link[rel~='icon']")
      if (!iconLink) {
        iconLink = document.createElement('link')
        iconLink.rel = 'icon'
        document.head.appendChild(iconLink)
      }
      if (iconLink.getAttribute('href') !== desiredIcon) {
        iconLink.href = desiredIcon
      }
    }
  }, [settings.siteName, settings.logoUrl])

  const updateSettings = useCallback(async (patch: Partial<SiteSettings>) => {
    const optimistic = normalizeSiteSettings({ ...settings, ...patch })
    setSettings(optimistic)
    try {
      const saved = await apiFetch<Partial<SiteSettings>>(API_ENDPOINTS.siteSettings, {
        method: 'PUT',
        body: JSON.stringify({
          siteName: patch.siteName,
          logoUrl: patch.logoUrl,
          allowRegistration: patch.allowRegistration,
          toastPosition: patch.toastPosition,
          locale: patch.locale,
        }),
        skipLoadingBar: true,
      })
      setSettings(normalizeSiteSettings(saved))
    } catch {
      // Keep optimistic value for unauthenticated visitors (e.g. locale switch on login page)
    }
  }, [settings])

  const uploadBrandLogo = useCallback(async (file: File): Promise<string> => {
    const form = new FormData()
    form.append('file', file)
    const res = await apiFetch<{ logoUrl: string }>(API_ENDPOINTS.brandUpload, {
      method: 'POST',
      body: form,
    })
    setSettings((prev) => ({ ...prev, logoUrl: res.logoUrl || APP_CONFIG.logo }))
    return res.logoUrl
  }, [])

  const resetBrandLogo = useCallback(async (): Promise<string> => {
    const res = await apiFetch<{ logoUrl: string }>(API_ENDPOINTS.brandReset, {
      method: 'POST',
    })
    const url = res.logoUrl || APP_CONFIG.logo
    setSettings((prev) => ({ ...prev, logoUrl: url }))
    return url
  }, [])

  const updateWallpapers = useCallback(async (authWallpapers: AuthWallpapersConfig) => {
    const saved = await apiFetch<AuthWallpapersConfig>(API_ENDPOINTS.wallpapers, {
      method: 'PUT',
      body: JSON.stringify(authWallpapers),
    })
    setSettings((prev) => ({
      ...prev,
      authWallpapers: {
        ...DEFAULT_AUTH_WALLPAPERS,
        ...saved,
        items: saved.items?.length ? saved.items : DEFAULT_AUTH_WALLPAPERS.items,
      },
    }))
  }, [])

  const uploadWallpaper = useCallback(async (file: File): Promise<WallpaperItem> => {
    const form = new FormData()
    form.append('file', file)
    return apiFetch<WallpaperItem>(API_ENDPOINTS.wallpapersUpload, {
      method: 'POST',
      body: form,
    })
  }, [])

  const resetWallpapers = useCallback(async (): Promise<AuthWallpapersConfig> => {
    const next = await apiFetch<AuthWallpapersConfig>(API_ENDPOINTS.wallpapersReset, {
      method: 'POST',
    })
    const normalized: AuthWallpapersConfig = {
      ...DEFAULT_AUTH_WALLPAPERS,
      ...next,
      items: next.items?.length ? next.items : DEFAULT_AUTH_WALLPAPERS.items,
    }
    setSettings((prev) => ({ ...prev, authWallpapers: normalized }))
    return normalized
  }, [])

  const addWorkspace = useCallback(
    async (input: { name: string; description: string; isDefault?: boolean }) => {
      const created = await apiFetch<WorkspaceCollection>(API_ENDPOINTS.workspaces, {
        method: 'POST',
        body: JSON.stringify({
          name: input.name.trim(),
          description: input.description.trim(),
          isDefault: Boolean(input.isDefault),
        }),
      })
      await refreshWorkspaces()
      return created
    },
    [refreshWorkspaces],
  )

  return (
    <AppSettingsContext.Provider
      value={{
        settings,
        workspaces,
        refreshSiteSettings,
        refreshWorkspaces,
        updateSettings,
        updateWallpapers,
        uploadWallpaper,
        resetWallpapers,
        uploadBrandLogo,
        resetBrandLogo,
        addWorkspace,
      }}
    >
      {children}
    </AppSettingsContext.Provider>
  )
}

export function useAppSettings(): AppSettingsContextValue {
  const ctx = useContext(AppSettingsContext)
  if (!ctx) throw new Error('useAppSettings must be used inside AppSettingsProvider')
  return ctx
}
