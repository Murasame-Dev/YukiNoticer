import { useState } from 'react'
import { NavLink, useLocation } from 'react-router-dom'
import { FolderIcon, PlusIcon } from 'lucide-react'
import { BrandLogo } from '@/components/common/BrandLogo'
import { toast } from 'sonner'
import {
  Sidebar,
  SidebarContent,
  SidebarFooter,
  SidebarGroup,
  SidebarGroupAction,
  SidebarGroupContent,
  SidebarGroupLabel,
  SidebarHeader,
  SidebarMenu,
  SidebarMenuBadge,
  SidebarMenuButton,
  SidebarMenuItem,
  SidebarRail,
  SidebarSeparator,
  useSidebar,
} from '@/components/ui/sidebar'
import {
  Sheet,
  SheetContent,
  SheetDescription,
  SheetFooter,
  SheetHeader,
  SheetTitle,
} from '@/components/ui/sheet'
import { Button } from '@/components/ui/button'
import { Field, FieldDescription, FieldGroup, FieldLabel } from '@/components/ui/field'
import { Input } from '@/components/ui/input'
import { Switch } from '@/components/ui/switch'
import { ChangePasswordSheet, SecurityAccountSheet, SidebarUserMenu } from '@/components/layout/SidebarUserMenu'
import { NAV_GROUPS } from '@/config'
import { useAppSettings } from '@/context/app-settings'
import { useAuth } from '@/context/auth'
import { useI18n } from '@/i18n'
import { useTransitionNavigate } from '@/lib/view-transition'

export function AppSidebar() {
  const { isMobile } = useSidebar()
  const location = useLocation()
  const { user } = useAuth()
  const { settings, workspaces, addWorkspace } = useAppSettings()
  const { t } = useI18n()
  const transitionNavigate = useTransitionNavigate()
  const [passwordOpen, setPasswordOpen] = useState(false)
  const [securityOpen, setSecurityOpen] = useState(false)
  const [createOpen, setCreateOpen] = useState(false)
  const [form, setForm] = useState({ name: '', description: '', isDefault: false })

  const isAdmin = user?.role === 'admin' || user?.role === 'root'
  const currentWorkspaceId = new URLSearchParams(location.search).get('workspace')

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
    if (`${location.pathname}${location.search}` === to) {
      return
    }
    e.preventDefault()
    transitionNavigate(to)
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
      setForm({ name: '', description: '', isDefault: false })
      transitionNavigate(`/routes?workspace=${created.id}`)
    } catch (err) {
      toast.error(err instanceof Error ? err.message : t('common.saveFailed'))
    }
  }

  if (isMobile) {
    return null
  }

  return (
    <Sidebar collapsible="icon" variant="sidebar">
      <SidebarHeader>
        <SidebarMenu>
          <SidebarMenuItem>
            <SidebarMenuButton size="lg" asChild className="transition-colors duration-150">
              <NavLink to="/" onClick={(e) => handleNavClick(e, '/')}>
                <div className="flex size-8 shrink-0 items-center justify-center overflow-hidden rounded-lg">
                  <BrandLogo src={settings.logoUrl} alt={settings.siteName} />
                </div>
                <span className="truncate text-sm font-semibold transition-[opacity,transform] duration-200 ease-out motion-reduce:transition-none group-data-[collapsible=icon]:pointer-events-none group-data-[collapsible=icon]:-translate-x-1.5 group-data-[collapsible=icon]:opacity-0">
                  {settings.siteName}
                </span>
              </NavLink>
            </SidebarMenuButton>
          </SidebarMenuItem>
        </SidebarMenu>
      </SidebarHeader>

      <SidebarContent>
        {NAV_GROUPS.filter((group) => !group.adminOnly || isAdmin).map((group) => (
          <SidebarGroup key={group.id}>
            <SidebarGroupLabel>{t(group.labelKey)}</SidebarGroupLabel>
            <SidebarGroupContent>
              <SidebarMenu>
                {group.items
                  .filter((item) => !item.adminOnly || isAdmin)
                  .map((item) => {
                    const label = t(item.labelKey)
                    const active = item.end
                      ? location.pathname === item.to
                      : location.pathname === item.to ||
                        location.pathname.startsWith(`${item.to}/`)
                    return (
                      <SidebarMenuItem key={item.to}>
                        <SidebarMenuButton
                          asChild
                          isActive={
                            active &&
                            !((item.to === '/routes' || item.to === '/channels') && currentWorkspaceId)
                          }
                          tooltip={label}
                          className="transition-colors duration-150"
                        >
                          <NavLink
                            to={item.to}
                            end={item.end}
                            onClick={(e) => handleNavClick(e, item.to)}
                          >
                            <item.icon />
                            <span className="transition-[opacity,transform] duration-200 ease-out motion-reduce:transition-none group-data-[collapsible=icon]:-translate-x-1.5 group-data-[collapsible=icon]:opacity-0">
                              {label}
                            </span>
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
                        tooltip={`${ws.name} · ${ws.description}`}
                        className="transition-colors duration-150"
                      >
                        <NavLink to={to} onClick={(e) => handleNavClick(e, to)}>
                          <FolderIcon />
                          <span className="transition-[opacity,transform] duration-200 ease-out motion-reduce:transition-none group-data-[collapsible=icon]:-translate-x-1.5 group-data-[collapsible=icon]:opacity-0">
                            {ws.name}
                          </span>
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
      </SidebarContent>

      <SidebarSeparator className="mx-0 transition-opacity duration-200" />
      <SidebarFooter>
        <SidebarUserMenu
          onChangePassword={() => setPasswordOpen(true)}
          onOpenSecurity={() => setSecurityOpen(true)}
        />
      </SidebarFooter>
      <SidebarRail />

      <ChangePasswordSheet open={passwordOpen} onOpenChange={setPasswordOpen} />
      <SecurityAccountSheet open={securityOpen} onOpenChange={setSecurityOpen} />

      <Sheet open={createOpen} onOpenChange={setCreateOpen}>
        <SheetContent size="xl" className="flex flex-col">
          <SheetHeader>
            <SheetTitle>{t('sidebar.createWorkspace')}</SheetTitle>
            <SheetDescription>{t('sidebar.createWorkspaceDesc')}</SheetDescription>
          </SheetHeader>
          <form onSubmit={handleCreateWorkspace} className="flex min-h-0 flex-1 flex-col">
            <div className="min-h-0 flex-1 overflow-y-auto px-4 py-4">
              <FieldGroup>
                <Field>
                  <FieldLabel htmlFor="sb-ws-name">{t('sidebar.wsName')}</FieldLabel>
                  <Input
                    id="sb-ws-name"
                    value={form.name}
                    onChange={(e) => setForm((p) => ({ ...p, name: e.target.value }))}
                    placeholder={t('sidebar.wsNamePlaceholder')}
                    required
                  />
                </Field>
                <Field>
                  <FieldLabel htmlFor="sb-ws-desc">{t('sidebar.wsDesc')}</FieldLabel>
                  <Input
                    id="sb-ws-desc"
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
                    <FieldLabel htmlFor="sb-ws-default">{t('sidebar.wsDefault')}</FieldLabel>
                    <FieldDescription>{t('sidebar.wsDefaultDesc')}</FieldDescription>
                  </div>
                  <Switch
                    id="sb-ws-default"
                    checked={form.isDefault}
                    onCheckedChange={(checked) => setForm((p) => ({ ...p, isDefault: checked }))}
                  />
                </Field>
              </FieldGroup>
            </div>
            <SheetFooter className="flex-row justify-end gap-2 border-t pt-3">
              <Button type="button" variant="outline" onClick={() => setCreateOpen(false)}>
                {t('common.cancel')}
              </Button>
              <Button type="submit">{t('sidebar.wsSubmit')}</Button>
            </SheetFooter>
          </form>
        </SheetContent>
      </Sheet>
    </Sidebar>
  )
}
