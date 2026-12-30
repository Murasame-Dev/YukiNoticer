import { useEffect, useSyncExternalStore } from 'react'
import { useLocation } from 'react-router-dom'
import { APP_CONFIG } from '@/config'
import { useAuth } from '@/context/auth'
import { pageLoading } from '@/lib/page-loading'
import { cn } from '@/lib/utils'

export function TopLoadingBar() {
  const location = useLocation()
  const { loading: authLoading } = useAuth()
  const snapshot = useSyncExternalStore(
    pageLoading.subscribe,
    pageLoading.getSnapshot,
    pageLoading.getSnapshot,
  )

  useEffect(() => {
    pageLoading.pulse(APP_CONFIG.loadingBar.routePulseMs)
  }, [location.pathname, location.search])

  useEffect(() => {
    if (!authLoading) return
    pageLoading.start()
    return () => {
      pageLoading.done()
    }
  }, [authLoading])

  return (
    <div
      role="progressbar"
      aria-label="页面加载进度"
      aria-valuemin={0}
      aria-valuemax={100}
      aria-valuenow={Math.round(snapshot.progress)}
      aria-hidden={!snapshot.visible}
      className={cn(
        'pointer-events-none fixed inset-x-0 top-0 z-50 h-0.5 overflow-hidden transition-opacity duration-200',
        snapshot.visible ? 'opacity-100' : 'opacity-0',
      )}
    >
      <div
        className="app-loading-bar h-full bg-loading-bar transition-[width] duration-200 ease-out motion-reduce:transition-none"
        style={{ width: `${snapshot.progress}%` }}
      />
    </div>
  )
}
