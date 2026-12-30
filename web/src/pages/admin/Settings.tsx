import { useCallback, useEffect, useRef, useState } from 'react'
import {
  CopyIcon,
  FingerprintIcon,
  KeyRoundIcon,
  PencilIcon,
  PlusIcon,
  RotateCcwIcon,
  SparklesIcon,
  Trash2Icon,
  UploadIcon,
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
import { Combobox } from '@/components/ui/combobox'
import { Empty, EmptyDescription, EmptyHeader, EmptyTitle } from '@/components/ui/empty'
import { Field, FieldDescription, FieldError, FieldGroup, FieldLabel } from '@/components/ui/field'
import { Input } from '@/components/ui/input'
import {
  Sheet,
  SheetContent,
  SheetDescription,
  SheetFooter,
  SheetHeader,
  SheetTitle,
} from '@/components/ui/sheet'
import { Spinner } from '@/components/ui/spinner'
import { Switch } from '@/components/ui/switch'
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from '@/components/ui/table'
import { Tabs, TabsContent, TabsList, TabsTrigger } from '@/components/ui/tabs'
import { Textarea } from '@/components/ui/textarea'
import { BrandLogo } from '@/components/common/BrandLogo'
import { PageHeader } from '@/components/common/PageHeader'
import { WallpaperSettingsPanel } from '@/components/layout/WallpaperSettingsPanel'
import { API_ENDPOINTS, APP_CONFIG, OVERLAY_POSITION_OPTIONS } from '@/config'
import { useAppSettings } from '@/context/app-settings'
import { useHashTab } from '@/hooks/use-hash-tab'
import { SUPPORTED_LOCALES, useI18n } from '@/i18n'
import { apiFetch, apiRequest } from '@/lib/api'
import { copyText } from '@/lib/clipboard'
import type {
  CORSConfig,
  FontFileInfo,
  ListenersResponse,
  Locale,
  OAuthProviderConfig,
  OverlayPosition,
  PasskeyConfig,
  SystemSettings,
} from '@/types'

const SETTINGS_TABS = ['general', 'auth', 'security', 'listeners', 'wallpaper'] as const

const POLICY_FIELDS = [
  { key: 'delivery_retries', label: 'settings.deliveryRetries', min: 0, max: 30 },
  { key: 'retry_backoff_ms', label: 'settings.retryBackoff', min: 1, max: 120000 },
  { key: 'prune_interval_min', label: 'settings.pruneInterval', min: 1, max: 525600 },
  { key: 'succeeded_job_retention_days', label: 'settings.succeededJobRetention', min: 1, max: 36500 },
  { key: 'log_retention_days', label: 'settings.retentionDays', min: 0, max: 36500 },
  { key: 'log_max_rows', label: 'settings.retentionMaxRows', min: 0, max: 2147483647 },
] as const

type PolicyKey = (typeof POLICY_FIELDS)[number]['key']

const linesToArr = (raw: string) =>
  raw
    .split(/[\n,]+/)
    .map((s) => s.trim())
    .filter(Boolean)

interface OAuthForm {
  id: string
  name: string
  kind: OAuthProviderConfig['kind']
  enabled: boolean
  client_id: string
  client_secret: string
  issuer_url: string
  auth_url: string
  token_url: string
  userinfo_url: string
  redirect_url: string
  scopesText: string
  username_claim: string
  email_claim: string
  allow_signup: boolean
  auto_link_by_email: boolean
  default_role: 'user' | 'admin'
}

const DEFAULT_OAUTH_FORM: OAuthForm = {
  id: '',
  name: '',
  kind: 'github',
  enabled: true,
  client_id: '',
  client_secret: '',
  issuer_url: '',
  auth_url: '',
  token_url: '',
  userinfo_url: '',
  redirect_url: '',
  scopesText: 'read:user, user:email',
  username_claim: '',
  email_claim: '',
  allow_signup: true,
  auto_link_by_email: true,
  default_role: 'user',
}

export function SettingsPage() {
  const { settings, updateSettings, uploadBrandLogo, resetBrandLogo } = useAppSettings()
  const { locale, setLocale, t } = useI18n()
  const [activeTab, setActiveTab] = useHashTab(SETTINGS_TABS, 'general')

  // General & Brand
  const [siteName, setSiteName] = useState(settings.siteName)
  const [logoUrl, setLogoUrl] = useState(settings.logoUrl || APP_CONFIG.logo)
  const [uploadingLogo, setUploadingLogo] = useState(false)
  const logoInputRef = useRef<HTMLInputElement | null>(null)
  const [allowRegistration, setAllowRegistration] = useState(settings.allowRegistration)
  const [toastPosition, setToastPosition] = useState<OverlayPosition>(settings.toastPosition)
  const [sys, setSys] = useState<SystemSettings>({
    secure_mode: false,
    nginx_mode: false,
    font_en: '',
    font_zh: '',
    trusted_proxies: '',
    delivery_retries: 2,
    retry_backoff_ms: 500,
    prune_interval_min: 360,
    succeeded_job_retention_days: 7,
    log_retention_days: 30,
    log_max_rows: 50000,
    db_driver: 'sqlite',
    encryption_enabled: false,
    metrics_token_configured: false,
  })
  const [loadState, setLoadState] = useState<'loading' | 'ready' | 'error'>('loading')
  const [policyDraft, setPolicyDraft] = useState<Partial<Record<PolicyKey, string>>>({})
  const [savingPolicy, setSavingPolicy] = useState(false)
  const [fonts, setFonts] = useState<string[]>([])
  const [fontFiles, setFontFiles] = useState<FontFileInfo[]>([])
  const [uploadingFont, setUploadingFont] = useState(false)
  const fontInputRef = useRef<HTMLInputElement | null>(null)
  const [deleteFontTarget, setDeleteFontTarget] = useState<FontFileInfo | null>(null)
  const [previewStyle, setPreviewStyle] = useState('mac-light')
  const [previewUrl, setPreviewUrl] = useState<string | null>(null)
  const [previewing, setPreviewing] = useState(false)

  // Auth: Passkey & OAuth
  const [passkeyCfg, setPasskeyCfg] = useState<PasskeyConfig>({
    enabled: true,
    rp_display_name: 'YukiNoticer',
    rp_id: '',
    rp_origins: [],
    user_verification: 'preferred',
  })
  const [rpOriginsText, setRpOriginsText] = useState('')
  const [oauthProviders, setOAuthProviders] = useState<OAuthProviderConfig[]>([])
  const [oauthOpen, setOAuthOpen] = useState(false)
  const [editingOAuth, setEditingOAuth] = useState<OAuthProviderConfig | null>(null)
  const [oauthForm, setOAuthForm] = useState<OAuthForm>(DEFAULT_OAUTH_FORM)
  const [savingOAuth, setSavingOAuth] = useState(false)
  const [discovering, setDiscovering] = useState(false)
  const [deleteOAuthTarget, setDeleteOAuthTarget] = useState<OAuthProviderConfig | null>(null)

  // CORS
  const [cors, setCors] = useState<CORSConfig>({
    enabled: true,
    apply_to_admin: true,
    apply_to_webhook: true,
    strict_origin_check: false,
    allowed_origins: [],
    allowed_methods: ['GET', 'POST', 'PUT', 'PATCH', 'DELETE', 'OPTIONS'],
    allowed_headers: ['Content-Type', 'Authorization', 'Token', 'X-Webhook-Token'],
    expose_headers: [],
    allow_credentials: true,
    max_age_sec: 600,
  })
  const [originsText, setOriginsText] = useState('')
  const [methodsText, setMethodsText] = useState('')
  const [headersText, setHeadersText] = useState('')

  // Listeners
  const [listenersResp, setListenersResp] = useState<ListenersResponse>({
    share_webhook_on_admin: true,
    share_webhook_locked: false,
    listeners: [],
  })
  const [newPort, setNewPort] = useState('')

  useEffect(() => {
    setSiteName(settings.siteName)
    setLogoUrl(settings.logoUrl || APP_CONFIG.logo)
    setAllowRegistration(settings.allowRegistration)
    setToastPosition(settings.toastPosition)
  }, [settings])

  const loadBackendSettings = useCallback(async () => {
    setLoadState('loading')
    try {
      const [s, f, ff, c, l, pk, op] = await Promise.all([
        apiFetch<SystemSettings>(API_ENDPOINTS.systemSettings, { skipLoadingBar: true }),
        apiFetch<string[]>(API_ENDPOINTS.fonts, { skipLoadingBar: true }),
        apiFetch<FontFileInfo[]>(API_ENDPOINTS.fontFiles, { skipLoadingBar: true }),
        apiFetch<CORSConfig>(API_ENDPOINTS.corsSettings, { skipLoadingBar: true }),
        apiFetch<ListenersResponse>(API_ENDPOINTS.listeners, { skipLoadingBar: true }),
        apiFetch<PasskeyConfig>(API_ENDPOINTS.passkeySettings, { skipLoadingBar: true }),
        apiFetch<OAuthProviderConfig[]>(API_ENDPOINTS.oauthSettings, { skipLoadingBar: true }),
      ])
      setSys(s)
      setFonts(f)
      setFontFiles(ff || [])
      setCors(c)
      setOriginsText((c.allowed_origins || []).join('\n'))
      setMethodsText((c.allowed_methods || []).join(', '))
      setHeadersText((c.allowed_headers || []).join(', '))
      setListenersResp(l)
      setPasskeyCfg(pk)
      setRpOriginsText((pk.rp_origins || []).join('\n'))
      setOAuthProviders(op || [])
      setLoadState('ready')
    } catch (err) {
      setLoadState('error')
      toast.error(err instanceof Error ? err.message : t('common.loadFailed'))
    }
  }, [t])

  useEffect(() => {
    void loadBackendSettings()
  }, [loadBackendSettings])

  useEffect(() => {
    return () => {
      if (previewUrl) URL.revokeObjectURL(previewUrl)
    }
  }, [previewUrl])

  const formatFileSize = (bytes: number) => {
    if (bytes >= 1024 * 1024) return `${(bytes / (1024 * 1024)).toFixed(2)} MB`
    if (bytes >= 1024) return `${(bytes / 1024).toFixed(1)} KB`
    return `${bytes} B`
  }

  const handleUploadFont = async (e: React.ChangeEvent<HTMLInputElement>) => {
    const file = e.target.files?.[0]
    e.target.value = ''
    if (!file) return
    setUploadingFont(true)
    try {
      const form = new FormData()
      form.append('file', file)
      const res = await apiFetch<{
        file: FontFileInfo
        fonts: string[]
        files: FontFileInfo[]
      }>(API_ENDPOINTS.fontUpload, {
        method: 'POST',
        body: form,
      })
      setFonts(res.fonts || [])
      setFontFiles(res.files || [])
      toast.success(t('settings.fontUploaded', { name: res.file.name }))
    } catch (err) {
      toast.error(err instanceof Error ? err.message : t('settings.fontUploadFailed'))
    } finally {
      setUploadingFont(false)
    }
  }

  const handleConfirmDeleteFont = async () => {
    if (!deleteFontTarget) return
    try {
      const res = await apiFetch<{
        fonts: string[]
        files: FontFileInfo[]
      }>(`${API_ENDPOINTS.fonts}/${encodeURIComponent(deleteFontTarget.name)}`, {
        method: 'DELETE',
      })
      setFonts(res.fonts || [])
      setFontFiles(res.files || [])
      setSys((p) => ({
        ...p,
        font_en: p.font_en === deleteFontTarget.name ? '' : p.font_en,
        font_zh: p.font_zh === deleteFontTarget.name ? '' : p.font_zh,
      }))
      setDeleteFontTarget(null)
      toast.success(t('common.deleted'))
    } catch (err) {
      toast.error(err instanceof Error ? err.message : t('common.deleteFailed'))
    }
  }

  const handlePreviewFontCard = async () => {
    setPreviewing(true)
    try {
      const res = await apiRequest(API_ENDPOINTS.fontPreview, {
        method: 'POST',
        credentials: 'include',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({
          style: previewStyle,
          font_en: sys.font_en,
          font_zh: sys.font_zh,
        }),
      })
      if (!res.ok) {
        const errData = (await res.json().catch(() => ({}))) as { detail?: string }
        throw new Error(errData.detail || t('tpl.previewFailed'))
      }
      const blob = await res.blob()
      const nextUrl = URL.createObjectURL(blob)
      setPreviewUrl((prev) => {
        if (prev) URL.revokeObjectURL(prev)
        return nextUrl
      })
    } catch (err) {
      toast.error(err instanceof Error ? err.message : t('tpl.previewFailed'))
    } finally {
      setPreviewing(false)
    }
  }

  const handleUploadLogo = async (e: React.ChangeEvent<HTMLInputElement>) => {
    const file = e.target.files?.[0]
    e.target.value = ''
    if (!file) return
    setUploadingLogo(true)
    try {
      const nextUrl = await uploadBrandLogo(file)
      setLogoUrl(nextUrl)
      toast.success(t('settings.logoUploaded'))
    } catch (err) {
      toast.error(err instanceof Error ? err.message : t('common.saveFailed'))
    } finally {
      setUploadingLogo(false)
    }
  }

  const handleResetLogo = async () => {
    try {
      const nextUrl = await resetBrandLogo()
      setLogoUrl(nextUrl)
      toast.success(t('settings.logoReset'))
    } catch (err) {
      toast.error(err instanceof Error ? err.message : t('common.saveFailed'))
    }
  }

  const saveGeneral = async () => {
    if (loadState !== 'ready') return
    try {
      await updateSettings({
        siteName: siteName.trim() || APP_CONFIG.name,
        logoUrl: logoUrl.trim(),
        allowRegistration,
        toastPosition,
      })
      await apiFetch(API_ENDPOINTS.systemSettings, {
        method: 'PATCH',
        body: JSON.stringify({
          font_en: sys.font_en,
          font_zh: sys.font_zh,
        }),
      })
      toast.success(t('settings.savedToast'))
    } catch (err) {
      toast.error(err instanceof Error ? err.message : t('common.saveFailed'))
    }
  }

  const savePasskeySettings = async () => {
    try {
      const saved = await apiFetch<PasskeyConfig>(API_ENDPOINTS.passkeySettings, {
        method: 'PUT',
        body: JSON.stringify({
          ...passkeyCfg,
          rp_origins: linesToArr(rpOriginsText),
        }),
      })
      setPasskeyCfg(saved)
      setRpOriginsText((saved.rp_origins || []).join('\n'))
      toast.success(t('settings.savedToast'))
    } catch (err) {
      toast.error(err instanceof Error ? err.message : t('common.saveFailed'))
    }
  }

  const openCreateOAuth = () => {
    setEditingOAuth(null)
    setOAuthForm(DEFAULT_OAUTH_FORM)
    setOAuthOpen(true)
  }

  const openEditOAuth = (p: OAuthProviderConfig) => {
    setEditingOAuth(p)
    setOAuthForm({
      id: p.id,
      name: p.name,
      kind: p.kind,
      enabled: p.enabled,
      client_id: p.client_id,
      client_secret: '',
      issuer_url: p.issuer_url,
      auth_url: p.auth_url,
      token_url: p.token_url,
      userinfo_url: p.userinfo_url,
      redirect_url: p.redirect_url,
      scopesText: (p.scopes || []).join(', '),
      username_claim: p.username_claim,
      email_claim: p.email_claim,
      allow_signup: p.allow_signup,
      auto_link_by_email: p.auto_link_by_email,
      default_role: p.default_role === 'admin' ? 'admin' : 'user',
    })
    setOAuthOpen(true)
  }

  const handleOAuthKindChange = (kind: OAuthProviderConfig['kind']) => {
    setOAuthForm((prev) => {
      const defaultScopes =
        kind === 'github'
          ? 'read:user, user:email'
          : kind === 'google'
            ? 'openid, email, profile'
            : kind === 'oidc'
              ? 'openid, profile, email'
              : prev.scopesText
      return {
        ...prev,
        kind,
        scopesText: editingOAuth ? prev.scopesText : defaultScopes,
      }
    })
  }

  const handleDiscoverOIDC = async () => {
    if (!oauthForm.issuer_url.trim()) return
    setDiscovering(true)
    try {
      const doc = await apiFetch<{
        authorization_endpoint?: string
        token_endpoint?: string
        userinfo_endpoint?: string
      }>(API_ENDPOINTS.oauthDiscover, {
        method: 'POST',
        body: JSON.stringify({ issuer_url: oauthForm.issuer_url.trim() }),
      })
      setOAuthForm((prev) => ({
        ...prev,
        auth_url: doc.authorization_endpoint || prev.auth_url,
        token_url: doc.token_endpoint || prev.token_url,
        userinfo_url: doc.userinfo_endpoint || prev.userinfo_url,
      }))
      toast.success(t('oauth.discoveredToast'))
    } catch (err) {
      toast.error(err instanceof Error ? err.message : t('oauth.discoverFailed'))
    } finally {
      setDiscovering(false)
    }
  }

  const handleSaveOAuth = async (e: React.FormEvent) => {
    e.preventDefault()
    setSavingOAuth(true)
    try {
      const payload: Record<string, unknown> = {
        id: oauthForm.id.trim(),
        name: oauthForm.name.trim(),
        kind: oauthForm.kind,
        enabled: oauthForm.enabled,
        client_id: oauthForm.client_id.trim(),
        issuer_url: oauthForm.issuer_url.trim(),
        auth_url: oauthForm.auth_url.trim(),
        token_url: oauthForm.token_url.trim(),
        userinfo_url: oauthForm.userinfo_url.trim(),
        redirect_url: oauthForm.redirect_url.trim(),
        scopes: linesToArr(oauthForm.scopesText),
        username_claim: oauthForm.username_claim.trim(),
        email_claim: oauthForm.email_claim.trim(),
        allow_signup: oauthForm.allow_signup,
        auto_link_by_email: oauthForm.auto_link_by_email,
        default_role: oauthForm.default_role,
      }
      if (editingOAuth) {
        if (oauthForm.client_secret) payload.client_secret = oauthForm.client_secret
        await apiFetch(`${API_ENDPOINTS.oauthSettings}/${encodeURIComponent(editingOAuth.id)}`, {
          method: 'PATCH',
          body: JSON.stringify(payload),
        })
      } else {
        payload.client_secret = oauthForm.client_secret
        await apiFetch(API_ENDPOINTS.oauthSettings, {
          method: 'POST',
          body: JSON.stringify(payload),
        })
      }
      toast.success(t('common.saved'))
      setOAuthOpen(false)
      await loadBackendSettings()
    } catch (err) {
      toast.error(err instanceof Error ? err.message : t('common.saveFailed'))
    } finally {
      setSavingOAuth(false)
    }
  }

  const confirmDeleteOAuth = async () => {
    if (!deleteOAuthTarget) return
    try {
      await apiFetch(`${API_ENDPOINTS.oauthSettings}/${encodeURIComponent(deleteOAuthTarget.id)}`, {
        method: 'DELETE',
      })
      setDeleteOAuthTarget(null)
      toast.success(t('common.deleted'))
      await loadBackendSettings()
    } catch (err) {
      toast.error(err instanceof Error ? err.message : t('common.deleteFailed'))
    }
  }

  const saveSecurity = async () => {
    if (loadState !== 'ready') return
    try {
      await apiFetch(API_ENDPOINTS.systemSettings, {
        method: 'PATCH',
        body: JSON.stringify({
          secure_mode: sys.secure_mode,
          nginx_mode: sys.nginx_mode,
          trusted_proxies: sys.trusted_proxies,
        }),
      })
      const savedCORS = await apiFetch<CORSConfig>(API_ENDPOINTS.corsSettings, {
        method: 'PUT',
        body: JSON.stringify({
          ...cors,
          allowed_origins: linesToArr(originsText),
          allowed_methods: linesToArr(methodsText),
          allowed_headers: linesToArr(headersText),
          max_age_sec: Number(cors.max_age_sec) || 600,
        }),
      })
      setCors(savedCORS)
      toast.success(t('settings.savedToast'))
    } catch (err) {
      toast.error(err instanceof Error ? err.message : t('common.saveFailed'))
    }
  }

  const togglePrimaryShare = async (share: boolean) => {
    if (loadState !== 'ready' || listenersResp.share_webhook_locked) return
    try {
      const updated = await apiFetch<ListenersResponse>(API_ENDPOINTS.listenersPrimary, {
        method: 'PATCH',
        body: JSON.stringify({ share_webhook_on_admin: share }),
      })
      setListenersResp(updated)
      toast.success(t('settings.savedToast'))
    } catch (err) {
      toast.error(err instanceof Error ? err.message : t('common.saveFailed'))
    }
  }

  const addListener = async (e: React.FormEvent) => {
    e.preventDefault()
    if (!newPort.trim()) return
    try {
      await apiFetch(API_ENDPOINTS.listeners, {
        method: 'POST',
        body: JSON.stringify({ addr: newPort.trim() }),
      })
      setNewPort('')
      const updated = await apiFetch<ListenersResponse>(API_ENDPOINTS.listeners)
      setListenersResp(updated)
      toast.success(t('settings.portAdded'))
    } catch (err) {
      toast.error(err instanceof Error ? err.message : t('common.saveFailed'))
    }
  }

  const toggleListener = async (id: string, enabled: boolean) => {
    try {
      await apiFetch(`${API_ENDPOINTS.listeners}/${encodeURIComponent(id)}`, {
        method: 'PATCH',
        body: JSON.stringify({ enabled }),
      })
      const updated = await apiFetch<ListenersResponse>(API_ENDPOINTS.listeners)
      setListenersResp(updated)
    } catch (err) {
      toast.error(err instanceof Error ? err.message : t('common.saveFailed'))
    }
  }

  const removeListener = async (id: string) => {
    try {
      await apiFetch(`${API_ENDPOINTS.listeners}/${encodeURIComponent(id)}`, {
        method: 'DELETE',
      })
      const updated = await apiFetch<ListenersResponse>(API_ENDPOINTS.listeners)
      setListenersResp(updated)
      toast.success(t('common.deleted'))
    } catch (err) {
      toast.error(err instanceof Error ? err.message : t('common.deleteFailed'))
    }
  }

  const fontOptions = [
    { value: '', label: t('settings.fontDefault') },
    ...fonts.map((f) => ({ value: f, label: f })),
  ]

  // Never PATCH defaults or unrelated settings. Keep empty inputs distinct from a valid zero.
  const policyReady =
    loadState === 'ready' && POLICY_FIELDS.every(({ key }) => Number.isInteger(sys[key]))
  const policyPatch: Partial<Pick<SystemSettings, PolicyKey>> = {}
  const policyFields = POLICY_FIELDS.map((field) => {
    const { key, min, max } = field
    const value = policyDraft[key] ?? String(sys[key])
    const n = Number(value)
    // An unchanged legacy limit may exceed the current maximum. Leave it intact.
    const edited = value !== String(sys[key])
    const invalid = edited && (!/^[0-9]+$/.test(value) || n < min || n > max)
    if (edited && !invalid && n !== sys[key]) policyPatch[key] = n
    return { ...field, value, invalid }
  })
  const canSavePolicy =
    policyReady &&
    !savingPolicy &&
    Object.keys(policyPatch).length > 0 &&
    !policyFields.some(({ invalid }) => invalid)

  const savePolicy = async (event: React.FormEvent) => {
    event.preventDefault()
    if (!canSavePolicy) return
    setSavingPolicy(true)
    try {
      await apiFetch(API_ENDPOINTS.systemSettings, {
        method: 'PATCH',
        body: JSON.stringify(policyPatch),
      })
      setSys((prev) => ({ ...prev, ...policyPatch }))
      setPolicyDraft({})
      toast.success(t('settings.policySaved'))
    } catch (err) {
      toast.error(err instanceof Error ? err.message : t('common.saveFailed'))
    } finally {
      setSavingPolicy(false)
    }
  }

  const limits = sys.runtime
  const origin = typeof window !== 'undefined' ? window.location.origin : 'http://127.0.0.1:8080'

  return (
    <div className="flex flex-col gap-6">
      <PageHeader title={t('nav.settings')} />

      <Tabs value={activeTab} onValueChange={setActiveTab} className="flex flex-col gap-4">
        <TabsList>
          <TabsTrigger value="general">{t('settings.tabGeneral')}</TabsTrigger>
          <TabsTrigger value="auth">{t('settings.tabAuth')}</TabsTrigger>
          <TabsTrigger value="security">{t('settings.tabSecurity')}</TabsTrigger>
          <TabsTrigger value="listeners">{t('settings.tabListeners')}</TabsTrigger>
          <TabsTrigger value="wallpaper">{t('settings.tabWallpaper')}</TabsTrigger>
        </TabsList>

        <TabsContent value="general" className="flex flex-col gap-4">
          <Card>
            <CardHeader>
              <CardTitle className="text-base">{t('settings.brandTitle')}</CardTitle>
              <CardDescription>{t('settings.brandDesc')}</CardDescription>
            </CardHeader>
            <CardContent>
              <FieldGroup>
                <div className="flex flex-wrap items-center gap-4 rounded-lg border p-3">
                  <div className="flex size-12 shrink-0 items-center justify-center overflow-hidden rounded-xl border">
                    <BrandLogo src={logoUrl} alt={siteName} />
                  </div>
                  <div className="flex min-w-48 flex-1 flex-col gap-1">
                    <span className="text-sm font-medium">{t('settings.logoLabel')}</span>
                    <Input
                      value={logoUrl}
                      onChange={(e) => setLogoUrl(e.target.value)}
                      placeholder="/brand-logo.svg"
                      className="h-8 font-mono text-xs"
                    />
                  </div>
                  <div className="flex items-center gap-2">
                    <input
                      ref={logoInputRef}
                      type="file"
                      accept=".svg,.png,.jpg,.jpeg,.webp,.ico,.avif"
                      className="hidden"
                      onChange={(e) => void handleUploadLogo(e)}
                    />
                    <Button
                      type="button"
                      variant="outline"
                      size="sm"
                      disabled={uploadingLogo}
                      onClick={() => logoInputRef.current?.click()}
                    >
                      {uploadingLogo ? (
                        <Spinner data-icon="inline-start" />
                      ) : (
                        <UploadIcon data-icon="inline-start" />
                      )}
                      {t('settings.logoUploadBtn')}
                    </Button>
                    <Button
                      type="button"
                      variant="ghost"
                      size="sm"
                      onClick={() => void handleResetLogo()}
                    >
                      <RotateCcwIcon data-icon="inline-start" />
                      {t('wp.restoreDefault')}
                    </Button>
                  </div>
                </div>

                <div className="grid gap-4 sm:grid-cols-2">
                  <Field>
                    <FieldLabel htmlFor="sys-name">{t('settings.siteName')}</FieldLabel>
                    <Input
                      id="sys-name"
                      value={siteName}
                      onChange={(e) => setSiteName(e.target.value)}
                    />
                  </Field>
                  <Field>
                    <FieldLabel htmlFor="sys-locale">{t('lang.label')}</FieldLabel>
                    <Combobox
                      id="sys-locale"
                      searchable={false}
                      value={locale}
                      onValueChange={(v) => setLocale(v as Locale)}
                      options={SUPPORTED_LOCALES.map((item) => ({
                        value: item.value,
                        label: item.label,
                      }))}
                    />
                  </Field>
                </div>

                <Field>
                  <FieldLabel htmlFor="sys-toast-pos">{t('settings.toastPosLabel')}</FieldLabel>
                  <Combobox
                    id="sys-toast-pos"
                    searchable={false}
                    value={toastPosition}
                    onValueChange={(v) => setToastPosition(v as OverlayPosition)}
                    options={OVERLAY_POSITION_OPTIONS.map((opt) => ({
                      value: opt.value,
                      label: t(opt.labelKey),
                    }))}
                  />
                  <FieldDescription>{t('settings.toastPosDesc')}</FieldDescription>
                </Field>

                <div className="grid gap-4 sm:grid-cols-2">
                  <Field>
                    <FieldLabel htmlFor="sys-font-zh">{t('settings.fontZh')}</FieldLabel>
                    <Combobox
                      id="sys-font-zh"
                      value={sys.font_zh}
                      onValueChange={(v) => setSys((p) => ({ ...p, font_zh: v }))}
                      options={fontOptions}
                    />
                  </Field>
                  <Field>
                    <FieldLabel htmlFor="sys-font-en">{t('settings.fontEn')}</FieldLabel>
                    <Combobox
                      id="sys-font-en"
                      value={sys.font_en}
                      onValueChange={(v) => setSys((p) => ({ ...p, font_en: v }))}
                      options={fontOptions}
                    />
                  </Field>
                </div>

                <div className="flex flex-col gap-3 rounded-lg border p-3">
                  <div className="flex flex-wrap items-center justify-between gap-2">
                    <div className="flex flex-col gap-0.5">
                      <span className="text-sm font-medium">{t('settings.fontFilesTitle')}</span>
                      <span className="text-xs text-muted-foreground">
                        {t('settings.fontFilesDesc')}
                      </span>
                    </div>
                    <div className="flex flex-wrap items-center gap-2">
                      <input
                        ref={fontInputRef}
                        type="file"
                        accept=".ttf,.otf,.ttc"
                        className="hidden"
                        onChange={(e) => void handleUploadFont(e)}
                      />
                      <Button
                        type="button"
                        variant="outline"
                        size="sm"
                        disabled={uploadingFont}
                        onClick={() => fontInputRef.current?.click()}
                      >
                        {uploadingFont ? (
                          <Spinner data-icon="inline-start" />
                        ) : (
                          <UploadIcon data-icon="inline-start" />
                        )}
                        {t('settings.fontUploadBtn')}
                      </Button>
                    </div>
                  </div>

                  {fontFiles.length === 0 ? (
                    <p className="text-xs text-muted-foreground">{t('settings.fontFilesEmpty')}</p>
                  ) : (
                    <div className="overflow-x-auto">
                      <Table>
                        <TableHeader>
                          <TableRow>
                            <TableHead>{t('settings.fontColName')}</TableHead>
                            <TableHead>{t('settings.fontColSize')}</TableHead>
                            <TableHead className="text-right">{t('common.actions')}</TableHead>
                          </TableRow>
                        </TableHeader>
                        <TableBody>
                          {fontFiles.map((f) => (
                            <TableRow key={f.name}>
                              <TableCell className="font-mono text-xs">{f.name}</TableCell>
                              <TableCell className="text-xs text-muted-foreground tabular-nums">
                                {formatFileSize(f.size)}
                              </TableCell>
                              <TableCell className="text-right">
                                <div className="flex flex-wrap items-center justify-end gap-1">
                                  <Button
                                    type="button"
                                    variant={sys.font_zh === f.name ? 'secondary' : 'outline'}
                                    size="sm"
                                    onClick={() => setSys((p) => ({ ...p, font_zh: f.name }))}
                                  >
                                    {t('settings.setAsZh')}
                                  </Button>
                                  <Button
                                    type="button"
                                    variant={sys.font_en === f.name ? 'secondary' : 'outline'}
                                    size="sm"
                                    onClick={() => setSys((p) => ({ ...p, font_en: f.name }))}
                                  >
                                    {t('settings.setAsEn')}
                                  </Button>
                                  <Button
                                    type="button"
                                    variant="ghost"
                                    size="icon-sm"
                                    aria-label={t('common.delete')}
                                    onClick={() => setDeleteFontTarget(f)}
                                  >
                                    <Trash2Icon />
                                  </Button>
                                </div>
                              </TableCell>
                            </TableRow>
                          ))}
                        </TableBody>
                      </Table>
                    </div>
                  )}

                  <div className="flex flex-wrap items-center gap-2 border-t pt-3">
                    <Combobox
                      value={previewStyle}
                      onValueChange={setPreviewStyle}
                      searchable={false}
                      className="w-44"
                      options={[
                        { value: 'mac-light', label: 'Mac Light' },
                        { value: 'material-design', label: 'Material Design' },
                        { value: 'shadcn-ui', label: 'shadcn/ui' },
                        { value: 'terminal-dark', label: 'Terminal Dark' },
                      ]}
                    />
                    <Button
                      type="button"
                      variant="secondary"
                      size="sm"
                      disabled={previewing}
                      onClick={() => void handlePreviewFontCard()}
                    >
                      {previewing && <Spinner data-icon="inline-start" />}
                      {t('settings.fontPreviewBtn')}
                    </Button>
                  </div>
                  {previewUrl && (
                    <div className="overflow-hidden rounded-lg border bg-muted/30 p-2">
                      <img
                        src={previewUrl}
                        alt={t('settings.fontPreviewBtn')}
                        className="mx-auto max-w-full rounded-md"
                      />
                    </div>
                  )}
                </div>

                <Field
                  orientation="horizontal"
                  className="items-center justify-between rounded-lg border p-3"
                >
                  <div>
                    <FieldLabel htmlFor="sys-reg">{t('settings.allowReg')}</FieldLabel>
                    <FieldDescription>{t('settings.allowRegDesc')}</FieldDescription>
                  </div>
                  <Switch
                    id="sys-reg"
                    checked={allowRegistration}
                    onCheckedChange={setAllowRegistration}
                  />
                </Field>

              </FieldGroup>
            </CardContent>
            <CardFooter className="border-t pt-4">
              <Button disabled={loadState !== 'ready'} onClick={() => void saveGeneral()}>
                {t('settings.saveBtn')}
              </Button>
            </CardFooter>
          </Card>

          <form noValidate onSubmit={savePolicy}>
            <Card>
              <CardHeader>
                <CardTitle>{t('settings.policyTitle')}</CardTitle>
                <CardDescription>{t('settings.policyDesc')}</CardDescription>
              </CardHeader>
              <CardContent>
                {policyReady ? (
                  <FieldGroup className="grid gap-4 sm:grid-cols-2">
                    {policyFields.map(({ key, label, value, min, max, invalid }) => (
                      <Field key={key} data-invalid={invalid} data-disabled={savingPolicy}>
                        <FieldLabel htmlFor={key}>{t(label)}</FieldLabel>
                        <Input
                          id={key}
                          type="number"
                          inputMode="numeric"
                          min={min}
                          max={max}
                          step={1}
                          required
                          disabled={savingPolicy}
                          value={value}
                          aria-invalid={invalid}
                          aria-describedby={invalid ? `${key}-error` : undefined}
                          onChange={(event) => {
                            const raw = event.target.value
                            setPolicyDraft((prev) => ({ ...prev, [key]: raw }))
                          }}
                        />
                        {invalid && (
                          <FieldError id={`${key}-error`}>
                            {t('settings.policyRange', { min, max })}
                          </FieldError>
                        )}
                      </Field>
                    ))}
                    <FieldDescription className="sm:col-span-2">
                      {t('settings.retentionDesc')}
                    </FieldDescription>
                  </FieldGroup>
                ) : loadState === 'loading' ? (
                  <div role="status" className="flex items-center gap-2">
                    <Spinner /> {t('common.loading')}
                  </div>
                ) : (
                  <FieldError>{t('settings.policyLoadFailed')}</FieldError>
                )}
              </CardContent>
              <CardFooter>
                {!policyReady && loadState !== 'loading' ? (
                  <Button type="button" variant="outline" onClick={() => void loadBackendSettings()}>
                    {t('common.refresh')}
                  </Button>
                ) : (
                  <Button type="submit" disabled={!canSavePolicy}>
                    {savingPolicy && <Spinner data-icon="inline-start" />}
                    {t('settings.policySave')}
                  </Button>
                )}
              </CardFooter>
            </Card>
          </form>

          {loadState === 'ready' && limits && (
            <Card>
              <CardHeader>
                <CardTitle>{t('settings.runtimeTitle')}</CardTitle>
                <CardDescription>{t('settings.runtimeDesc')}</CardDescription>
              </CardHeader>
              <CardContent className="flex flex-col gap-4">
                <dl className="grid grid-cols-1 gap-4 sm:grid-cols-2 xl:grid-cols-4">
                  {[
                    { label: t('settings.runtimeWorkers'), value: limits.workers, configured: limits.configured_workers },
                    { label: t('settings.runtimeConnections'), value: limits.connections, configured: limits.configured_connections },
                    { label: t('settings.runtimeBody'), value: `${limits.max_body_bytes.toLocaleString(locale)} B` },
                    { label: t('settings.runtimeTimeout'), value: `${limits.notification_timeout_ms.toLocaleString(locale)} ms` },
                  ].map(({ label, value, configured }) => (
                    <div key={label} className="flex flex-col gap-1">
                      <dt className="text-sm text-muted-foreground">{label}</dt>
                      <dd className="flex flex-wrap items-center gap-2 font-medium tabular-nums">
                        {value}
                        {configured !== undefined && configured !== value && (
                          <Badge variant="outline">{t('settings.runtimeConfigured', { value: configured })}</Badge>
                        )}
                      </dd>
                    </div>
                  ))}
                </dl>
                {sys.db_driver === 'sqlite' && (
                  <p className="text-sm text-muted-foreground">{t('settings.runtimeSQLite')}</p>
                )}
              </CardContent>
              <CardFooter className="border-t pt-4">
                <div className="flex flex-wrap items-center gap-4 text-xs text-muted-foreground">
                  <div className="flex flex-wrap items-center gap-2">
                    <span>{t('settings.dbDriver')}:</span>
                    <Badge variant="outline">{sys.db_driver}</Badge>
                  </div>
                  <div className="flex flex-wrap items-center gap-2">
                    <span>{t('settings.encStatus')}:</span>
                    <Badge variant={sys.encryption_enabled ? 'success' : 'outline'}>
                      {sys.encryption_enabled ? t('settings.encEnabled') : t('settings.encDisabled')}
                    </Badge>
                  </div>
                  <div className="flex flex-wrap items-center gap-2">
                    <span>{t('settings.metricsStatus')}:</span>
                    <Badge variant={sys.metrics_token_configured ? 'success' : 'outline'}>
                      {sys.metrics_token_configured
                        ? t('settings.metricsTokenSet')
                        : t('settings.metricsAdminOnly')}
                    </Badge>
                  </div>
                </div>
              </CardFooter>
            </Card>
          )}
        </TabsContent>

        <TabsContent value="auth" className="flex flex-col gap-4">
          <Card>
            <CardHeader>
              <div className="flex items-center gap-2">
                <FingerprintIcon className="size-4 text-primary" />
                <CardTitle className="text-base">{t('passkey.settingsTitle')}</CardTitle>
              </div>
              <CardDescription>{t('passkey.settingsDesc')}</CardDescription>
            </CardHeader>
            <CardContent>
              <FieldGroup>
                <Field
                  orientation="horizontal"
                  className="items-center justify-between rounded-lg border p-3"
                >
                  <div>
                    <FieldLabel htmlFor="pk-enabled">{t('passkey.enableLabel')}</FieldLabel>
                    <FieldDescription>{t('passkey.enableDesc')}</FieldDescription>
                  </div>
                  <Switch
                    id="pk-enabled"
                    checked={passkeyCfg.enabled}
                    onCheckedChange={(v) => setPasskeyCfg((p) => ({ ...p, enabled: v }))}
                  />
                </Field>

                <div className="grid gap-4 sm:grid-cols-2">
                  <Field>
                    <FieldLabel htmlFor="pk-display">{t('passkey.rpDisplayName')}</FieldLabel>
                    <Input
                      id="pk-display"
                      value={passkeyCfg.rp_display_name}
                      onChange={(e) =>
                        setPasskeyCfg((p) => ({ ...p, rp_display_name: e.target.value }))
                      }
                      placeholder="YukiNoticer"
                    />
                  </Field>
                  <Field>
                    <FieldLabel htmlFor="pk-uv">{t('passkey.userVerification')}</FieldLabel>
                    <Combobox
                      id="pk-uv"
                      searchable={false}
                      value={passkeyCfg.user_verification}
                      onValueChange={(v) =>
                        setPasskeyCfg((p) => ({
                          ...p,
                          user_verification: v as PasskeyConfig['user_verification'],
                        }))
                      }
                      options={[
                        { value: 'preferred', label: 'preferred' },
                        { value: 'required', label: 'required' },
                        { value: 'discouraged', label: 'discouraged' },
                      ]}
                    />
                  </Field>
                </div>

                <Field>
                  <FieldLabel htmlFor="pk-rpid">RP ID</FieldLabel>
                  <Input
                    id="pk-rpid"
                    value={passkeyCfg.rp_id}
                    onChange={(e) => setPasskeyCfg((p) => ({ ...p, rp_id: e.target.value }))}
                    placeholder="example.com"
                  />
                  <FieldDescription>{t('passkey.rpIdDesc')}</FieldDescription>
                </Field>

                <Field>
                  <FieldLabel htmlFor="pk-origins">{t('passkey.rpOrigins')}</FieldLabel>
                  <Textarea
                    id="pk-origins"
                    rows={3}
                    className="font-mono text-xs"
                    value={rpOriginsText}
                    onChange={(e) => setRpOriginsText(e.target.value)}
                    placeholder="https://hooks.example.com"
                  />
                  <FieldDescription>{t('passkey.rpOriginsDesc')}</FieldDescription>
                </Field>
              </FieldGroup>
            </CardContent>
            <CardFooter className="border-t pt-4">
              <Button onClick={() => void savePasskeySettings()}>{t('settings.saveBtn')}</Button>
            </CardFooter>
          </Card>

          <Card>
            <CardHeader className="flex flex-row flex-wrap items-center justify-between gap-2">
              <div className="flex flex-col gap-1">
                <div className="flex items-center gap-2">
                  <KeyRoundIcon className="size-4 text-primary" />
                  <CardTitle className="text-base">{t('oauth.settingsTitle')}</CardTitle>
                </div>
                <CardDescription>{t('oauth.settingsDesc')}</CardDescription>
              </div>
              <Button size="sm" onClick={openCreateOAuth}>
                <PlusIcon data-icon="inline-start" />
                {t('oauth.addProvider')}
              </Button>
            </CardHeader>
            <CardContent className="overflow-x-auto">
              {oauthProviders.length === 0 ? (
                <Empty>
                  <EmptyHeader>
                    <EmptyTitle>{t('oauth.emptyTitle')}</EmptyTitle>
                    <EmptyDescription>{t('oauth.emptyDesc')}</EmptyDescription>
                  </EmptyHeader>
                </Empty>
              ) : (
                <Table>
                  <TableHeader>
                    <TableRow>
                      <TableHead>{t('onebot.colName')}</TableHead>
                      <TableHead>{t('onebot.channelKind')}</TableHead>
                      <TableHead>{t('common.status')}</TableHead>
                      <TableHead>{t('oauth.callbackUrl')}</TableHead>
                      <TableHead className="text-right">{t('common.actions')}</TableHead>
                    </TableRow>
                  </TableHeader>
                  <TableBody>
                    {oauthProviders.map((p) => {
                      const cbURL =
                        p.redirect_url ||
                        `${origin}/api/auth/oauth/${encodeURIComponent(p.id)}/callback`
                      return (
                        <TableRow key={p.id}>
                          <TableCell>
                            <div className="flex items-center gap-2">
                              <span className="font-medium">{p.name}</span>
                              {p.has_client_secret && (
                                <Badge variant="secondary">{t('onebot.secretConfigured')}</Badge>
                              )}
                            </div>
                            <span className="font-mono text-xs text-muted-foreground">{p.id}</span>
                          </TableCell>
                          <TableCell>
                            <Badge variant="outline">{p.kind}</Badge>
                          </TableCell>
                          <TableCell>
                            <Badge variant={p.enabled ? 'success' : 'outline'}>
                              {p.enabled ? t('common.enabled') : t('common.disabled')}
                            </Badge>
                          </TableCell>
                          <TableCell className="max-w-64">
                            <div className="flex items-center gap-1">
                              <span className="truncate font-mono text-xs">{cbURL}</span>
                              <Button
                                variant="ghost"
                                size="icon-sm"
                                aria-label={t('oauth.copyCallback')}
                                onClick={async () => {
                                  await copyText(cbURL)
                                  toast.success(t('oauth.copiedCallback'))
                                }}
                              >
                                <CopyIcon />
                              </Button>
                            </div>
                          </TableCell>
                          <TableCell className="text-right">
                            <div className="flex items-center justify-end gap-1">
                              <Button
                                variant="ghost"
                                size="icon-sm"
                                aria-label={t('common.edit')}
                                onClick={() => openEditOAuth(p)}
                              >
                                <PencilIcon />
                              </Button>
                              <Button
                                variant="ghost"
                                size="icon-sm"
                                aria-label={t('common.delete')}
                                onClick={() => setDeleteOAuthTarget(p)}
                              >
                                <Trash2Icon />
                              </Button>
                            </div>
                          </TableCell>
                        </TableRow>
                      )
                    })}
                  </TableBody>
                </Table>
              )}
            </CardContent>
          </Card>
        </TabsContent>

        <TabsContent value="security" className="flex flex-col gap-4">
          <Card>
            <CardHeader>
              <CardTitle className="text-base">{t('settings.securityTitle')}</CardTitle>
              <CardDescription>{t('settings.securityDesc')}</CardDescription>
            </CardHeader>
            <CardContent>
              <FieldGroup>
                <div className="grid gap-3 sm:grid-cols-2">
                  <Field
                    orientation="horizontal"
                    className="items-center justify-between rounded-lg border p-3"
                  >
                    <div>
                      <FieldLabel htmlFor="sec-mode">{t('settings.secureMode')}</FieldLabel>
                      <FieldDescription>{t('settings.secureModeDesc')}</FieldDescription>
                    </div>
                    <Switch
                      id="sec-mode"
                      checked={sys.secure_mode}
                      onCheckedChange={(v) => setSys((p) => ({ ...p, secure_mode: v }))}
                    />
                  </Field>
                  <Field
                    orientation="horizontal"
                    className="items-center justify-between rounded-lg border p-3"
                  >
                    <div>
                      <FieldLabel htmlFor="ngx-mode">{t('settings.nginxMode')}</FieldLabel>
                      <FieldDescription>{t('settings.nginxModeDesc')}</FieldDescription>
                    </div>
                    <Switch
                      id="ngx-mode"
                      checked={sys.nginx_mode}
                      onCheckedChange={(v) => setSys((p) => ({ ...p, nginx_mode: v }))}
                    />
                  </Field>
                </div>

                <Field>
                  <FieldLabel htmlFor="trusted-proxies">{t('settings.trustedProxies')}</FieldLabel>
                  <Textarea
                    id="trusted-proxies"
                    rows={3}
                    className="font-mono text-xs"
                    value={sys.trusted_proxies}
                    onChange={(e) => setSys((p) => ({ ...p, trusted_proxies: e.target.value }))}
                    placeholder="127.0.0.1/8&#10;10.0.0.0/8"
                  />
                  <FieldDescription>{t('settings.trustedProxiesDesc')}</FieldDescription>
                </Field>

                <div className="grid gap-3 sm:grid-cols-2">
                  <Field
                    orientation="horizontal"
                    className="items-center justify-between rounded-lg border p-3"
                  >
                    <FieldLabel htmlFor="cors-en">{t('settings.corsEnabled')}</FieldLabel>
                    <Switch
                      id="cors-en"
                      checked={cors.enabled}
                      onCheckedChange={(v) => setCors((p) => ({ ...p, enabled: v }))}
                    />
                  </Field>
                  <Field
                    orientation="horizontal"
                    className="items-center justify-between rounded-lg border p-3"
                  >
                    <div>
                      <FieldLabel htmlFor="cors-strict">{t('settings.corsStrict')}</FieldLabel>
                      <FieldDescription>{t('settings.corsStrictDesc')}</FieldDescription>
                    </div>
                    <Switch
                      id="cors-strict"
                      checked={cors.strict_origin_check}
                      onCheckedChange={(v) => setCors((p) => ({ ...p, strict_origin_check: v }))}
                    />
                  </Field>
                </div>

                <div className="grid gap-3 sm:grid-cols-3">
                  <Field
                    orientation="horizontal"
                    className="items-center justify-between rounded-lg border p-3"
                  >
                    <FieldLabel htmlFor="cors-admin">{t('settings.corsAdmin')}</FieldLabel>
                    <Switch
                      id="cors-admin"
                      checked={cors.apply_to_admin}
                      onCheckedChange={(v) => setCors((p) => ({ ...p, apply_to_admin: v }))}
                    />
                  </Field>
                  <Field
                    orientation="horizontal"
                    className="items-center justify-between rounded-lg border p-3"
                  >
                    <FieldLabel htmlFor="cors-wh">{t('settings.corsWebhook')}</FieldLabel>
                    <Switch
                      id="cors-wh"
                      checked={cors.apply_to_webhook}
                      onCheckedChange={(v) => setCors((p) => ({ ...p, apply_to_webhook: v }))}
                    />
                  </Field>
                  <Field
                    orientation="horizontal"
                    className="items-center justify-between rounded-lg border p-3"
                  >
                    <FieldLabel htmlFor="cors-cred">{t('settings.corsCredentials')}</FieldLabel>
                    <Switch
                      id="cors-cred"
                      checked={cors.allow_credentials}
                      onCheckedChange={(v) => setCors((p) => ({ ...p, allow_credentials: v }))}
                    />
                  </Field>
                </div>

                <Field>
                  <FieldLabel htmlFor="cors-origins">{t('settings.corsOrigins')}</FieldLabel>
                  <Textarea
                    id="cors-origins"
                    rows={4}
                    className="font-mono text-xs"
                    value={originsText}
                    onChange={(e) => setOriginsText(e.target.value)}
                    placeholder="https://console.example.com"
                  />
                  <FieldDescription>{t('settings.corsOriginsDesc')}</FieldDescription>
                </Field>

                <div className="grid gap-4 sm:grid-cols-3">
                  <Field>
                    <FieldLabel htmlFor="cors-methods">{t('settings.corsMethods')}</FieldLabel>
                    <Input
                      id="cors-methods"
                      value={methodsText}
                      onChange={(e) => setMethodsText(e.target.value)}
                    />
                  </Field>
                  <Field>
                    <FieldLabel htmlFor="cors-headers">{t('settings.corsHeaders')}</FieldLabel>
                    <Input
                      id="cors-headers"
                      value={headersText}
                      onChange={(e) => setHeadersText(e.target.value)}
                    />
                  </Field>
                  <Field>
                    <FieldLabel htmlFor="cors-age">Max-Age (s)</FieldLabel>
                    <Input
                      id="cors-age"
                      type="number"
                      min={0}
                      value={cors.max_age_sec}
                      onChange={(e) =>
                        setCors((p) => ({ ...p, max_age_sec: Number(e.target.value) || 0 }))
                      }
                    />
                  </Field>
                </div>
              </FieldGroup>
            </CardContent>
            <CardFooter className="border-t pt-4">
              <Button disabled={loadState !== 'ready'} onClick={() => void saveSecurity()}>
                {t('settings.saveBtn')}
              </Button>
            </CardFooter>
          </Card>
        </TabsContent>

        <TabsContent value="listeners" className="flex flex-col gap-4">
          <Card>
            <CardHeader>
              <CardTitle className="text-base">{t('settings.listenersTitle')}</CardTitle>
              <CardDescription>{t('settings.listenersDesc')}</CardDescription>
            </CardHeader>
            <CardContent className="flex flex-col gap-4">
              <Field
                orientation="horizontal"
                data-disabled={loadState !== 'ready' || listenersResp.share_webhook_locked}
                className="items-center justify-between rounded-lg border p-3"
              >
                <div>
                  <FieldLabel htmlFor="share-wh" className="flex-wrap">
                    {t('settings.shareWebhook')}
                    {listenersResp.share_webhook_source && (
                      <Badge variant="outline">{t(`settings.source_${listenersResp.share_webhook_source}`)}</Badge>
                    )}
                  </FieldLabel>
                  <FieldDescription id="share-wh-desc">
                    {listenersResp.share_webhook_locked
                      ? t('settings.shareWebhookLocked')
                      : t('settings.shareWebhookDesc')}
                  </FieldDescription>
                </div>
                <Switch
                  id="share-wh"
                  aria-describedby="share-wh-desc"
                  disabled={loadState !== 'ready' || listenersResp.share_webhook_locked}
                  checked={listenersResp.share_webhook_on_admin}
                  onCheckedChange={(v) => void togglePrimaryShare(v)}
                />
              </Field>

              <form onSubmit={addListener} className="flex flex-wrap items-end gap-2">
                <Field className="min-w-52 flex-1">
                  <FieldLabel htmlFor="new-port">{t('settings.addPortLabel')}</FieldLabel>
                  <Input
                    id="new-port"
                    value={newPort}
                    onChange={(e) => setNewPort(e.target.value)}
                    placeholder="0.0.0.0:8081"
                  />
                </Field>
                <Button type="submit">
                  <PlusIcon data-icon="inline-start" />
                  {t('settings.addPortBtn')}
                </Button>
              </form>

              <Table>
                <TableHeader>
                  <TableRow>
                    <TableHead>{t('settings.colAddr')}</TableHead>
                    <TableHead>{t('settings.colRole')}</TableHead>
                    <TableHead>{t('settings.colSource')}</TableHead>
                    <TableHead>{t('common.status')}</TableHead>
                    <TableHead>{t('common.enabled')}</TableHead>
                    <TableHead className="text-right">{t('common.actions')}</TableHead>
                  </TableRow>
                </TableHeader>
                <TableBody>
                  {listenersResp.listeners.map((l) => (
                    <TableRow key={l.id}>
                      <TableCell className="font-mono text-xs">{l.addr}</TableCell>
                      <TableCell>
                        <Badge variant={l.role === 'primary' ? 'default' : 'outline'}>
                          {l.role === 'primary'
                            ? t(
                                listenersResp.share_webhook_on_admin
                                  ? 'settings.rolePrimary'
                                  : 'settings.roleAdminOnly',
                              )
                            : t('settings.roleWebhookOnly')}
                        </Badge>
                      </TableCell>
                      <TableCell className="text-xs text-muted-foreground">
                        {t(l.source === 'managed' ? 'settings.source_database' : 'settings.source_config')}
                      </TableCell>
                      <TableCell>
                        <Badge variant={l.listening ? 'success' : l.error ? 'destructive' : 'outline'}>
                          {l.listening ? t('onebot.online') : l.error || t('common.disabled')}
                        </Badge>
                      </TableCell>
                      <TableCell>
                        <Switch
                          checked={l.enabled}
                          disabled={l.source !== 'managed'}
                          onCheckedChange={(v) => void toggleListener(l.id, v)}
                          aria-label={l.addr}
                        />
                      </TableCell>
                      <TableCell className="text-right">
                        <Button
                          variant="ghost"
                          size="icon-sm"
                          disabled={l.source !== 'managed'}
                          aria-label={t('common.delete')}
                          onClick={() => void removeListener(l.id)}
                        >
                          <Trash2Icon />
                        </Button>
                      </TableCell>
                    </TableRow>
                  ))}
                </TableBody>
              </Table>
            </CardContent>
          </Card>
        </TabsContent>

        <TabsContent value="wallpaper">
          <Card>
            <CardHeader>
              <CardTitle className="text-base">{t('settings.wallpaperCardTitle')}</CardTitle>
              <CardDescription>{t('settings.wallpaperCardDesc')}</CardDescription>
            </CardHeader>
            <CardContent>
              <WallpaperSettingsPanel embedded />
            </CardContent>
          </Card>
        </TabsContent>
      </Tabs>

      {/* OAuth Provider Create / Edit Sheet */}
      <Sheet open={oauthOpen} onOpenChange={setOAuthOpen}>
        <SheetContent size="xl" className="flex flex-col">
          <SheetHeader>
            <SheetTitle>
              {editingOAuth ? t('oauth.editProvider') : t('oauth.addProvider')}
            </SheetTitle>
            <SheetDescription>{t('oauth.settingsDesc')}</SheetDescription>
          </SheetHeader>
          <form onSubmit={handleSaveOAuth} className="flex min-h-0 flex-1 flex-col">
            <div className="min-h-0 flex-1 overflow-y-auto px-4 py-4">
              <FieldGroup>
                <div className="grid gap-4 sm:grid-cols-2">
                  <Field>
                    <FieldLabel htmlFor="oa-id">Provider ID</FieldLabel>
                    <Input
                      id="oa-id"
                      value={oauthForm.id}
                      onChange={(e) => setOAuthForm((p) => ({ ...p, id: e.target.value }))}
                      placeholder="github"
                      disabled={Boolean(editingOAuth)}
                    />
                  </Field>
                  <Field>
                    <FieldLabel htmlFor="oa-name">{t('onebot.colName')}</FieldLabel>
                    <Input
                      id="oa-name"
                      value={oauthForm.name}
                      onChange={(e) => setOAuthForm((p) => ({ ...p, name: e.target.value }))}
                      placeholder="GitHub"
                      required
                    />
                  </Field>
                </div>

                <div className="grid gap-4 sm:grid-cols-2">
                  <Field>
                    <FieldLabel htmlFor="oa-kind">{t('onebot.channelKind')}</FieldLabel>
                    <Combobox
                      id="oa-kind"
                      searchable={false}
                      value={oauthForm.kind}
                      onValueChange={(v) =>
                        handleOAuthKindChange(v as OAuthProviderConfig['kind'])
                      }
                      options={[
                        { value: 'github', label: 'GitHub' },
                        { value: 'google', label: 'Google' },
                        { value: 'oidc', label: 'OIDC / SSO' },
                        { value: 'custom', label: 'Custom OAuth2' },
                      ]}
                    />
                  </Field>
                  <Field>
                    <FieldLabel htmlFor="oa-role">{t('members.colRole')}</FieldLabel>
                    <Combobox
                      id="oa-role"
                      searchable={false}
                      value={oauthForm.default_role}
                      onValueChange={(v) =>
                        setOAuthForm((p) => ({ ...p, default_role: v as 'user' | 'admin' }))
                      }
                      options={[
                        { value: 'user', label: t('role.user') },
                        { value: 'admin', label: t('role.admin') },
                      ]}
                    />
                  </Field>
                </div>

                <div className="grid gap-4 sm:grid-cols-2">
                  <Field>
                    <FieldLabel htmlFor="oa-cid">Client ID</FieldLabel>
                    <Input
                      id="oa-cid"
                      value={oauthForm.client_id}
                      onChange={(e) => setOAuthForm((p) => ({ ...p, client_id: e.target.value }))}
                      required
                    />
                  </Field>
                  <Field>
                    <FieldLabel htmlFor="oa-csec">Client Secret</FieldLabel>
                    <Input
                      id="oa-csec"
                      type="password"
                      value={oauthForm.client_secret}
                      onChange={(e) =>
                        setOAuthForm((p) => ({ ...p, client_secret: e.target.value }))
                      }
                      placeholder={editingOAuth ? t('onebot.keepEmptyHint') : ''}
                    />
                  </Field>
                </div>

                {oauthForm.kind === 'oidc' && (
                  <Field>
                    <FieldLabel htmlFor="oa-issuer">Issuer URL</FieldLabel>
                    <div className="flex gap-2">
                      <Input
                        id="oa-issuer"
                        value={oauthForm.issuer_url}
                        onChange={(e) =>
                          setOAuthForm((p) => ({ ...p, issuer_url: e.target.value }))
                        }
                        placeholder="https://auth.example.com"
                        className="flex-1"
                      />
                      <Button
                        type="button"
                        variant="outline"
                        disabled={discovering}
                        onClick={() => void handleDiscoverOIDC()}
                      >
                        {discovering ? (
                          <Spinner data-icon="inline-start" />
                        ) : (
                          <SparklesIcon data-icon="inline-start" />
                        )}
                        {t('oauth.discoverBtn')}
                      </Button>
                    </div>
                  </Field>
                )}

                {(oauthForm.kind === 'oidc' || oauthForm.kind === 'custom') && (
                  <>
                    <Field>
                      <FieldLabel htmlFor="oa-auth-url">Authorization URL</FieldLabel>
                      <Input
                        id="oa-auth-url"
                        value={oauthForm.auth_url}
                        onChange={(e) =>
                          setOAuthForm((p) => ({ ...p, auth_url: e.target.value }))
                        }
                      />
                    </Field>
                    <div className="grid gap-4 sm:grid-cols-2">
                      <Field>
                        <FieldLabel htmlFor="oa-token-url">Token URL</FieldLabel>
                        <Input
                          id="oa-token-url"
                          value={oauthForm.token_url}
                          onChange={(e) =>
                            setOAuthForm((p) => ({ ...p, token_url: e.target.value }))
                          }
                        />
                      </Field>
                      <Field>
                        <FieldLabel htmlFor="oa-userinfo-url">UserInfo URL</FieldLabel>
                        <Input
                          id="oa-userinfo-url"
                          value={oauthForm.userinfo_url}
                          onChange={(e) =>
                            setOAuthForm((p) => ({ ...p, userinfo_url: e.target.value }))
                          }
                        />
                      </Field>
                    </div>
                  </>
                )}

                <Field>
                  <FieldLabel htmlFor="oa-redirect">{t('oauth.redirectOverride')}</FieldLabel>
                  <Input
                    id="oa-redirect"
                    value={oauthForm.redirect_url}
                    onChange={(e) =>
                      setOAuthForm((p) => ({ ...p, redirect_url: e.target.value }))
                    }
                    placeholder={`${origin}/api/auth/oauth/${oauthForm.id || '<id>'}/callback`}
                  />
                </Field>

                <Field>
                  <FieldLabel htmlFor="oa-scopes">Scopes</FieldLabel>
                  <Input
                    id="oa-scopes"
                    value={oauthForm.scopesText}
                    onChange={(e) =>
                      setOAuthForm((p) => ({ ...p, scopesText: e.target.value }))
                    }
                  />
                </Field>

                <div className="grid gap-4 sm:grid-cols-2">
                  <Field>
                    <FieldLabel htmlFor="oa-uclaim">{t('oauth.usernameClaim')}</FieldLabel>
                    <Input
                      id="oa-uclaim"
                      value={oauthForm.username_claim}
                      onChange={(e) =>
                        setOAuthForm((p) => ({ ...p, username_claim: e.target.value }))
                      }
                      placeholder="preferred_username"
                    />
                  </Field>
                  <Field>
                    <FieldLabel htmlFor="oa-eclaim">{t('oauth.emailClaim')}</FieldLabel>
                    <Input
                      id="oa-eclaim"
                      value={oauthForm.email_claim}
                      onChange={(e) =>
                        setOAuthForm((p) => ({ ...p, email_claim: e.target.value }))
                      }
                      placeholder="email"
                    />
                  </Field>
                </div>

                <div className="grid gap-3 sm:grid-cols-3">
                  <Field
                    orientation="horizontal"
                    className="items-center justify-between rounded-lg border p-3"
                  >
                    <FieldLabel htmlFor="oa-en">{t('common.enabled')}</FieldLabel>
                    <Switch
                      id="oa-en"
                      checked={oauthForm.enabled}
                      onCheckedChange={(v) => setOAuthForm((p) => ({ ...p, enabled: v }))}
                    />
                  </Field>
                  <Field
                    orientation="horizontal"
                    className="items-center justify-between rounded-lg border p-3"
                  >
                    <FieldLabel htmlFor="oa-signup">{t('oauth.allowSignup')}</FieldLabel>
                    <Switch
                      id="oa-signup"
                      checked={oauthForm.allow_signup}
                      onCheckedChange={(v) => setOAuthForm((p) => ({ ...p, allow_signup: v }))}
                    />
                  </Field>
                  <Field
                    orientation="horizontal"
                    className="items-center justify-between rounded-lg border p-3"
                  >
                    <FieldLabel htmlFor="oa-link">{t('oauth.autoLinkEmail')}</FieldLabel>
                    <Switch
                      id="oa-link"
                      checked={oauthForm.auto_link_by_email}
                      onCheckedChange={(v) =>
                        setOAuthForm((p) => ({ ...p, auto_link_by_email: v }))
                      }
                    />
                  </Field>
                </div>
              </FieldGroup>
            </div>
            <SheetFooter className="flex-row justify-end gap-2 border-t pt-3">
              <Button type="button" variant="outline" onClick={() => setOAuthOpen(false)}>
                {t('common.cancel')}
              </Button>
              <Button type="submit" disabled={savingOAuth}>
                {savingOAuth && <Spinner data-icon="inline-start" />}
                {t('common.save')}
              </Button>
            </SheetFooter>
          </form>
        </SheetContent>
      </Sheet>

      <AlertDialog
        open={Boolean(deleteOAuthTarget)}
        onOpenChange={(o) => !o && setDeleteOAuthTarget(null)}
      >
        <AlertDialogContent>
          <AlertDialogHeader>
            <AlertDialogTitle>
              {t('oauth.deleteTitle', { name: deleteOAuthTarget?.name ?? '' })}
            </AlertDialogTitle>
            <AlertDialogDescription>{t('oauth.deleteDesc')}</AlertDialogDescription>
          </AlertDialogHeader>
          <AlertDialogFooter>
            <AlertDialogCancel>{t('common.cancel')}</AlertDialogCancel>
            <AlertDialogAction onClick={() => void confirmDeleteOAuth()}>
              {t('common.confirmDelete')}
            </AlertDialogAction>
          </AlertDialogFooter>
        </AlertDialogContent>
      </AlertDialog>

      <AlertDialog
        open={Boolean(deleteFontTarget)}
        onOpenChange={(o) => !o && setDeleteFontTarget(null)}
      >
        <AlertDialogContent>
          <AlertDialogHeader>
            <AlertDialogTitle>
              {t('settings.fontDeleteTitle', { name: deleteFontTarget?.name ?? '' })}
            </AlertDialogTitle>
            <AlertDialogDescription>{t('settings.fontDeleteDesc')}</AlertDialogDescription>
          </AlertDialogHeader>
          <AlertDialogFooter>
            <AlertDialogCancel>{t('common.cancel')}</AlertDialogCancel>
            <AlertDialogAction onClick={() => void handleConfirmDeleteFont()}>
              {t('common.confirmDelete')}
            </AlertDialogAction>
          </AlertDialogFooter>
        </AlertDialogContent>
      </AlertDialog>
    </div>
  )
}
