import { useEffect, useRef, useState } from 'react'
import { Link, Navigate, useLocation, useSearchParams } from 'react-router-dom'
import { EyeIcon, EyeOffIcon, FingerprintIcon, KeyRoundIcon } from 'lucide-react'
import { toast } from 'sonner'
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
import { Separator } from '@/components/ui/separator'
import { Spinner } from '@/components/ui/spinner'
import { AuthStage } from '@/components/layout/AuthStage'
import { SmoothHeightBox } from '@/components/layout/SmoothHeightBox'
import { API_ENDPOINTS } from '@/config'
import { useAppSettings } from '@/context/app-settings'
import { useAuth } from '@/context/auth'
import { useI18n } from '@/i18n'
import { authenticateWithPasskey, getPasskeyCapabilities } from '@/lib/passkey'
import { evaluatePasswordStrength } from '@/lib/password'
import { useTransitionNavigate } from '@/lib/view-transition'

export type AuthMode = 'login' | 'register'

const INPUT_CLASS =
  'h-11 rounded-full px-4 text-base md:h-9 md:rounded-lg md:px-3 md:text-sm'
const INPUT_GROUP_CLASS = 'h-11 rounded-full md:h-9 md:rounded-lg'
const ACTION_BTN_CLASS =
  'h-11 w-full rounded-full text-sm font-medium md:h-9 md:rounded-lg'

export function LoginPage() {
  const { settings } = useAppSettings()
  const { initialized, passkeyEnabled, oauthProviders, login, register, setAuthenticatedUser } =
    useAuth()
  const { t } = useI18n()
  const location = useLocation()
  const [searchParams, setSearchParams] = useSearchParams()
  const transitionNavigate = useTransitionNavigate()

  const mode: AuthMode = location.pathname === '/register' ? 'register' : 'login'

  const [username, setUsername] = useState('')
  const [email, setEmail] = useState('')
  const [password, setPassword] = useState('')
  const [showPassword, setShowPassword] = useState(false)
  const [busy, setBusy] = useState(false)
  const [passkeyBusy, setPasskeyBusy] = useState(false)
  const abortRef = useRef<AbortController | null>(null)

  useEffect(() => {
    setShowPassword(false)
  }, [mode])

  // Surface OAuth redirect errors cleanly
  useEffect(() => {
    const errMsg = searchParams.get('oauth_error')
    if (errMsg) {
      toast.error(errMsg)
      const next = new URLSearchParams(searchParams)
      next.delete('oauth_error')
      setSearchParams(next, { replace: true })
    }
  }, [searchParams, setSearchParams])

  // Arm WebAuthn Conditional UI (discoverable autofill) on login page
  useEffect(() => {
    if (mode !== 'login' || !initialized || !passkeyEnabled) return
    let active = true
    const controller = new AbortController()
    abortRef.current = controller

    void (async () => {
      const caps = await getPasskeyCapabilities()
      if (!active || !caps.conditionalGet) return
      const res = await authenticateWithPasskey({ conditional: true, signal: controller.signal })
      if (!active) return
      if (res.status === 'ok') {
        setAuthenticatedUser(res.user)
        toast.success(t('auth.loginSuccess'))
        transitionNavigate('/')
      }
    })()

    return () => {
      active = false
      controller.abort()
      if (abortRef.current === controller) abortRef.current = null
    }
  }, [mode, initialized, passkeyEnabled, setAuthenticatedUser, transitionNavigate, t])

  if (!initialized) {
    return <Navigate to="/setup" replace />
  }

  if (mode === 'register' && !settings.allowRegistration) {
    return <Navigate to="/login" replace />
  }

  const strength = evaluatePasswordStrength(password)
  const strengthLabel = t(`pwd.${strength.level}`)

  const submitAuth = async (e: React.FormEvent) => {
    e.preventDefault()
    setBusy(true)
    try {
      if (mode === 'login') {
        await login({ username, password })
        toast.success(t('auth.loginSuccess'))
      } else {
        await register({ username, email: email || null, password })
        toast.success(t('auth.registerSuccess'))
      }
      transitionNavigate('/')
    } catch (err) {
      toast.error(err instanceof Error ? err.message : t('auth.actionFailed'))
    } finally {
      setBusy(false)
    }
  }

  const handlePasskeySignIn = async () => {
    abortRef.current?.abort()
    const controller = new AbortController()
    abortRef.current = controller
    setPasskeyBusy(true)
    try {
      const res = await authenticateWithPasskey({ conditional: false, signal: controller.signal })
      if (res.status === 'ok') {
        setAuthenticatedUser(res.user)
        toast.success(t('auth.loginSuccess'))
        transitionNavigate('/')
      } else if (res.status === 'unsupported') {
        toast.error(t('passkey.unsupportedHint'))
      } else if (res.status === 'error') {
        toast.error(res.message)
      }
    } finally {
      setPasskeyBusy(false)
    }
  }

  const hasAltAuth = mode === 'login' && (passkeyEnabled || oauthProviders.length > 0)

  return (
    <AuthStage wallpapers={settings.authWallpapers}>
      <div className="flex flex-col gap-5">
        <SmoothHeightBox>
          <div key={mode} className="app-auth-panel-enter flex flex-col gap-6">
            {mode === 'login' && (
              <>
                <div className="flex flex-col items-center gap-1.5 text-center">
                  <h1 id="signin-heading" className="text-2xl font-semibold tracking-tight">
                    {t('auth.loginTitle')}
                  </h1>
                  <p className="text-sm text-muted-foreground">{t(__YUKI_DEMO__ ? 'demo.login' : 'auth.loginDesc')}</p>
                </div>

                <form onSubmit={submitAuth} className="flex flex-col gap-5">
                  <FieldGroup className="gap-4">
                    <Field>
                      <FieldLabel htmlFor="login-user">{t('auth.username')}</FieldLabel>
                      <Input
                        id="login-user"
                        disabled={__YUKI_DEMO__}
                        name="username"
                        autoComplete="username webauthn"
                        aria-describedby="signin-heading"
                        autoFocus
                        spellCheck={false}
                        autoCapitalize="none"
                        autoCorrect="off"
                        enterKeyHint="next"
                        placeholder={t('auth.usernamePlaceholder')}
                        value={username}
                        onChange={(e) => setUsername(e.target.value)}
                        required
                        className={INPUT_CLASS}
                      />
                    </Field>

                    <Field>
                      <FieldLabel htmlFor="login-pwd">{t('auth.password')}</FieldLabel>
                      <InputGroup className={INPUT_GROUP_CLASS}>
                        <InputGroupInput
                          id="login-pwd"
                          disabled={__YUKI_DEMO__}
                          name="password"
                          type={showPassword ? 'text' : 'password'}
                          autoComplete="current-password"
                          enterKeyHint="done"
                          placeholder={t('auth.passwordPlaceholder')}
                          value={password}
                          onChange={(e) => setPassword(e.target.value)}
                          required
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
                    </Field>
                  </FieldGroup>

                  <Button type="submit" disabled={busy} className={ACTION_BTN_CLASS}>
                    {busy && <Spinner data-icon="inline-start" />}
                    {t(__YUKI_DEMO__ ? 'demo.enter' : 'auth.loginSubmit')}
                  </Button>
                </form>

                {hasAltAuth && (
                  <div className="flex flex-col gap-3">
                    <div className="flex items-center gap-3">
                      <Separator className="flex-1" />
                      <span className="shrink-0 text-xs text-muted-foreground">
                        {t('auth.orContinueWith')}
                      </span>
                      <Separator className="flex-1" />
                    </div>

                    {passkeyEnabled && (
                      <Button
                        type="button"
                        variant="outline"
                        disabled={passkeyBusy}
                        onClick={() => void handlePasskeySignIn()}
                        className={ACTION_BTN_CLASS}
                      >
                        {passkeyBusy ? (
                          <Spinner data-icon="inline-start" />
                        ) : (
                          <FingerprintIcon data-icon="inline-start" />
                        )}
                        {t('passkey.signInBtn')}
                      </Button>
                    )}

                    {oauthProviders.length > 0 && (
                      <div className="flex flex-col gap-2">
                        {oauthProviders.map((provider) => (
                          <Button
                            key={provider.id}
                            type="button"
                            variant="outline"
                            className={ACTION_BTN_CLASS}
                            onClick={() => {
                              window.location.href = `${API_ENDPOINTS.oauthBase}/${encodeURIComponent(provider.id)}/start`
                            }}
                          >
                            <KeyRoundIcon data-icon="inline-start" />
                            {t('oauth.signInWith', { name: provider.name })}
                          </Button>
                        ))}
                      </div>
                    )}
                  </div>
                )}

                {settings.allowRegistration && (
                  <p className="text-center text-sm text-muted-foreground">
                    {t('auth.noAccount')}{' '}
                    <Link
                      to="/register"
                      className="font-medium text-foreground underline underline-offset-4 hover:text-primary"
                    >
                      {t('auth.goRegister')}
                    </Link>
                  </p>
                )}
              </>
            )}

            {mode === 'register' && (
              <>
                <div className="flex flex-col items-center gap-1.5 text-center">
                  <h1 className="text-2xl font-semibold tracking-tight">
                    {t('auth.registerTitle')}
                  </h1>
                  <p className="text-sm text-muted-foreground">{t('auth.registerDesc')}</p>
                </div>

                <form onSubmit={submitAuth} className="flex flex-col gap-5">
                  <FieldGroup className="gap-4">
                    <Field>
                      <FieldLabel htmlFor="reg-user">{t('auth.username')}</FieldLabel>
                      <Input
                        id="reg-user"
                        name="username"
                        autoComplete="username"
                        spellCheck={false}
                        autoCapitalize="none"
                        autoCorrect="off"
                        enterKeyHint="next"
                        placeholder={t('auth.usernameMinPlaceholder')}
                        value={username}
                        onChange={(e) => setUsername(e.target.value)}
                        required
                        minLength={2}
                        className={INPUT_CLASS}
                      />
                    </Field>

                    <Field>
                      <FieldLabel htmlFor="reg-email">{t('auth.emailOptional')}</FieldLabel>
                      <Input
                        id="reg-email"
                        name="email"
                        type="email"
                        autoComplete="email"
                        spellCheck={false}
                        enterKeyHint="next"
                        placeholder="name@example.com"
                        value={email}
                        onChange={(e) => setEmail(e.target.value)}
                        className={INPUT_CLASS}
                      />
                    </Field>

                    <Field>
                      <FieldLabel htmlFor="reg-pwd">{t('auth.password')}</FieldLabel>
                      <InputGroup className={INPUT_GROUP_CLASS}>
                        <InputGroupInput
                          id="reg-pwd"
                          name="new-password"
                          type={showPassword ? 'text' : 'password'}
                          autoComplete="new-password"
                          enterKeyHint="done"
                          placeholder={t('auth.passwordMinPlaceholder')}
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

                  <Button type="submit" disabled={busy} className={ACTION_BTN_CLASS}>
                    {busy && <Spinner data-icon="inline-start" />}
                    {t('auth.registerSubmit')}
                  </Button>
                </form>

                <p className="text-center text-sm text-muted-foreground">
                  {t('auth.hasAccount')}{' '}
                  <Link
                    to="/login"
                    className="font-medium text-foreground underline underline-offset-4 hover:text-primary"
                  >
                    {t('auth.goLogin')}
                  </Link>
                </p>
              </>
            )}
          </div>
        </SmoothHeightBox>
      </div>
    </AuthStage>
  )
}
