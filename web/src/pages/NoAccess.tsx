import { useState } from 'react'
import { KeyRoundIcon, LogOutIcon, RefreshCwIcon, ShieldAlertIcon, ShieldIcon } from 'lucide-react'
import { toast } from 'sonner'
import { BrandLogo } from '@/components/common/BrandLogo'
import { LanguageToggle } from '@/components/language-toggle'
import { ChangePasswordSheet, SecurityAccountSheet } from '@/components/layout/SidebarUserMenu'
import { ThemeToggle } from '@/components/theme-toggle'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import {
  Card,
  CardContent,
  CardDescription,
  CardFooter,
  CardHeader,
  CardTitle,
} from '@/components/ui/card'
import { Separator } from '@/components/ui/separator'
import { Spinner } from '@/components/ui/spinner'
import { API_ENDPOINTS } from '@/config'
import { useAppSettings } from '@/context/app-settings'
import { useAuth } from '@/context/auth'
import { useI18n } from '@/i18n'
import { apiFetch } from '@/lib/api'
import { useTransitionNavigate } from '@/lib/view-transition'
import type { UserProfile } from '@/types'

export function NoAccessPage() {
  const { settings } = useAppSettings()
  const { user, setAuthenticatedUser, logout } = useAuth()
  const { t } = useI18n()
  const transitionNavigate = useTransitionNavigate()

  const [checking, setChecking] = useState(false)
  const [passwordOpen, setPasswordOpen] = useState(false)
  const [securityOpen, setSecurityOpen] = useState(false)

  const handleRefreshAccess = async () => {
    setChecking(true)
    try {
      const res = await apiFetch<{ user: UserProfile }>(API_ENDPOINTS.me)
      if (res.user.role === 'admin' || res.user.role === 'root') {
        setAuthenticatedUser(res.user)
        toast.success(t('noAccess.upgradedToast'))
        transitionNavigate('/')
      } else {
        setAuthenticatedUser(res.user)
        toast.info(t('noAccess.stillMemberToast'))
      }
    } catch (err) {
      toast.error(err instanceof Error ? err.message : t('common.loadFailed'))
    } finally {
      setChecking(false)
    }
  }

  const handleLogout = async () => {
    await logout()
    transitionNavigate('/login')
  }

  return (
    <div className="flex min-h-svh flex-col bg-background">
      <header className="sticky top-0 z-20 flex h-14 shrink-0 items-center justify-between gap-4 border-b bg-background/95 px-4 backdrop-blur md:px-6">
        <div className="flex min-w-0 items-center gap-2.5">
          <div className="flex size-8 shrink-0 items-center justify-center overflow-hidden rounded-lg">
            <BrandLogo src={settings.logoUrl} alt={settings.siteName} />
          </div>
          <span className="truncate text-sm font-semibold">{settings.siteName}</span>
        </div>
        <div className="flex shrink-0 items-center gap-1.5">
          <LanguageToggle />
          <ThemeToggle />
        </div>
      </header>

      <main className="flex flex-1 items-center justify-center p-4 md:p-6">
        <Card className="w-full max-w-lg">
          <CardHeader className="flex flex-col items-center gap-3 text-center">
            <div className="flex size-12 items-center justify-center rounded-full bg-muted text-muted-foreground">
              <ShieldAlertIcon className="size-6" />
            </div>
            <div className="flex flex-col gap-1.5">
              <CardTitle className="text-xl">{t('noAccess.title')}</CardTitle>
              <CardDescription>{t('noAccess.desc')}</CardDescription>
            </div>
          </CardHeader>

          <CardContent className="flex flex-col gap-4">
            <div className="flex flex-col gap-3 rounded-lg border bg-muted/40 p-4 text-sm">
              <div className="flex items-center justify-between gap-3">
                <span className="text-muted-foreground">{t('noAccess.accountLabel')}</span>
                <div className="flex min-w-0 flex-col items-end">
                  <span className="truncate font-medium">
                    {user?.displayName || user?.username}
                  </span>
                  <span className="truncate text-xs text-muted-foreground">
                    @{user?.username}
                    {user?.email ? ` · ${user.email}` : ''}
                  </span>
                </div>
              </div>
              <Separator />
              <div className="flex items-center justify-between gap-3">
                <span className="text-muted-foreground">{t('noAccess.roleLabel')}</span>
                <div className="flex flex-col items-end gap-1">
                  <Badge variant="outline">{t('role.user')}</Badge>
                  <span className="text-xs text-muted-foreground">{t('noAccess.roleHint')}</span>
                </div>
              </div>
              {user?.department && (
                <>
                  <Separator />
                  <div className="flex items-center justify-between gap-3">
                    <span className="text-muted-foreground">{t('members.colTeam')}</span>
                    <span className="font-medium">{user.department}</span>
                  </div>
                </>
              )}
            </div>
          </CardContent>

          <CardFooter className="flex flex-wrap items-center justify-center gap-2 border-t pt-4">
            <Button onClick={() => void handleRefreshAccess()} disabled={checking}>
              {checking ? (
                <Spinner data-icon="inline-start" />
              ) : (
                <RefreshCwIcon data-icon="inline-start" />
              )}
              {t('noAccess.refreshBtn')}
            </Button>
            <Button variant="outline" onClick={() => setSecurityOpen(true)}>
              <ShieldIcon data-icon="inline-start" />
              {t('user.security')}
            </Button>
            <Button variant="outline" onClick={() => setPasswordOpen(true)}>
              <KeyRoundIcon data-icon="inline-start" />
              {t('user.changePassword')}
            </Button>
            <Button variant="ghost" onClick={() => void handleLogout()}>
              <LogOutIcon data-icon="inline-start" />
              {t('user.logout')}
            </Button>
          </CardFooter>
        </Card>
      </main>

      <ChangePasswordSheet open={passwordOpen} onOpenChange={setPasswordOpen} />
      <SecurityAccountSheet open={securityOpen} onOpenChange={setSecurityOpen} />
    </div>
  )
}
