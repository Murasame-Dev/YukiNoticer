import { useEffect, useState } from 'react'
import { useLocation } from 'react-router-dom'
import { SearchIcon } from 'lucide-react'
import { SidebarTrigger } from '@/components/ui/sidebar'
import { Separator } from '@/components/ui/separator'
import {
  Breadcrumb,
  BreadcrumbItem,
  BreadcrumbList,
  BreadcrumbPage,
  BreadcrumbSeparator,
} from '@/components/ui/breadcrumb'
import { Button } from '@/components/ui/button'
import { Badge } from '@/components/ui/badge'
import {
  Sheet,
  SheetContent,
  SheetDescription,
  SheetHeader,
  SheetTitle,
} from '@/components/ui/sheet'
import {
  Command,
  CommandEmpty,
  CommandGroup,
  CommandInput,
  CommandItem,
  CommandList,
} from '@/components/ui/command'
import { LanguageToggle } from '@/components/language-toggle'
import { ThemeToggle } from '@/components/theme-toggle'
import { NAV_GROUPS, resolveRouteSubTitle, resolveRouteTitle, workspaceRoute } from '@/config'
import { useAppSettings } from '@/context/app-settings'
import { useAuth } from '@/context/auth'
import { useI18n } from '@/i18n'
import { useTransitionNavigate } from '@/lib/view-transition'

export function TopBar() {
  const { user } = useAuth()
  const { settings, workspaces } = useAppSettings()
  const { t } = useI18n()
  const location = useLocation()
  const transitionNavigate = useTransitionNavigate()
  const [cmdOpen, setCmdOpen] = useState(false)
  const isAdmin = user?.role === 'admin' || user?.role === 'root'

  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if ((e.metaKey || e.ctrlKey) && e.key.toLowerCase() === 'k') {
        e.preventDefault()
        setCmdOpen((prev) => !prev)
      }
    }
    window.addEventListener('keydown', onKey)
    return () => window.removeEventListener('keydown', onKey)
  }, [])

  const title = resolveRouteTitle(location.pathname, location.search, workspaces, t)
  const subTitle = resolveRouteSubTitle(location.pathname, location.hash, t)

  const go = (path: string) => {
    setCmdOpen(false)
    transitionNavigate(path)
  }

  return (
    <header className="sticky top-0 z-20 flex h-14 shrink-0 items-center justify-between gap-4 border-b bg-background/95 px-4 backdrop-blur transition-colors duration-200">
      <div className="flex min-w-0 items-center gap-2">
        <SidebarTrigger className="hidden md:inline-flex" />
        <Separator orientation="vertical" className="hidden h-5 md:block" />
        <Breadcrumb className="min-w-0">
          <BreadcrumbList className="flex-nowrap">
            <BreadcrumbItem className="hidden min-w-0 sm:inline-flex">
              <span className="truncate text-muted-foreground">{settings.siteName}</span>
            </BreadcrumbItem>
            <BreadcrumbSeparator className="hidden shrink-0 sm:block" />
            <BreadcrumbItem className="min-w-0">
              {subTitle ? (
                <span className="truncate text-muted-foreground">{title}</span>
              ) : (
                <BreadcrumbPage className="truncate">{title}</BreadcrumbPage>
              )}
            </BreadcrumbItem>
            {subTitle && (
              <>
                <BreadcrumbSeparator className="shrink-0" />
                <BreadcrumbItem className="min-w-0">
                  <BreadcrumbPage className="truncate">{subTitle}</BreadcrumbPage>
                </BreadcrumbItem>
              </>
            )}
          </BreadcrumbList>
        </Breadcrumb>
        {__YUKI_DEMO__ && (
          <Badge variant="warning" title={t('demo.hint')}>{t('demo.label')}</Badge>
        )}
      </div>

      <div className="flex shrink-0 items-center gap-1.5">
        <Button
          variant="ghost"
          size="icon"
          aria-label={t('topbar.quickJump')}
          onClick={() => setCmdOpen(true)}
          className="sm:hidden"
        >
          <SearchIcon />
        </Button>
        <Button
          variant="outline"
          size="sm"
          onClick={() => setCmdOpen(true)}
          className="hidden gap-2 sm:flex"
        >
          <SearchIcon data-icon="inline-start" />
          <span className="text-muted-foreground">{t('topbar.quickJump')}</span>
          <Badge variant="secondary" className="font-mono text-xs">
            ⌘K
          </Badge>
        </Button>
        <LanguageToggle />
        <ThemeToggle />
      </div>

      <Sheet open={cmdOpen} onOpenChange={setCmdOpen}>
        <SheetContent size="xl" className="flex flex-col p-0">
          <SheetHeader className="border-b px-4 py-3">
            <SheetTitle>{t('topbar.quickJump')}</SheetTitle>
            <SheetDescription>{t('topbar.quickJumpDesc')}</SheetDescription>
          </SheetHeader>
          <Command className="min-h-0 flex-1 rounded-none!">
            <CommandInput placeholder={t('topbar.searchPlaceholder')} />
            <CommandList className="max-h-none flex-1">
              <CommandEmpty>{t('topbar.noResults')}</CommandEmpty>
              {NAV_GROUPS.filter((group) => !group.adminOnly || isAdmin).map((group) => (
                <CommandGroup key={group.id} heading={t(group.labelKey)}>
                  {group.items
                    .filter((item) => !item.adminOnly || isAdmin)
                    .flatMap((item) => {
                      const label = t(item.labelKey)
                      const entries = [
                        <CommandItem
                          key={item.to}
                          value={[label, ...(item.keywords ?? [])].join(' ')}
                          onSelect={() => go(item.to)}
                        >
                          <item.icon />
                          <span>{label}</span>
                        </CommandItem>,
                      ]
                      if (item.to !== '/' && item.subPages?.length) {
                        for (const sub of item.subPages) {
                          const subLabel = t(sub.labelKey)
                          const target = `${item.to}#${sub.hash}`
                          entries.push(
                            <CommandItem
                              key={target}
                              value={[
                                label,
                                subLabel,
                                sub.hash,
                                ...(sub.aliases ?? []),
                                ...(sub.keywords ?? []),
                              ].join(' ')}
                              onSelect={() => go(target)}
                            >
                              <item.icon />
                              <span>{`${label} · ${subLabel}`}</span>
                            </CommandItem>,
                          )
                        }
                      }
                      return entries
                    })}
                </CommandGroup>
              ))}
              {workspaces.length > 0 && (
                <CommandGroup heading={t('sidebar.workspaces')}>
                  {workspaces.map((ws) => (
                    <CommandItem
                      key={ws.id}
                      value={`${ws.name} ${ws.description}`}
                      onSelect={() => go(workspaceRoute(ws.id))}
                    >
                      {ws.name}
                    </CommandItem>
                  ))}
                </CommandGroup>
              )}
            </CommandList>
          </Command>
        </SheetContent>
      </Sheet>
    </header>
  )
}
