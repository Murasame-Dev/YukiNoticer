import {
  useCallback,
  useEffect,
  useLayoutEffect,
  useMemo,
  useRef,
  useState,
} from 'react'
import { NavLink, useLocation } from 'react-router-dom'
import {
  FolderIcon,
  LayoutGridIcon,
  PlusIcon,
  XIcon,
} from 'lucide-react'
import { toast } from 'sonner'
import { Button } from '@/components/ui/button'
import { Field, FieldDescription, FieldGroup, FieldLabel } from '@/components/ui/field'
import { Input } from '@/components/ui/input'
import {
  Sheet,
  SheetContent,
  SheetDescription,
  SheetFooter,
  SheetHeader,
  SheetTitle,
} from '@/components/ui/sheet'
import {
  SidebarGroup,
  SidebarGroupAction,
  SidebarGroupContent,
  SidebarGroupLabel,
  SidebarMenu,
  SidebarMenuBadge,
  SidebarMenuButton,
  SidebarMenuItem,
  SidebarSeparator,
} from '@/components/ui/sidebar'
import { Switch } from '@/components/ui/switch'
import { BrandLogo } from '@/components/common/BrandLogo'
import { ChangePasswordSheet, SecurityAccountSheet, SidebarUserMenu } from '@/components/layout/SidebarUserMenu'
import { APP_CONFIG, NAV_GROUPS, type NavItemConfig } from '@/config'
import { useAppSettings } from '@/context/app-settings'
import { useAuth } from '@/context/auth'
import { useI18n } from '@/i18n'
import { cn } from '@/lib/utils'
import { useTransitionNavigate } from '@/lib/view-transition'

function isNavItemActive(
  item: NavItemConfig,
  pathname: string,
  currentWorkspaceId: string | null,
): boolean {
  if ((item.to === '/routes' || item.to === '/channels') && currentWorkspaceId) {
    return false
  }
  return item.end
    ? pathname === item.to
    : pathname === item.to || pathname.startsWith(`${item.to}/`)
}

type DragTarget =
  | { type: 'tab'; index: number }
  | { type: 'menu' }
  | null

interface RectBox {
  left: number
  top: number
  width: number
  height: number
}

interface DockSlot {
  target: Exclude<DragTarget, null>
  rect: RectBox
  center: number
}

interface LensState extends RectBox {
  phase: 'dragging' | 'settling' | 'spring-back'
  target: DragTarget
  fadeOut?: boolean
}

const LENS_MAGNET_STRENGTH = 0.16
const LENS_EDGE_RUBBER_FACTOR = 0.18
const TARGET_HYSTERESIS_PX = 5

function isSameTarget(a: DragTarget, b: DragTarget): boolean {
  if (a === b) return true
  if (!a || !b) return false
  if (a.type !== b.type) return false
  if (a.type === 'tab' && b.type === 'tab') {
    return a.index === b.index
  }
  return true
}

function rubberBand(value: number, min: number, max: number, factor = 0.18): number {
  if (value < min) return min + (value - min) * factor
  if (value > max) return max + (value - max) * factor
  return value
}

function triggerHaptic(durationMs: number) {
  try {
    if (typeof navigator !== 'undefined' && typeof navigator.vibrate === 'function') {
      navigator.vibrate(durationMs)
    }
  } catch {
    // Ignore unsupported vibration errors
  }
}

export function MobileBottomNav() {
  const location = useLocation()
  const { user } = useAuth()
  const { settings, workspaces, addWorkspace } = useAppSettings()
  const { t } = useI18n()
  const transitionNavigate = useTransitionNavigate()

  const dockRowRef = useRef<HTMLDivElement | null>(null)
  const navRef = useRef<HTMLElement | null>(null)
  const menuBtnRef = useRef<HTMLButtonElement | null>(null)
  const tabRefs = useRef<Array<HTMLButtonElement | null>>([])

  const holdTimerRef = useRef<number | null>(null)
  const settleTimerRef = useRef<number | null>(null)
  const menuOpenTimerRef = useRef<number | null>(null)
  const suppressClickUntilRef = useRef(0)
  const cleanupDragRef = useRef<(() => void) | null>(null)

  const [menuOpen, setMenuOpen] = useState(false)
  const [passwordOpen, setPasswordOpen] = useState(false)
  const [securityOpen, setSecurityOpen] = useState(false)
  const [createOpen, setCreateOpen] = useState(false)
  const [form, setForm] = useState({ name: '', description: '', isDefault: false })
  const [lens, setLens] = useState<LensState | null>(null)
  const [restingPill, setRestingPill] = useState<{ left: number; width: number } | null>(
    null,
  )
  const [restingReady, setRestingReady] = useState(false)
  const [isWideMobile, setIsWideMobile] = useState(() => {
    if (typeof window === 'undefined' || typeof window.matchMedia !== 'function') {
      return true
    }
    return window.matchMedia(`(min-width: ${APP_CONFIG.mobileNav.wideBreakpointPx}px)`).matches
  })

  useEffect(() => {
    if (typeof window === 'undefined' || typeof window.matchMedia !== 'function') return
    const mql = window.matchMedia(`(min-width: ${APP_CONFIG.mobileNav.wideBreakpointPx}px)`)
    const onChange = (event: MediaQueryListEvent) => setIsWideMobile(event.matches)
    setIsWideMobile(mql.matches)
    mql.addEventListener('change', onChange)
    return () => mql.removeEventListener('change', onChange)
  }, [])

  const isAdmin = user?.role === 'admin' || user?.role === 'root'
  const currentWorkspaceId = new URLSearchParams(location.search).get('workspace')
  const maxSlots = isWideMobile
    ? APP_CONFIG.mobileNav.maxVisibleWide
    : APP_CONFIG.mobileNav.maxVisibleCompact

  const visibleGroups = useMemo(
    () =>
      NAV_GROUPS.filter((group) => !group.adminOnly || isAdmin)
        .map((group) => ({
          ...group,
          items: group.items.filter((item) => !item.adminOnly || isAdmin),
        }))
        .filter((group) => group.items.length > 0),
    [isAdmin],
  )

  const dockItems = useMemo(() => {
    const allItems = visibleGroups.flatMap((group) => group.items)
    const pinned = allItems.filter((item) => item.mobilePin)
    const unpinned = allItems.filter((item) => !item.mobilePin)
    return [...pinned, ...unpinned].slice(0, maxSlots)
  }, [visibleGroups, maxSlots])

  const hasHiddenActive = useMemo(() => {
    if (currentWorkspaceId) return true
    const allItems = visibleGroups.flatMap((group) => group.items)
    const activeItem = allItems.find((item) =>
      isNavItemActive(item, location.pathname, currentWorkspaceId),
    )
    if (!activeItem) return false
    return !dockItems.some((item) => item.to === activeItem.to)
  }, [visibleGroups, dockItems, location.pathname, currentWorkspaceId])

  const activeIndex = useMemo(
    () =>
      dockItems.findIndex((item) =>
        isNavItemActive(item, location.pathname, currentWorkspaceId),
      ),
    [dockItems, location.pathname, currentWorkspaceId],
  )

  const clearTimers = useCallback(() => {
    if (holdTimerRef.current !== null) {
      window.clearTimeout(holdTimerRef.current)
      holdTimerRef.current = null
    }
    if (settleTimerRef.current !== null) {
      window.clearTimeout(settleTimerRef.current)
      settleTimerRef.current = null
    }
    if (menuOpenTimerRef.current !== null) {
      window.clearTimeout(menuOpenTimerRef.current)
      menuOpenTimerRef.current = null
    }
  }, [])

  useEffect(() => {
    return () => {
      clearTimers()
      cleanupDragRef.current?.()
    }
  }, [clearTimers])

  const measureRestingPill = useCallback(() => {
    if (activeIndex < 0) {
      setRestingPill(null)
      return
    }
    const activeEl = tabRefs.current[activeIndex]
    if (!activeEl || activeEl.offsetWidth <= 0) {
      setRestingPill(null)
      return
    }
    setRestingPill({
      left: activeEl.offsetLeft,
      width: activeEl.offsetWidth,
    })
  }, [activeIndex])

  useLayoutEffect(() => {
    measureRestingPill()
  }, [measureRestingPill, dockItems.length])

  useEffect(() => {
    const navEl = navRef.current
    if (!navEl) return
    const rafId = window.requestAnimationFrame(() => setRestingReady(true))
    if (typeof ResizeObserver === 'undefined') {
      return () => window.cancelAnimationFrame(rafId)
    }
    const observer = new ResizeObserver(() => measureRestingPill())
    observer.observe(navEl)
    return () => {
      window.cancelAnimationFrame(rafId)
      observer.disconnect()
    }
  }, [measureRestingPill, dockItems.length])

  const go = useCallback(
    (to: string) => {
      setMenuOpen(false)
      if (`${location.pathname}${location.search}` === to) return
      transitionNavigate(to)
    },
    [location.pathname, location.search, transitionNavigate],
  )

  const handleDockPointerDown = useCallback(
    (
      event: React.PointerEvent<HTMLButtonElement>,
      origin: { type: 'tab'; index: number } | { type: 'menu' },
    ) => {
      if (event.pointerType === 'mouse' && event.button !== 0) return

      const dockEl = dockRowRef.current
      if (!dockEl) return

      // Clear any previous gesture cleanly
      cleanupDragRef.current?.()
      clearTimers()
      setLens((prev) => (prev === null ? prev : null))

      const dockRect = dockEl.getBoundingClientRect()
      const navEl = navRef.current
      const navRect = navEl?.getBoundingClientRect()
      const navContentLeft =
        navEl && navRect ? navRect.left - dockRect.left + navEl.clientLeft : 0
      const navContentTop =
        navEl && navRect ? navRect.top - dockRect.top + navEl.clientTop : 0

      const tabRects: RectBox[] = dockItems.map((_, idx) => {
        const el = tabRefs.current[idx]
        return el
          ? {
              left: navContentLeft + el.offsetLeft,
              top: navContentTop + el.offsetTop,
              width: el.offsetWidth,
              height: el.offsetHeight,
            }
          : { left: 0, top: 6, width: 0, height: Math.max(44, dockRect.height - 12) }
      })
      const menuEl = menuBtnRef.current
      const menuLensWidth = menuEl
        ? Math.min(menuEl.offsetWidth, Math.max(48, menuEl.offsetWidth - 8))
        : 0
      const menuRect: RectBox | null = menuEl
        ? {
            left: menuEl.offsetLeft + (menuEl.offsetWidth - menuLensWidth) / 2,
            top: tabRects.length > 0 ? tabRects[0].top : menuEl.offsetTop + 6,
            width: menuLensWidth,
            height:
              tabRects.length > 0
                ? tabRects[0].height
                : Math.max(44, menuEl.offsetHeight - 12),
          }
        : null
      const slots: DockSlot[] = [
        ...tabRects.map((rect, index) => ({
          target: { type: 'tab', index } as const,
          rect,
          center: rect.left + rect.width / 2,
        })),
        ...(menuRect
          ? [
              {
                target: { type: 'menu' } as const,
                rect: menuRect,
                center: menuRect.left + menuRect.width / 2,
              },
            ]
          : []),
      ]
      const boundaries: number[] = []
      const boundaryHysteresis: number[] = []
      for (let i = 0; i < slots.length - 1; i += 1) {
        const a = slots[i]
        const b = slots[i + 1]
        let boundary = (a.center + b.center) / 2
        if (a.target.type === 'tab' && b.target.type === 'menu') {
          const navRight = navEl
            ? navEl.offsetLeft + navEl.offsetWidth
            : a.rect.left + a.rect.width
          const menuOuterLeft = menuEl ? menuEl.offsetLeft : b.rect.left
          const rawGapMid = (navRight + menuOuterLeft) / 2
          boundary = Math.min(b.center, Math.max(a.center, rawGapMid))
        }
        boundaries.push(boundary)
        boundaryHysteresis.push(
          Math.min(TARGET_HYSTERESIS_PX, Math.max(0, (b.center - a.center) * 0.12)),
        )
      }
      const prevActiveIndex = activeIndex
      const itemsSnapshot = dockItems

      const startRect: RectBox =
        origin.type === 'tab' && tabRects[origin.index]
          ? tabRects[origin.index]
          : menuRect ?? {
              left: 0,
              top: 0,
              width: 72,
              height: dockRect.height,
            }

      const returnRect: RectBox =
        prevActiveIndex >= 0 && tabRects[prevActiveIndex]
          ? tabRects[prevActiveIndex]
          : startRect
      const returnFadeOut = prevActiveIndex < 0

      const pointerId = event.pointerId
      const startX = event.clientX
      const startY = event.clientY
      let dragActive = false
      let currentTarget: DragTarget = origin

      const resolveTarget = (
        clientX: number,
        clientY: number,
        prevTarget: DragTarget,
      ): DragTarget => {
        const relX = clientX - dockRect.left
        const relY = clientY - dockRect.top

        if (relY < -90 || relY > dockRect.height + 90 || slots.length === 0) {
          return null
        }

        if (slots.length === 1) {
          return slots[0].target
        }

        if (prevTarget) {
          const prevIdx = slots.findIndex((slot) => isSameTarget(slot.target, prevTarget))
          if (prevIdx >= 0) {
            const leftBound =
              prevIdx > 0
                ? boundaries[prevIdx - 1] - boundaryHysteresis[prevIdx - 1]
                : Number.NEGATIVE_INFINITY
            const rightBound =
              prevIdx < slots.length - 1
                ? boundaries[prevIdx] + boundaryHysteresis[prevIdx]
                : Number.POSITIVE_INFINITY
            if (relX >= leftBound && relX <= rightBound) {
              return slots[prevIdx].target
            }
          }
        }

        for (let i = 0; i < boundaries.length; i += 1) {
          if (relX < boundaries[i]) {
            return slots[i].target
          }
        }
        return slots[slots.length - 1].target
      }

      const computeLensBox = (relX: number): RectBox => {
        if (slots.length === 0) {
          return startRect
        }
        const first = slots[0]
        if (slots.length === 1 || relX <= first.center) {
          const center = rubberBand(
            relX,
            first.center,
            first.center,
            LENS_EDGE_RUBBER_FACTOR,
          )
          return {
            left: center - first.rect.width / 2,
            top: first.rect.top,
            width: first.rect.width,
            height: first.rect.height,
          }
        }
        const last = slots[slots.length - 1]
        if (relX >= last.center) {
          const center = rubberBand(
            relX,
            last.center,
            last.center,
            LENS_EDGE_RUBBER_FACTOR,
          )
          return {
            left: center - last.rect.width / 2,
            top: last.rect.top,
            width: last.rect.width,
            height: last.rect.height,
          }
        }

        let segIdx = 0
        for (let i = 0; i < slots.length - 1; i += 1) {
          if (relX <= slots[i + 1].center) {
            segIdx = i
            break
          }
        }
        const a = slots[segIdx]
        const b = slots[segIdx + 1]
        const span = b.center - a.center
        const t = span > 0 ? Math.min(1, Math.max(0, (relX - a.center) / span)) : 0
        const smoothT = t * t * (3 - 2 * t)
        const magnetT =
          t - (LENS_MAGNET_STRENGTH / (2 * Math.PI)) * Math.sin(2 * Math.PI * t)
        const center = a.center + span * magnetT
        const width = a.rect.width + (b.rect.width - a.rect.width) * smoothT
        const height = a.rect.height + (b.rect.height - a.rect.height) * smoothT
        const top = a.rect.top + (b.rect.top - a.rect.top) * smoothT
        return {
          left: center - width / 2,
          top,
          width,
          height,
        }
      }

      const updateLensAt = (clientX: number, clientY: number) => {
        const nextTarget = resolveTarget(clientX, clientY, currentTarget)
        if (!isSameTarget(currentTarget, nextTarget)) {
          currentTarget = nextTarget
          if (nextTarget) triggerHaptic(5)
        }

        const relX = clientX - dockRect.left
        const lensBox = computeLensBox(relX)

        setLens({
          phase: 'dragging',
          ...lensBox,
          target: nextTarget,
          fadeOut: false,
        })
      }

      const activateDrag = (clientX: number, clientY: number) => {
        if (dragActive) return
        dragActive = true
        if (holdTimerRef.current !== null) {
          window.clearTimeout(holdTimerRef.current)
          holdTimerRef.current = null
        }
        triggerHaptic(10)
        updateLensAt(clientX, clientY)
      }

      const detachListeners = () => {
        window.removeEventListener('pointermove', onPointerMove)
        window.removeEventListener('pointerup', onPointerUp)
        window.removeEventListener('pointercancel', onPointerCancel)
        cleanupDragRef.current = null
      }

      const onPointerMove = (moveEvent: PointerEvent) => {
        if (moveEvent.pointerId !== pointerId) return
        const dx = moveEvent.clientX - startX
        const dy = moveEvent.clientY - startY

        if (!dragActive) {
          if (Math.abs(dx) >= 10 && Math.abs(dx) >= Math.abs(dy)) {
            activateDrag(moveEvent.clientX, moveEvent.clientY)
          } else if (Math.abs(dy) > 16) {
            if (holdTimerRef.current !== null) {
              window.clearTimeout(holdTimerRef.current)
              holdTimerRef.current = null
            }
          }
          return
        }

        if (moveEvent.cancelable) {
          moveEvent.preventDefault()
        }
        updateLensAt(moveEvent.clientX, moveEvent.clientY)
      }

      const onPointerUp = (upEvent: PointerEvent) => {
        if (upEvent.pointerId !== pointerId) return
        detachListeners()
        if (holdTimerRef.current !== null) {
          window.clearTimeout(holdTimerRef.current)
          holdTimerRef.current = null
        }

        if (!dragActive) {
          // Normal tap — let button onClick handle navigation/toggle
          return
        }

        suppressClickUntilRef.current = performance.now() + 350

        if (currentTarget?.type === 'tab') {
          const targetIdx = currentTarget.index
          const targetRect = tabRects[targetIdx] ?? returnRect
          const targetItem = itemsSnapshot[targetIdx]
          setLens({
            phase: 'settling',
            ...targetRect,
            target: null,
            fadeOut: false,
          })
          if (targetItem) {
            go(targetItem.to)
          }
          settleTimerRef.current = window.setTimeout(() => {
            setLens(null)
            settleTimerRef.current = null
          }, 210)
          return
        }

        if (currentTarget?.type === 'menu') {
          // Spring back to pre-drag tab without changing page, then open menu
          triggerHaptic(12)
          setLens({
            phase: 'spring-back',
            ...returnRect,
            target: null,
            fadeOut: returnFadeOut,
          })
          menuOpenTimerRef.current = window.setTimeout(() => {
            setMenuOpen(true)
            menuOpenTimerRef.current = null
          }, 170)
          settleTimerRef.current = window.setTimeout(() => {
            setLens(null)
            settleTimerRef.current = null
          }, 300)
          return
        }

        // Released outside cancel zone — spring back with no action
        setLens({
          phase: 'spring-back',
          ...returnRect,
          target: null,
          fadeOut: returnFadeOut,
        })
        settleTimerRef.current = window.setTimeout(() => {
          setLens(null)
          settleTimerRef.current = null
        }, 300)
      }

      const onPointerCancel = (cancelEvent: PointerEvent) => {
        if (cancelEvent.pointerId !== pointerId) return
        detachListeners()
        if (holdTimerRef.current !== null) {
          window.clearTimeout(holdTimerRef.current)
          holdTimerRef.current = null
        }
        if (!dragActive) return
        suppressClickUntilRef.current = performance.now() + 350
        setLens({
          phase: 'spring-back',
          ...returnRect,
          target: null,
          fadeOut: returnFadeOut,
        })
        settleTimerRef.current = window.setTimeout(() => {
          setLens(null)
          settleTimerRef.current = null
        }, 300)
      }

      window.addEventListener('pointermove', onPointerMove, { passive: false })
      window.addEventListener('pointerup', onPointerUp)
      window.addEventListener('pointercancel', onPointerCancel)
      cleanupDragRef.current = detachListeners

      holdTimerRef.current = window.setTimeout(() => {
        holdTimerRef.current = null
        activateDrag(startX, startY)
      }, 180)
    },
    [activeIndex, clearTimers, dockItems, go],
  )

  const handleNavClick = (
    e: React.MouseEvent<HTMLAnchorElement>,
    to: string,
  ) => {
    if (
      e.defaultPrevented ||
      e.button !== 0 ||
      e.metaKey ||
      e.ctrlKey ||
      e.shiftKey ||
      e.altKey
    ) {
      return
    }
    e.preventDefault()
    go(to)
  }

  const handleCreateWorkspace = async (e: React.FormEvent) => {
    e.preventDefault()
    if (!form.name.trim()) return
    try {
      const created = await addWorkspace({
        name: form.name,
        description: form.description,
        isDefault: form.isDefault,
      })
      toast.success(t('sidebar.wsCreated', { name: created.name }))
      setCreateOpen(false)
      setMenuOpen(false)
      setForm({ name: '', description: '', isDefault: false })
      transitionNavigate(`/routes?workspace=${created.id}`)
    } catch (err) {
      toast.error(err instanceof Error ? err.message : t('common.saveFailed'))
    }
  }

  const isDragging = lens?.phase === 'dragging'
  const hoveredTabIndex =
    isDragging && lens?.target?.type === 'tab' ? lens.target.index : -1
  const hoveredMenu = isDragging && lens?.target?.type === 'menu'

  return (
    <>
      <div className="pointer-events-none fixed inset-x-0 bottom-0 z-30 flex justify-center px-3 pb-[calc(0.75rem+env(safe-area-inset-bottom))] md:hidden">
        <div
          ref={dockRowRef}
          onContextMenu={(e) => e.preventDefault()}
          className="pointer-events-auto relative flex w-full max-w-md touch-none select-none items-center gap-2.5"
        >
          {dockItems.length > 0 && (
            <nav
              ref={navRef}
              aria-label={t('dock.navAria')}
              className="app-glass-dock relative flex h-[4.75rem] min-h-[68px] min-w-0 flex-1 items-center justify-around gap-1 rounded-full p-1.5 backdrop-blur-2xl backdrop-saturate-150"
            >
              <span
                aria-hidden="true"
                style={{
                  width: restingPill ? `${restingPill.width}px` : undefined,
                  transform: restingPill
                    ? `translate3d(${restingPill.left}px, 0, 0)`
                    : undefined,
                }}
                className={cn(
                  'app-glass-pill pointer-events-none absolute inset-y-1.5 left-0 z-0 rounded-full',
                  restingReady &&
                    'transition-[transform,width,opacity] duration-300 ease-[cubic-bezier(0.22,1,0.36,1)] motion-reduce:transition-none',
                  !restingPill || activeIndex < 0 || lens !== null
                    ? 'opacity-0'
                    : 'opacity-100',
                )}
              />

              {dockItems.map((item, index) => {
                const active = isNavItemActive(item, location.pathname, currentWorkspaceId)
                const emphasized =
                  hoveredTabIndex === index || (active && lens === null)
                return (
                  <button
                    key={item.to}
                    ref={(el) => {
                      tabRefs.current[index] = el
                    }}
                    type="button"
                    data-dock-item=""
                    aria-current={active ? 'page' : undefined}
                    onPointerDown={(e) =>
                      handleDockPointerDown(e, { type: 'tab', index })
                    }
                    onClick={() => {
                      if (performance.now() < suppressClickUntilRef.current) return
                      go(item.to)
                    }}
                    className={cn(
                      'relative z-10 flex h-full min-w-0 flex-1 cursor-pointer select-none flex-col items-center justify-center gap-1.5 rounded-full px-2 py-1.5 outline-none transition-[color,transform] duration-200 ease-out motion-reduce:transition-none',
                      emphasized
                        ? 'text-foreground'
                        : 'text-muted-foreground hover:text-foreground',
                      hoveredTabIndex === index && 'scale-[1.06]',
                    )}
                  >
                    <span className="relative flex size-5 shrink-0 items-center justify-center">
                      <item.icon className="size-[1.15rem] shrink-0" />
                    </span>
                    <span className="max-w-full shrink-0 truncate text-xs leading-[1.25] font-medium">
                      {t(item.shortLabelKey || item.labelKey)}
                    </span>
                  </button>
                )
              })}
            </nav>
          )}

          <button
            ref={menuBtnRef}
            type="button"
            data-dock-item=""
            aria-label={menuOpen ? t('dock.closeMenu') : t('dock.openMenu')}
            aria-expanded={menuOpen}
            onPointerDown={(e) => handleDockPointerDown(e, { type: 'menu' })}
            onClick={() => {
              if (performance.now() < suppressClickUntilRef.current) return
              setMenuOpen((prev) => !prev)
            }}
            className={cn(
              'app-glass-dock relative z-10 flex h-[4.75rem] min-h-[68px] min-w-[5.75rem] shrink-0 cursor-pointer select-none flex-col items-center justify-center gap-1.5 rounded-full px-5 py-1.5 text-foreground outline-none backdrop-blur-2xl backdrop-saturate-150 transition-[background-color,transform] duration-200 ease-out hover:bg-accent/60 motion-reduce:transition-none',
              hoveredMenu && 'scale-[1.06]',
            )}
          >
            <span className="relative flex size-5 shrink-0 items-center justify-center">
              {menuOpen ? (
                <XIcon className="size-[1.15rem] shrink-0" />
              ) : (
                <LayoutGridIcon className="size-[1.15rem] shrink-0" />
              )}
              {!menuOpen && hasHiddenActive && (
                <span
                  aria-hidden="true"
                  className="absolute -top-0.5 -right-1.5 size-1.5 rounded-full bg-info"
                />
              )}
            </span>
            <span className="shrink-0 text-xs leading-[1.25] font-medium">
              {t('dock.menuLabel')}
            </span>
          </button>

          {lens && (
            <div
              aria-hidden="true"
              style={{
                width: `${lens.width}px`,
                height: `${lens.height}px`,
                transform: `translate3d(${lens.left}px, ${lens.top}px, 0)`,
                opacity: lens.fadeOut ? 0 : 1,
              }}
              className={cn(
                'pointer-events-none absolute top-0 left-0 z-20',
                lens.phase === 'dragging' && 'app-glass-lens-drag',
                lens.phase === 'spring-back' && 'app-glass-lens-spring',
                lens.phase === 'settling' && 'app-glass-lens-settle',
              )}
            >
              <div
                data-lifted={isDragging ? 'true' : 'false'}
                className="app-glass-lens app-glass-lens-surface size-full rounded-full"
              />
            </div>
          )}
        </div>
      </div>

      <Sheet open={menuOpen} onOpenChange={setMenuOpen}>
        <SheetContent
          side="bottom"
          showCloseButton
          className="flex max-h-[82svh] flex-col gap-0 rounded-t-3xl border-t border-sidebar-border bg-sidebar/94 p-0 text-sidebar-foreground backdrop-blur-2xl"
        >
          <div
            aria-hidden="true"
            className="mx-auto mt-2.5 h-1 w-10 shrink-0 rounded-full bg-muted-foreground/30"
          />
          <SheetHeader className="flex flex-row items-center gap-2.5 px-4 pt-3 pb-2">
            <div className="flex size-8 shrink-0 items-center justify-center overflow-hidden rounded-lg">
              <BrandLogo src={settings.logoUrl} alt={settings.siteName} />
            </div>
            <div className="flex min-w-0 flex-1 flex-col pr-8 text-left leading-tight">
              <SheetTitle className="truncate text-sm font-semibold">
                {settings.siteName}
              </SheetTitle>
              <SheetDescription className="sr-only">
                {t('dock.openMenu')}
              </SheetDescription>
            </div>
          </SheetHeader>

          <SidebarSeparator className="mx-0" />

          <div className="flex min-h-0 flex-1 flex-col overflow-y-auto py-1">
            {visibleGroups.map((group) => (
              <SidebarGroup key={group.id}>
                <SidebarGroupLabel>{t(group.labelKey)}</SidebarGroupLabel>
                <SidebarGroupContent>
                  <SidebarMenu>
                    {group.items.map((item) => {
                      const active = isNavItemActive(
                        item,
                        location.pathname,
                        currentWorkspaceId,
                      )
                      return (
                        <SidebarMenuItem key={item.to}>
                          <SidebarMenuButton
                            asChild
                            isActive={active}
                            className="transition-colors duration-150"
                          >
                            <NavLink
                              to={item.to}
                              end={item.end}
                              onClick={(e) => handleNavClick(e, item.to)}
                            >
                              <item.icon />
                              <span>{t(item.labelKey)}</span>
                            </NavLink>
                          </SidebarMenuButton>
                        </SidebarMenuItem>
                      )
                    })}
                  </SidebarMenu>
                </SidebarGroupContent>
              </SidebarGroup>
            ))}

            {isAdmin && (
              <SidebarGroup>
                <SidebarGroupLabel>{t('sidebar.workspaces')}</SidebarGroupLabel>
                <SidebarGroupAction
                  title={t('sidebar.createWorkspace')}
                  aria-label={t('sidebar.createWorkspace')}
                  onClick={() => setCreateOpen(true)}
                >
                  <PlusIcon />
                </SidebarGroupAction>
                <SidebarGroupContent>
                  <SidebarMenu>
                    {workspaces.map((ws) => {
                      const to =
                        location.pathname === '/channels'
                          ? `/channels?workspace=${ws.id}`
                          : `/routes?workspace=${ws.id}`
                      const active =
                        (location.pathname === '/routes' || location.pathname === '/channels') &&
                        currentWorkspaceId === ws.id
                      return (
                        <SidebarMenuItem key={ws.id}>
                          <SidebarMenuButton
                            asChild
                            isActive={active}
                            className="transition-colors duration-150"
                          >
                            <NavLink to={to} onClick={(e) => handleNavClick(e, to)}>
                              <FolderIcon />
                              <span>{ws.name}</span>
                            </NavLink>
                          </SidebarMenuButton>
                          <SidebarMenuBadge className="tabular-nums text-muted-foreground">
                            {ws.item_count ?? ws.itemCount ?? 0}
                          </SidebarMenuBadge>
                        </SidebarMenuItem>
                      )
                    })}
                  </SidebarMenu>
                </SidebarGroupContent>
              </SidebarGroup>
            )}
          </div>

          <SidebarSeparator className="mx-0" />
          <div className="p-2 pb-[calc(0.5rem+env(safe-area-inset-bottom))]">
            <SidebarUserMenu
              onAction={() => setMenuOpen(false)}
              onChangePassword={() => setPasswordOpen(true)}
              onOpenSecurity={() => setSecurityOpen(true)}
            />
          </div>
        </SheetContent>
      </Sheet>

      <ChangePasswordSheet open={passwordOpen} onOpenChange={setPasswordOpen} />
      <SecurityAccountSheet open={securityOpen} onOpenChange={setSecurityOpen} />

      <Sheet open={createOpen} onOpenChange={setCreateOpen}>
        <SheetContent
          side="bottom"
          className="flex flex-col gap-0 rounded-t-3xl border-t border-border/70 bg-popover p-0"
        >
          <SheetHeader className="px-4 pt-4 pb-3">
            <SheetTitle>{t('sidebar.createWorkspace')}</SheetTitle>
            <SheetDescription>{t('sidebar.createWorkspaceDescMobile')}</SheetDescription>
          </SheetHeader>
          <form onSubmit={handleCreateWorkspace} className="flex flex-col">
            <div className="px-4 py-3">
              <FieldGroup>
                <Field>
                  <FieldLabel htmlFor="mb-ws-name">{t('sidebar.wsName')}</FieldLabel>
                  <Input
                    id="mb-ws-name"
                    value={form.name}
                    onChange={(e) => setForm((p) => ({ ...p, name: e.target.value }))}
                    placeholder={t('sidebar.wsNamePlaceholder')}
                    required
                  />
                </Field>
                <Field>
                  <FieldLabel htmlFor="mb-ws-desc">{t('sidebar.wsDesc')}</FieldLabel>
                  <Input
                    id="mb-ws-desc"
                    value={form.description}
                    onChange={(e) => setForm((p) => ({ ...p, description: e.target.value }))}
                    placeholder={t('sidebar.wsDescPlaceholder')}
                  />
                </Field>
                <Field
                  orientation="horizontal"
                  className="items-center justify-between rounded-lg border p-3"
                >
                  <div>
                    <FieldLabel htmlFor="mb-ws-default">{t('sidebar.wsDefault')}</FieldLabel>
                    <FieldDescription>{t('sidebar.wsDefaultDesc')}</FieldDescription>
                  </div>
                  <Switch
                    id="mb-ws-default"
                    checked={form.isDefault}
                    onCheckedChange={(checked) => setForm((p) => ({ ...p, isDefault: checked }))}
                  />
                </Field>
              </FieldGroup>
            </div>
            <SheetFooter className="flex-row justify-end gap-2 border-t px-4 pt-3 pb-[calc(0.75rem+env(safe-area-inset-bottom))]">
              <Button type="button" variant="outline" onClick={() => setCreateOpen(false)}>
                {t('common.cancel')}
              </Button>
              <Button type="submit">{t('sidebar.wsSubmit')}</Button>
            </SheetFooter>
          </form>
        </SheetContent>
      </Sheet>
    </>
  )
}
