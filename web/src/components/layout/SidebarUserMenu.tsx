import { useCallback, useEffect, useRef, useState } from 'react'
import {
  ChevronsUpDownIcon,
  EyeIcon,
  EyeOffIcon,
  FingerprintIcon,
  KeyRoundIcon,
  Link2Icon,
  LogOutIcon,
  PencilIcon,
  PlusIcon,
  SettingsIcon,
  ShieldIcon,
  Trash2Icon,
  UnlinkIcon,
} from 'lucide-react'
import { toast } from 'sonner'
import {
  AlertDialog,
  AlertDialogAction,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogHeader,
  AlertDialogTitle,
} from '@/components/ui/alert-dialog'
import { Avatar, AvatarFallback } from '@/components/ui/avatar'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuGroup,
  DropdownMenuItem,
  DropdownMenuLabel,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from '@/components/ui/dropdown-menu'
import { Empty, EmptyDescription, EmptyHeader, EmptyTitle } from '@/components/ui/empty'
import { Field, FieldGroup, FieldLabel } from '@/components/ui/field'
import { Input } from '@/components/ui/input'
import {
  InputGroup,
  InputGroupAddon,
  InputGroupButton,
  InputGroupInput,
} from '@/components/ui/input-group'
import { Separator } from '@/components/ui/separator'
import {
  Sheet,
  SheetContent,
  SheetDescription,
  SheetFooter,
  SheetHeader,
  SheetTitle,
} from '@/components/ui/sheet'
import {
  SidebarMenu,
  SidebarMenuButton,
  SidebarMenuItem,
  useSidebar,
} from '@/components/ui/sidebar'
import { Spinner } from '@/components/ui/spinner'
import { API_ENDPOINTS } from '@/config'
import { useAuth } from '@/context/auth'
import { useI18n } from '@/i18n'
import { apiFetch } from '@/lib/api'
import {
  getPasskeyCapabilities,
  lookupPasskeyProviderName,
  registerPasskey,
  signalAllAcceptedCredentials,
} from '@/lib/passkey'
import { useTransitionNavigate } from '@/lib/view-transition'
import type { PasskeyCredentialItem, PublicOAuthProvider, UserOAuthIdentity } from '@/types'

export function SidebarUserMenu({
  onAction,
  onChangePassword,
  onOpenSecurity,
}: {
  onAction?: () => void
  onChangePassword: () => void
  onOpenSecurity?: () => void
}) {
  const { user, logout } = useAuth()
  const { t } = useI18n()
  const { state, isMobile } = useSidebar()
  const transitionNavigate = useTransitionNavigate()
  const openSideways = !isMobile && state === 'collapsed'

  const triggerRef = useRef<HTMLButtonElement | null>(null)
  const pressInnerRef = useRef<HTMLSpanElement | null>(null)
  const [menuOpen, setMenuOpen] = useState(false)

  const selectAction = (action: () => void) => () => {
    onAction?.()
    action()
  }

  const playTriggerPress = () => {
    const el = pressInnerRef.current
    if (!el) return
    el.classList.remove('app-tap-press')
    void el.offsetWidth
    el.classList.add('app-tap-press')
  }

  const initials = (user?.username || 'U').slice(0, 2).toUpperCase()
  const isAdmin = user?.role === 'admin' || user?.role === 'root'
  const roleLabel =
    user?.role === 'root'
      ? t('role.badgeRoot')
      : user?.role === 'admin'
        ? t('role.badgeAdmin')
        : t('role.badgeUser')

  return (
    <SidebarMenu>
      <SidebarMenuItem>
        <DropdownMenu open={menuOpen} onOpenChange={setMenuOpen}>
          <DropdownMenuTrigger asChild>
            <SidebarMenuButton
              ref={triggerRef}
              size="lg"
              data-tap-animated=""
              tooltip={openSideways ? user?.username || t('user.fallbackName') : undefined}
              onPointerDown={() => playTriggerPress()}
              className="transition-colors duration-150 data-[state=open]:bg-sidebar-accent data-[state=open]:text-sidebar-accent-foreground"
            >
              <span
                ref={pressInnerRef}
                onAnimationEnd={(e) => {
                  if (e.animationName === 'app-tap-press') {
                    e.currentTarget.classList.remove('app-tap-press')
                  }
                }}
                className="flex min-w-0 flex-1 items-center gap-2 group-data-[collapsible=icon]:gap-0"
              >
                <Avatar className="size-8 rounded-lg">
                  <AvatarFallback className="rounded-lg bg-primary/12 font-medium text-primary">
                    {initials}
                  </AvatarFallback>
                </Avatar>
                <div className="grid flex-1 text-left text-sm leading-tight transition-[opacity,transform] duration-200 ease-out motion-reduce:transition-none group-data-[collapsible=icon]:pointer-events-none group-data-[collapsible=icon]:-translate-x-1.5 group-data-[collapsible=icon]:opacity-0">
                  <span className="flex items-center gap-1.5 truncate font-medium">
                    <span className="truncate">{user?.username}</span>
                    <Badge variant="secondary" className="shrink-0 text-[10px]">
                      {roleLabel}
                    </Badge>
                  </span>
                  <span className="truncate text-xs text-muted-foreground">
                    {user?.email || user?.department}
                  </span>
                </div>
                <ChevronsUpDownIcon className="ml-auto transition-[opacity,transform] duration-200 ease-out motion-reduce:transition-none group-data-[collapsible=icon]:pointer-events-none group-data-[collapsible=icon]:-translate-x-1.5 group-data-[collapsible=icon]:opacity-0" />
              </span>
            </SidebarMenuButton>
          </DropdownMenuTrigger>
          <DropdownMenuContent
            className="app-user-menu-content w-(--radix-dropdown-menu-trigger-width) min-w-56 rounded-lg"
            side={openSideways ? 'right' : 'top'}
            align={openSideways ? 'end' : 'start'}
            sideOffset={openSideways ? 8 : 6}
            onPointerDownOutside={(event) => {
              const orig = event.detail.originalEvent
              const rect = triggerRef.current?.getBoundingClientRect()
              if (!rect || typeof orig.clientX !== 'number' || typeof orig.clientY !== 'number') {
                return
              }
              if (
                orig.clientX >= rect.left &&
                orig.clientX <= rect.right &&
                orig.clientY >= rect.top &&
                orig.clientY <= rect.bottom
              ) {
                playTriggerPress()
              }
            }}
          >
            <DropdownMenuLabel className="p-0 font-normal">
              <div className="flex items-center gap-2.5 px-2 py-2 text-left text-sm">
                <Avatar className="size-8 rounded-lg">
                  <AvatarFallback className="rounded-lg bg-primary/12 font-medium text-primary">
                    {initials}
                  </AvatarFallback>
                </Avatar>
                <div className="grid flex-1 text-left text-sm leading-tight">
                  <div className="flex items-center gap-1.5">
                    <span className="truncate font-medium">{user?.username}</span>
                    <Badge variant="outline" className="shrink-0 text-[10px]">
                      {user?.department || t('common.defaultTeam')}
                    </Badge>
                  </div>
                  <span className="truncate text-xs text-muted-foreground">
                    {user?.email || t('user.noEmail')}
                  </span>
                </div>
              </div>
            </DropdownMenuLabel>
            <DropdownMenuSeparator />
            <DropdownMenuGroup>
              {isAdmin && (
                <DropdownMenuItem
                  onSelect={selectAction(() => transitionNavigate('/admin/settings'))}
                >
                  <SettingsIcon />
                  {t('user.settings')}
                </DropdownMenuItem>
              )}
              {onOpenSecurity && (
                <DropdownMenuItem onSelect={selectAction(onOpenSecurity)}>
                  <KeyRoundIcon />
                  {t('user.security')}
                </DropdownMenuItem>
              )}
              <DropdownMenuItem onSelect={selectAction(onChangePassword)}>
                <ShieldIcon />
                {t('user.changePassword')}
              </DropdownMenuItem>
            </DropdownMenuGroup>
            <DropdownMenuSeparator />
            <DropdownMenuGroup>
              <DropdownMenuItem
                onSelect={selectAction(async () => {
                  await logout()
                  transitionNavigate('/login')
                })}
              >
                <LogOutIcon />
                {t('user.logout')}
              </DropdownMenuItem>
            </DropdownMenuGroup>
          </DropdownMenuContent>
        </DropdownMenu>
      </SidebarMenuItem>
    </SidebarMenu>
  )
}

export function ChangePasswordSheet({
  open,
  onOpenChange,
}: {
  open: boolean
  onOpenChange: (open: boolean) => void
}) {
  const { isDemoMode, changePassword } = useAuth()
  const { t } = useI18n()
  const [curPwd, setCurPwd] = useState('')
  const [newPwd, setNewPwd] = useState('')
  const [showCur, setShowCur] = useState(false)
  const [showNew, setShowNew] = useState(false)
  const [saving, setSaving] = useState(false)

  const handleOpenChange = (nextOpen: boolean) => {
    if (!nextOpen) {
      setCurPwd('')
      setNewPwd('')
      setShowCur(false)
      setShowNew(false)
    }
    onOpenChange(nextOpen)
  }

  const handleChangePwd = async (e: React.FormEvent) => {
    e.preventDefault()
    setSaving(true)
    try {
      await changePassword({ currentPassword: curPwd, newPassword: newPwd })
      toast.success(isDemoMode ? t('user.pwdUpdatedDemo') : t('user.pwdUpdated'))
      handleOpenChange(false)
    } catch (err) {
      toast.error(err instanceof Error ? err.message : t('user.pwdFailed'))
    } finally {
      setSaving(false)
    }
  }

  return (
    <Sheet open={open} onOpenChange={handleOpenChange}>
      <SheetContent size="xl" className="flex flex-col">
        <SheetHeader>
          <SheetTitle>{t('user.pwdTitle')}</SheetTitle>
          <SheetDescription>{t('user.pwdDesc')}</SheetDescription>
        </SheetHeader>
        <form onSubmit={handleChangePwd} className="flex min-h-0 flex-1 flex-col">
          <div className="min-h-0 flex-1 overflow-y-auto px-4 py-4">
            <FieldGroup>
              <Field>
                <FieldLabel htmlFor="sidebar-cur-pwd">{t('user.curPwd')}</FieldLabel>
                <InputGroup>
                  <InputGroupInput
                    id="sidebar-cur-pwd"
                    name="current-password"
                    type={showCur ? 'text' : 'password'}
                    autoComplete="current-password"
                    enterKeyHint="next"
                    value={curPwd}
                    onChange={(e) => setCurPwd(e.target.value)}
                    required
                  />
                  <InputGroupAddon align="inline-end">
                    <InputGroupButton
                      aria-label={showCur ? t('user.hideCurPwd') : t('user.showCurPwd')}
                      onClick={() => setShowCur((prev) => !prev)}
                    >
                      {showCur ? <EyeOffIcon /> : <EyeIcon />}
                    </InputGroupButton>
                  </InputGroupAddon>
                </InputGroup>
              </Field>
              <Field>
                <FieldLabel htmlFor="sidebar-new-pwd">{t('user.newPwd')}</FieldLabel>
                <InputGroup>
                  <InputGroupInput
                    id="sidebar-new-pwd"
                    name="new-password"
                    type={showNew ? 'text' : 'password'}
                    autoComplete="new-password"
                    enterKeyHint="done"
                    value={newPwd}
                    onChange={(e) => setNewPwd(e.target.value)}
                    minLength={6}
                    required
                  />
                  <InputGroupAddon align="inline-end">
                    <InputGroupButton
                      aria-label={showNew ? t('user.hideNewPwd') : t('user.showNewPwd')}
                      onClick={() => setShowNew((prev) => !prev)}
                    >
                      {showNew ? <EyeOffIcon /> : <EyeIcon />}
                    </InputGroupButton>
                  </InputGroupAddon>
                </InputGroup>
              </Field>
            </FieldGroup>
          </div>
          <SheetFooter className="flex-row justify-end gap-2 border-t pt-3">
            <Button type="button" variant="outline" onClick={() => handleOpenChange(false)}>
              {t('common.cancel')}
            </Button>
            <Button type="submit" disabled={saving}>
              {saving && <Spinner data-icon="inline-start" />}
              {t('user.savePwd')}
            </Button>
          </SheetFooter>
        </form>
      </SheetContent>
    </Sheet>
  )
}

export function SecurityAccountSheet({
  open,
  onOpenChange,
}: {
  open: boolean
  onOpenChange: (open: boolean) => void
}) {
  const { locale, t } = useI18n()
  const [pkEnabled, setPkEnabled] = useState(false)
  const [pkSupported, setPkSupported] = useState(false)
  const [rpId, setRpId] = useState('')
  const [domainError, setDomainError] = useState('')
  const [passkeyUserId, setPasskeyUserId] = useState('')
  const [credentials, setCredentials] = useState<PasskeyCredentialItem[]>([])
  const [newName, setNewName] = useState('')
  const [adding, setAdding] = useState(false)
  const [renamingId, setRenamingId] = useState<string | null>(null)
  const [renameValue, setRenameValue] = useState('')
  const [deleteTarget, setDeleteTarget] = useState<PasskeyCredentialItem | null>(null)

  const [providers, setProviders] = useState<PublicOAuthProvider[]>([])
  const [identities, setIdentities] = useState<UserOAuthIdentity[]>([])

  const loadData = useCallback(async () => {
    try {
      const [pkRes, oauthRes, caps] = await Promise.all([
        apiFetch<{
          enabled: boolean
          rpId: string
          domainError?: string
          userId: string
          credentials: PasskeyCredentialItem[]
        }>(API_ENDPOINTS.passkeyCredentials, { skipLoadingBar: true }),
        apiFetch<{
          providers: PublicOAuthProvider[]
          identities: UserOAuthIdentity[]
        }>(API_ENDPOINTS.oauthIdentities, { skipLoadingBar: true }),
        getPasskeyCapabilities(),
      ])
      setPkEnabled(pkRes.enabled)
      setRpId(pkRes.rpId || '')
      setDomainError(pkRes.domainError || '')
      setPasskeyUserId(pkRes.userId || '')
      setCredentials(pkRes.credentials || [])
      setPkSupported(caps.platformAuthenticator || caps.supported)
      setProviders(oauthRes.providers || [])
      setIdentities(oauthRes.identities || [])
      if (pkRes.rpId && pkRes.userId) {
        void signalAllAcceptedCredentials(
          pkRes.rpId,
          pkRes.userId,
          (pkRes.credentials || []).map((c) => c.id),
        )
      }
    } catch (err) {
      toast.error(err instanceof Error ? err.message : t('common.loadFailed'))
    }
  }, [t])

  useEffect(() => {
    if (open) {
      void loadData()
    }
  }, [open, loadData])

  const handleAddPasskey = async () => {
    setAdding(true)
    try {
      await registerPasskey(newName.trim() || undefined)
      setNewName('')
      toast.success(t('passkey.registeredToast'))
      await loadData()
    } catch (err) {
      const name = err instanceof Error ? err.name : ''
      if (name === 'NotAllowedError' || name === 'AbortError') return
      if (name === 'InvalidStateError') {
        toast.info(t('passkey.alreadyExists'))
        return
      }
      toast.error(err instanceof Error ? err.message : t('passkey.registerFailed'))
    } finally {
      setAdding(false)
    }
  }

  const handleRename = async (id: string) => {
    try {
      await apiFetch(`${API_ENDPOINTS.passkeyCredentials}/${encodeURIComponent(id)}`, {
        method: 'PATCH',
        body: JSON.stringify({ name: renameValue.trim() }),
      })
      setRenamingId(null)
      toast.success(t('common.saved'))
      await loadData()
    } catch (err) {
      toast.error(err instanceof Error ? err.message : t('common.saveFailed'))
    }
  }

  const handleConfirmDelete = async () => {
    if (!deleteTarget) return
    try {
      await apiFetch(`${API_ENDPOINTS.passkeyCredentials}/${encodeURIComponent(deleteTarget.id)}`, {
        method: 'DELETE',
      })
      setDeleteTarget(null)
      toast.success(t('common.deleted'))
      const pkRes = await apiFetch<{
        enabled: boolean
        rpId: string
        userId: string
        credentials: PasskeyCredentialItem[]
      }>(API_ENDPOINTS.passkeyCredentials, { skipLoadingBar: true })
      setCredentials(pkRes.credentials || [])
      if ((pkRes.rpId || rpId) && (pkRes.userId || passkeyUserId)) {
        void signalAllAcceptedCredentials(
          pkRes.rpId || rpId,
          pkRes.userId || passkeyUserId,
          (pkRes.credentials || []).map((c) => c.id),
        )
      }
    } catch (err) {
      toast.error(err instanceof Error ? err.message : t('common.deleteFailed'))
    }
  }

  const handleUnlink = async (providerId: string) => {
    try {
      await apiFetch(`${API_ENDPOINTS.oauthIdentities}/${encodeURIComponent(providerId)}`, {
        method: 'DELETE',
      })
      toast.success(t('oauth.unlinkedToast'))
      await loadData()
    } catch (err) {
      toast.error(err instanceof Error ? err.message : t('common.deleteFailed'))
    }
  }

  const formatEpoch = (ms: number | null | undefined) => {
    if (!ms) return '—'
    try {
      return new Intl.DateTimeFormat(locale, {
        dateStyle: 'medium',
        timeStyle: 'short',
      }).format(new Date(ms))
    } catch {
      return new Date(ms).toLocaleString()
    }
  }

  return (
    <>
      <Sheet open={open} onOpenChange={onOpenChange}>
        <SheetContent size="xl" className="flex flex-col">
          <SheetHeader>
            <SheetTitle>{t('user.securityTitle')}</SheetTitle>
            <SheetDescription>{t('user.securityDesc')}</SheetDescription>
          </SheetHeader>
          <div className="flex min-h-0 flex-1 flex-col gap-6 overflow-y-auto px-4 py-4">
            {/* Passkeys */}
            <div className="flex flex-col gap-3">
              <div className="flex items-center justify-between gap-2">
                <div className="flex items-center gap-2">
                  <FingerprintIcon className="size-4 text-primary" />
                  <h3 className="text-sm font-semibold">{t('passkey.sectionTitle')}</h3>
                </div>
                <Badge variant={pkEnabled ? 'success' : 'outline'}>
                  {pkEnabled ? t('common.enabled') : t('common.disabled')}
                </Badge>
              </div>

              {pkEnabled && domainError && (
                <p className="rounded-lg border bg-muted/40 p-3 text-xs text-muted-foreground">
                  {domainError}
                </p>
              )}

              {pkEnabled && pkSupported && !domainError && (
                <div className="flex flex-wrap items-center gap-2">
                  <Input
                    value={newName}
                    onChange={(e) => setNewName(e.target.value)}
                    placeholder={t('passkey.namePlaceholder')}
                    className="min-w-48 flex-1"
                  />
                  <Button type="button" onClick={() => void handleAddPasskey()} disabled={adding}>
                    {adding ? <Spinner data-icon="inline-start" /> : <PlusIcon data-icon="inline-start" />}
                    {t('passkey.addBtn')}
                  </Button>
                </div>
              )}

              {!pkSupported && pkEnabled && !domainError && (
                <p className="text-xs text-muted-foreground">{t('passkey.unsupportedHint')}</p>
              )}

              {credentials.length === 0 ? (
                <Empty className="py-6">
                  <EmptyHeader>
                    <EmptyTitle>{t('passkey.emptyTitle')}</EmptyTitle>
                    <EmptyDescription>{t('passkey.emptyDesc')}</EmptyDescription>
                  </EmptyHeader>
                </Empty>
              ) : (
                <div className="flex flex-col gap-2">
                  {credentials.map((cred) => {
                    const displayName = cred.name || lookupPasskeyProviderName(cred.aaguid)
                    return (
                      <div
                        key={cred.id}
                        className="flex flex-col gap-2 rounded-lg border p-3 sm:flex-row sm:items-center sm:justify-between"
                      >
                        <div className="flex min-w-0 flex-1 flex-col gap-1">
                          {renamingId === cred.id ? (
                            <div className="flex items-center gap-2">
                              <Input
                                value={renameValue}
                                onChange={(e) => setRenameValue(e.target.value)}
                                className="h-8 text-sm"
                              />
                              <Button size="sm" onClick={() => void handleRename(cred.id)}>
                                {t('common.save')}
                              </Button>
                              <Button
                                size="sm"
                                variant="ghost"
                                onClick={() => setRenamingId(null)}
                              >
                                {t('common.cancel')}
                              </Button>
                            </div>
                          ) : (
                            <div className="flex flex-wrap items-center gap-2">
                              <span className="truncate text-sm font-medium">{displayName}</span>
                              {cred.backedUp && (
                                <Badge variant="secondary">{t('passkey.synced')}</Badge>
                              )}
                            </div>
                          )}
                          <div className="flex flex-wrap gap-x-4 gap-y-0.5 text-xs text-muted-foreground">
                            <span>
                              {t('passkey.registeredAt')}: {formatEpoch(cred.registeredAt)}
                            </span>
                            {cred.lastUsedAt && (
                              <span>
                                {t('passkey.lastUsedAt')}: {formatEpoch(cred.lastUsedAt)}
                              </span>
                            )}
                          </div>
                        </div>
                        <div className="flex shrink-0 items-center gap-1">
                          <Button
                            variant="ghost"
                            size="icon-sm"
                            aria-label={t('common.edit')}
                            onClick={() => {
                              setRenamingId(cred.id)
                              setRenameValue(displayName)
                            }}
                          >
                            <PencilIcon />
                          </Button>
                          <Button
                            variant="ghost"
                            size="icon-sm"
                            aria-label={t('common.delete')}
                            onClick={() => setDeleteTarget(cred)}
                          >
                            <Trash2Icon />
                          </Button>
                        </div>
                      </div>
                    )
                  })}
                </div>
              )}
            </div>

            <Separator />

            {/* Linked OAuth Accounts */}
            <div className="flex flex-col gap-3">
              <div className="flex items-center gap-2">
                <Link2Icon className="size-4 text-primary" />
                <h3 className="text-sm font-semibold">{t('oauth.linkedTitle')}</h3>
              </div>
              {providers.length === 0 ? (
                <p className="text-xs text-muted-foreground">{t('oauth.noProvidersHint')}</p>
              ) : (
                <div className="flex flex-col gap-2">
                  {providers.map((p) => {
                    const linked = identities.find((item) => item.provider_id === p.id)
                    return (
                      <div
                        key={p.id}
                        className="flex flex-wrap items-center justify-between gap-2 rounded-lg border p-3"
                      >
                        <div className="flex min-w-0 flex-col gap-0.5">
                          <div className="flex items-center gap-2">
                            <span className="text-sm font-medium">{p.name}</span>
                            <Badge variant={linked ? 'success' : 'outline'}>
                              {linked ? t('oauth.linked') : t('oauth.notLinked')}
                            </Badge>
                          </div>
                          {linked && (
                            <span className="truncate text-xs text-muted-foreground">
                              {linked.username || linked.email || linked.subject}
                            </span>
                          )}
                        </div>
                        {linked ? (
                          <Button
                            variant="outline"
                            size="sm"
                            onClick={() => void handleUnlink(p.id)}
                          >
                            <UnlinkIcon data-icon="inline-start" />
                            {t('oauth.unlink')}
                          </Button>
                        ) : (
                          <Button
                            variant="secondary"
                            size="sm"
                            onClick={() => {
                              window.location.href = `${API_ENDPOINTS.oauthBase}/${encodeURIComponent(p.id)}/start?mode=bind`
                            }}
                          >
                            <Link2Icon data-icon="inline-start" />
                            {t('oauth.bind')}
                          </Button>
                        )}
                      </div>
                    )
                  })}
                </div>
              )}
            </div>
          </div>
          <SheetFooter className="flex-row justify-end border-t pt-3">
            <Button variant="outline" onClick={() => onOpenChange(false)}>
              {t('common.close')}
            </Button>
          </SheetFooter>
        </SheetContent>
      </Sheet>

      <AlertDialog open={Boolean(deleteTarget)} onOpenChange={(o) => !o && setDeleteTarget(null)}>
        <AlertDialogContent>
          <AlertDialogHeader>
            <AlertDialogTitle>{t('passkey.deleteTitle')}</AlertDialogTitle>
            <AlertDialogDescription>{t('passkey.deleteDesc')}</AlertDialogDescription>
          </AlertDialogHeader>
          <AlertDialogFooter>
            <AlertDialogCancel>{t('common.cancel')}</AlertDialogCancel>
            <AlertDialogAction onClick={() => void handleConfirmDelete()}>
              {t('common.confirmDelete')}
            </AlertDialogAction>
          </AlertDialogFooter>
        </AlertDialogContent>
      </AlertDialog>
    </>
  )
}
