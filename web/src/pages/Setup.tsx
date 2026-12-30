import { useState } from 'react'
import { Navigate } from 'react-router-dom'
import { EyeIcon, EyeOffIcon, ShieldCheckIcon } from 'lucide-react'
import { toast } from 'sonner'
import { Alert, AlertDescription, AlertTitle } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'
import { Field, FieldDescription, FieldGroup, FieldLabel } from '@/components/ui/field'
import { Input } from '@/components/ui/input'
import {
  InputGroup,
  InputGroupAddon,
  InputGroupButton,
  InputGroupInput,
} from '@/components/ui/input-group'
import { Progress } from '@/components/ui/progress'
import { Spinner } from '@/components/ui/spinner'
import { AuthStage } from '@/components/layout/AuthStage'
import { useAppSettings } from '@/context/app-settings'
import { useAuth } from '@/context/auth'
import { useI18n } from '@/i18n'
import { evaluatePasswordStrength } from '@/lib/password'
import { useTransitionNavigate } from '@/lib/view-transition'

export function SetupPage() {
  const { settings, refreshWorkspaces } = useAppSettings()
  const { initialized, setupAdmin } = useAuth()
  const { t } = useI18n()
  const transitionNavigate = useTransitionNavigate()
  const [username, setUsername] = useState('admin')
  const [email, setEmail] = useState('')
  const [password, setPassword] = useState('')
  const [showPassword, setShowPassword] = useState(false)
  const [busy, setBusy] = useState(false)

  if (initialized) {
    return <Navigate to="/login" replace />
  }

  const strength = evaluatePasswordStrength(password)
  const strengthLabel = t(`pwd.${strength.level}`)

  const submit = async (e: React.FormEvent) => {
    e.preventDefault()
    setBusy(true)
    try {
      await setupAdmin({ username, email: email || null, password })
      await refreshWorkspaces()
      toast.success(t('auth.setupSuccess'))
      transitionNavigate('/')
    } catch (err) {
      toast.error(err instanceof Error ? err.message : t('auth.setupFailed'))
    } finally {
      setBusy(false)
    }
  }

  return (
    <AuthStage wallpapers={settings.authWallpapers}>
      <div className="flex flex-col gap-6">
        <div className="flex flex-col items-center gap-1.5 text-center">
          <h1 className="text-2xl font-semibold tracking-tight">
            {t('auth.setupTitle', { name: settings.siteName })}
          </h1>
          <p className="text-sm text-muted-foreground">{t('auth.setupDesc')}</p>
        </div>

        <Alert variant="info">
          <ShieldCheckIcon />
          <AlertTitle>{t('auth.setupAlertTitle')}</AlertTitle>
          <AlertDescription>{t('auth.setupAlertDesc')}</AlertDescription>
        </Alert>

        <form onSubmit={submit} className="flex flex-col gap-6">
          <FieldGroup className="gap-4">
            <Field>
              <FieldLabel htmlFor="root-username">{t('auth.rootUsername')}</FieldLabel>
              <Input
                id="root-username"
                name="username"
                autoComplete="username"
                spellCheck={false}
                autoCapitalize="none"
                autoCorrect="off"
                enterKeyHint="next"
                value={username}
                onChange={(e) => setUsername(e.target.value)}
                required
                minLength={2}
                className="h-11 rounded-full px-4 text-base md:h-9 md:rounded-lg md:px-3 md:text-sm"
              />
            </Field>
            <Field>
              <FieldLabel htmlFor="root-email">{t('auth.emailOptional')}</FieldLabel>
              <Input
                id="root-email"
                name="email"
                type="email"
                autoComplete="email"
                spellCheck={false}
                enterKeyHint="next"
                value={email}
                onChange={(e) => setEmail(e.target.value)}
                placeholder="admin@example.com"
                className="h-11 rounded-full px-4 text-base md:h-9 md:rounded-lg md:px-3 md:text-sm"
              />
            </Field>
            <Field>
              <FieldLabel htmlFor="root-password">{t('auth.password')}</FieldLabel>
              <InputGroup className="h-11 rounded-full md:h-9 md:rounded-lg">
                <InputGroupInput
                  id="root-password"
                  name="new-password"
                  type={showPassword ? 'text' : 'password'}
                  autoComplete="new-password"
                  enterKeyHint="done"
                  placeholder={t('auth.rootPasswordPlaceholder')}
                  value={password}
                  onChange={(e) => setPassword(e.target.value)}
                  required
                  minLength={6}
                  className="h-full px-4 text-base md:px-3 md:text-sm"
                />
                <InputGroupAddon align="inline-end" className="pr-1.5">
                  <InputGroupButton
                    aria-label={showPassword ? t('pwd.hide') : t('pwd.show')}
                    onClick={() => setShowPassword((prev) => !prev)}
                  >
                    {showPassword ? <EyeOffIcon /> : <EyeIcon />}
                  </InputGroupButton>
                </InputGroupAddon>
              </InputGroup>
              <div className="flex flex-col gap-1.5 pt-1">
                <Progress value={strength.value} className="h-1.5" />
                <FieldDescription>{strengthLabel}</FieldDescription>
              </div>
            </Field>
          </FieldGroup>

          <Button
            type="submit"
            disabled={busy}
            className="h-11 w-full rounded-full text-sm font-medium md:h-9 md:rounded-lg"
          >
            {busy && <Spinner data-icon="inline-start" />}
            {t('auth.setupSubmit')}
          </Button>
        </form>
      </div>
    </AuthStage>
  )
}
