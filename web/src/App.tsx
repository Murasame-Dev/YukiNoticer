import { lazy, Suspense, useEffect, useRef, type ComponentType } from 'react'
import { BrowserRouter, Navigate, Route, Routes, useLocation } from 'react-router-dom'
import { Button } from '@/components/ui/button'
import { SidebarInset, SidebarProvider } from '@/components/ui/sidebar'
import { Toaster } from '@/components/ui/sonner'
import { TooltipProvider } from '@/components/ui/tooltip'
import { Spinner } from '@/components/ui/spinner'
import { ThemeProvider } from '@/components/theme-provider'
import { APP_CONFIG, NAV_GROUPS } from '@/config'
import { AppSettingsProvider, useAppSettings } from '@/context/app-settings'
import { AuthProvider, useAuth } from '@/context/auth'
import { TaskProgressProvider } from '@/context/task-progress'
import { I18nProvider, useI18n } from '@/i18n'
import { AppSidebar } from '@/components/layout/AppSidebar'
import { MobileBottomNav } from '@/components/layout/MobileBottomNav'
import { TopBar } from '@/components/layout/TopBar'
import { TopLoadingBar } from '@/components/layout/TopLoadingBar'
import { LoginPage } from '@/pages/Login'
import { SetupPage } from '@/pages/Setup'

function PageLoadError() {
  const { t } = useI18n()
  return (
    <div role="alert" className="m-auto flex flex-col items-center gap-3">
      <p>{t('common.pageLoadFailed')}</p>
      <Button variant="outline" onClick={() => window.location.reload()}>
        {t('common.refresh')}
      </Button>
    </div>
  )
}

function lazyPage<Name extends string>(
  name: Name,
  load: () => Promise<Record<Name, ComponentType>>,
) {
  return lazy(async () => {
    try {
      const module = await load()
      return { default: module[name] }
    } catch {
      return { default: PageLoadError }
    }
  })
}

const DashboardPage = lazyPage('DashboardPage', () => import('@/pages/Dashboard'))
const RoutesPage = lazyPage('RoutesPage', () => import('@/pages/Routes'))
const ChannelsPage = lazyPage('ChannelsPage', () => import('@/pages/Channels'))
const TemplatesPage = lazyPage('TemplatesPage', () => import('@/pages/Templates'))
const ActivityLogsPage = lazyPage('ActivityLogsPage', () => import('@/pages/ActivityLogs'))
const MembersPage = lazyPage('MembersPage', () => import('@/pages/admin/Members'))
const SettingsPage = lazyPage('SettingsPage', () => import('@/pages/admin/Settings'))
const NoAccessPage = lazyPage('NoAccessPage', () => import('@/pages/NoAccess'))

type PageAnimClass =
  | 'app-page-enter'
  | 'app-page-slide-from-right'
  | 'app-page-slide-from-left'

function getMobileDockPaths(isAdmin: boolean): string[] {
  const isWideMobile =
    typeof window === 'undefined' || typeof window.matchMedia !== 'function'
      ? true
      : window.matchMedia(`(min-width: ${APP_CONFIG.mobileNav.wideBreakpointPx}px)`).matches
  const maxSlots = isWideMobile
    ? APP_CONFIG.mobileNav.maxVisibleWide
    : APP_CONFIG.mobileNav.maxVisibleCompact

  const allItems = NAV_GROUPS.filter((g) => !g.adminOnly || isAdmin).flatMap((g) =>
    g.items.filter((item) => !item.adminOnly || isAdmin),
  )
  const pinned = allItems.filter((item) => item.mobilePin)
  const unpinned = allItems.filter((item) => !item.mobilePin)
  return [...pinned, ...unpinned].slice(0, maxSlots).map((item) => item.to)
}

function resolveDockIndex(
  pathname: string,
  search: string,
  dockPaths: string[],
): number {
  if (pathname === '/routes' && new URLSearchParams(search).has('workspace')) {
    return -1
  }
  return dockPaths.findIndex((p) =>
    p === '/' ? pathname === '/' : pathname === p || pathname.startsWith(`${p}/`),
  )
}

function SettingsRedirect() {
  const location = useLocation()
  return (
    <Navigate
      to={{
        pathname: '/admin/settings',
        search: location.search,
        hash: location.hash,
      }}
      replace
    />
  )
}

function LegacyOneBotRedirect() {
  const location = useLocation()
  const hash = location.hash === '#channels' ? '#overview' : location.hash
  return (
    <Navigate
      to={{
        pathname: '/channels',
        search: location.search,
        hash,
      }}
      replace
    />
  )
}

function ConsoleLayout() {
  const { user, initialized, loading } = useAuth()
  const { refreshWorkspaces } = useAppSettings()
  const { t } = useI18n()
  const location = useLocation()
  const prevRouteRef = useRef<{ key: string; dockIndex: number } | null>(null)
  const pageAnimRef = useRef<PageAnimClass>('app-page-enter')

  const isAdmin = user?.role === 'admin' || user?.role === 'root'

  useEffect(() => {
    if (user && isAdmin) {
      void refreshWorkspaces()
    }
  }, [user, isAdmin, refreshWorkspaces])

  if (loading) {
    return (
      <div className="flex min-h-screen items-center justify-center">
        <Spinner />
      </div>
    )
  }

  if (!initialized) {
    return <Navigate to="/setup" replace />
  }

  if (!user) {
    return <Navigate to="/login" replace />
  }

  if (!isAdmin) {
    return (
      <div className="grid min-h-svh">
        <div className="col-start-1 row-start-1">
          <Suspense fallback={<Spinner className="m-auto" aria-label={t('common.loading')} />}>
            <NoAccessPage />
          </Suspense>
        </div>
        <PageToasterViewport />
      </div>
    )
  }

  const dockPaths = getMobileDockPaths(isAdmin)
  const routeKey =
    location.pathname === '/routes'
      ? `${location.pathname}${location.search}`
      : location.pathname
  const currentDockIndex = resolveDockIndex(location.pathname, location.search, dockPaths)

  if (prevRouteRef.current?.key !== routeKey) {
    const prev = prevRouteRef.current
    if (
      prev !== null &&
      prev.dockIndex >= 0 &&
      currentDockIndex >= 0 &&
      prev.dockIndex !== currentDockIndex
    ) {
      pageAnimRef.current =
        currentDockIndex > prev.dockIndex
          ? 'app-page-slide-from-right'
          : 'app-page-slide-from-left'
    } else {
      pageAnimRef.current = 'app-page-enter'
    }
    prevRouteRef.current = { key: routeKey, dockIndex: currentDockIndex }
  }

  return (
    <SidebarProvider>
      <AppSidebar />
      <SidebarInset>
        <TopBar />
        <div className="grid flex-1">
          <main
            data-page-focus
            tabIndex={-1}
            className="relative z-0 col-start-1 row-start-1 flex min-w-0 flex-col overflow-x-clip p-4 pb-[calc(7.25rem+env(safe-area-inset-bottom))] outline-none md:p-6"
          >
            <Suspense fallback={<Spinner className="m-auto" aria-label={t('common.loading')} />}>
              <div key={routeKey} className={`${pageAnimRef.current} flex flex-1 flex-col`}>
                <Routes>
                  <Route path="/" element={<DashboardPage />} />
                  <Route path="/routes" element={<RoutesPage />} />
                  <Route path="/channels" element={<ChannelsPage />} />
                  <Route path="/onebot" element={<LegacyOneBotRedirect />} />
                  <Route path="/templates" element={<TemplatesPage />} />
                  <Route path="/logs" element={<ActivityLogsPage />} />
                  {isAdmin && (
                    <>
                      <Route path="/admin/members" element={<MembersPage />} />
                      <Route path="/admin/settings" element={<SettingsPage />} />
                      <Route path="/settings" element={<SettingsRedirect />} />
                    </>
                  )}
                  <Route path="*" element={<Navigate to="/" replace />} />
                </Routes>
              </div>
            </Suspense>
          </main>
          <PageToasterViewport />
        </div>
      </SidebarInset>
      <MobileBottomNav />
    </SidebarProvider>
  )
}

function PageToasterViewport() {
  const { settings } = useAppSettings()
  return (
    <div className="pointer-events-none sticky top-14 z-60 col-start-1 row-start-1 h-[calc(100svh-3.5rem)] max-h-full w-full p-4 pb-[calc(7rem+env(safe-area-inset-bottom))] md:pb-4">
      <div data-page-toaster="" className="relative size-full">
        <Toaster
          position={settings.toastPosition}
          closeButton
          richColors
          offset={0}
          mobileOffset={0}
        />
      </div>
    </div>
  )
}

export default function App() {
  return (
    <ThemeProvider>
      <AppSettingsProvider>
        <I18nProvider>
          <AuthProvider>
            <TooltipProvider>
              <TaskProgressProvider>
                <BrowserRouter>
                  <TopLoadingBar />
                  <Routes>
                    <Route path="/setup" element={<SetupPage />} />
                    <Route element={<LoginPage />}>
                      <Route path="/login" element={null} />
                      <Route path="/register" element={null} />
                    </Route>
                    <Route path="/*" element={<ConsoleLayout />} />
                  </Routes>
                </BrowserRouter>
              </TaskProgressProvider>
            </TooltipProvider>
          </AuthProvider>
        </I18nProvider>
      </AppSettingsProvider>
    </ThemeProvider>
  )
}
