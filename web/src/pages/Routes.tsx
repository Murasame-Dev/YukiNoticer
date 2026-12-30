import { useCallback, useEffect, useMemo, useState } from 'react'
import { useSearchParams } from 'react-router-dom'
import {
  ArrowRightIcon,
  CopyIcon,
  EyeIcon,
  PencilIcon,
  PlusIcon,
  RefreshCwIcon,
  SearchIcon,
  SendIcon,
  Trash2Icon,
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
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card'
import { Combobox } from '@/components/ui/combobox'
import { Empty, EmptyContent, EmptyDescription, EmptyHeader, EmptyTitle } from '@/components/ui/empty'
import { Field, FieldDescription, FieldGroup, FieldLabel } from '@/components/ui/field'
import { Input } from '@/components/ui/input'
import { InputGroup, InputGroupAddon, InputGroupInput } from '@/components/ui/input-group'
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
import { Textarea } from '@/components/ui/textarea'
import { DetailSections } from '@/components/common/DetailSections'
import { HighlightedCodeBlock } from '@/components/common/HighlightedCodeBlock'
import { PageHeader } from '@/components/common/PageHeader'
import { PlatformIcon } from '@/components/common/PlatformIcon'
import { API_ENDPOINTS } from '@/config'
import { useAppSettings } from '@/context/app-settings'
import { useI18n } from '@/i18n'
import { apiFetch } from '@/lib/api'
import { copyText } from '@/lib/clipboard'
import { formatDateTime } from '@/lib/format'
import { getPlatformMeta } from '@/lib/platforms'
import { useTransitionNavigate } from '@/lib/view-transition'
import type { MessageTemplate, NotificationChannel, OneBotConnection, WebhookRoute } from '@/types'

interface RouteForm {
  code: string
  name: string
  path: string
  token: string
  verify_token: 'join' | 'header'
  usersText: string
  groupsText: string
  domainsText: string
  dmview: boolean
  ratelimit: string
  allowedTemplatesText: string
  force_template: boolean
  send_as_image: boolean
  image_style: string
  workspace_id: string
  description: string
  hmac_secret: string
  onebot_conn_ids: string
  extra_channel_ids: string
}

const DEFAULT_FORM: RouteForm = {
  code: '',
  name: '',
  path: '',
  token: '',
  verify_token: 'join',
  usersText: '',
  groupsText: '',
  domainsText: '',
  dmview: true,
  ratelimit: '',
  allowedTemplatesText: '',
  force_template: false,
  send_as_image: false,
  image_style: 'mac-light',
  workspace_id: 'default',
  description: '',
  hmac_secret: '',
  onebot_conn_ids: '',
  extra_channel_ids: '',
}

const splitList = (raw: string) =>
  raw
    .split(/[\n,，]+/)
    .map((s) => s.trim())
    .filter(Boolean)

export function RoutesPage() {
  const { workspaces, refreshWorkspaces } = useAppSettings()
  const { locale, t } = useI18n()
  const transitionNavigate = useTransitionNavigate()
  const [searchParams, setSearchParams] = useSearchParams()
  const workspaceFromUrl = searchParams.get('workspace') || 'all'

  const [routes, setRoutes] = useState<WebhookRoute[]>([])
  const [templates, setTemplates] = useState<MessageTemplate[]>([])
  const [connections, setConnections] = useState<OneBotConnection[]>([])
  const [channels, setChannels] = useState<NotificationChannel[]>([])
  const [search, setSearch] = useState('')
  const [workspaceFilter, setWorkspaceFilter] = useState(workspaceFromUrl)
  const [togglingCode, setTogglingCode] = useState<string | null>(null)

  const [detailTarget, setDetailTarget] = useState<WebhookRoute | null>(null)
  const [editOpen, setEditOpen] = useState(false)
  const [editing, setEditing] = useState<WebhookRoute | null>(null)
  const [form, setForm] = useState<RouteForm>(DEFAULT_FORM)
  const [saving, setSaving] = useState(false)

  const [testTarget, setTestTarget] = useState<WebhookRoute | null>(null)
  const [testPayload, setTestPayload] = useState('{\n  "title": "Test Alert",\n  "message": "Hello from YukiNoticer"\n}')
  const [testTemplate, setTestTemplate] = useState('')
  const [testing, setTesting] = useState(false)
  const [testResult, setTestResult] = useState<Record<string, unknown> | null>(null)

  const [deleteTarget, setDeleteTarget] = useState<WebhookRoute | null>(null)

  useEffect(() => {
    setWorkspaceFilter(workspaceFromUrl)
  }, [workspaceFromUrl])

  const load = useCallback(async () => {
    try {
      const [rList, tList, cList, chList] = await Promise.all([
        apiFetch<WebhookRoute[]>(API_ENDPOINTS.routes),
        apiFetch<MessageTemplate[]>(API_ENDPOINTS.templates, { skipLoadingBar: true }),
        apiFetch<OneBotConnection[]>(API_ENDPOINTS.onebot, { skipLoadingBar: true }),
        apiFetch<NotificationChannel[]>(API_ENDPOINTS.channels, { skipLoadingBar: true }),
      ])
      setRoutes(rList)
      setTemplates(tList)
      setConnections(cList)
      setChannels(chList)
    } catch (err) {
      toast.error(err instanceof Error ? err.message : t('common.loadFailed'))
    }
  }, [t])

  useEffect(() => {
    void load()
  }, [load])

  const workspaceMap = useMemo(
    () => new Map(workspaces.map((ws) => [ws.id, ws.name])),
    [workspaces],
  )

  const channelMap = useMemo(
    () => new Map(channels.map((ch) => [ch.id, ch])),
    [channels],
  )

  const selectedChannelIds = useMemo(
    () => new Set(splitList(form.extra_channel_ids)),
    [form.extra_channel_ids],
  )

  const toggleExtraChannel = (id: string) => {
    const cur = splitList(form.extra_channel_ids)
    const next = cur.includes(id) ? cur.filter((x) => x !== id) : [...cur, id]
    setForm((p) => ({ ...p, extra_channel_ids: next.join(', ') }))
  }

  const filtered = useMemo(() => {
    const q = search.trim().toLowerCase()
    return routes.filter((r) => {
      const ws = r.workspace_id || 'default'
      if (workspaceFilter !== 'all' && ws !== workspaceFilter) return false
      if (q) {
        const hay = `${r.code} ${r.name ?? ''} ${r.path} ${r.description}`.toLowerCase()
        if (!hay.includes(q)) return false
      }
      return true
    })
  }, [routes, search, workspaceFilter])

  const workspaceConnections = useMemo(
    () =>
      workspaceFilter === 'all'
        ? []
        : connections.filter((c) => (c.workspace_id || 'default') === workspaceFilter),
    [connections, workspaceFilter],
  )

  const workspaceChannels = useMemo(
    () =>
      workspaceFilter === 'all'
        ? []
        : channels.filter((ch) => (ch.workspace_id || 'default') === workspaceFilter),
    [channels, workspaceFilter],
  )

  const buildURL = (r: WebhookRoute) => {
    const origin = typeof window !== 'undefined' ? window.location.origin : ''
    return r.verify_token === 'join'
      ? `${origin}/webhook/${r.path}?token=${r.token}`
      : `${origin}/webhook/${r.path}`
  }

  const openCreate = () => {
    setEditing(null)
    setForm({
      ...DEFAULT_FORM,
      workspace_id: workspaceFilter !== 'all' ? workspaceFilter : workspaces[0]?.id || 'default',
    })
    setEditOpen(true)
  }

  const openEdit = (r: WebhookRoute) => {
    setEditing(r)
    setForm({
      code: r.code,
      name: r.name || '',
      path: r.path,
      token: r.token,
      verify_token: r.verify_token || 'join',
      usersText: (r.users || []).join(', '),
      groupsText: (r.groups || []).join(', '),
      domainsText: (r.domains || []).join(', '),
      dmview: r.dmview,
      ratelimit: r.ratelimit || '',
      allowedTemplatesText: (r.allowed_templates || []).join(', '),
      force_template: r.force_template,
      send_as_image: r.send_as_image,
      image_style: r.image_style || 'mac-light',
      workspace_id: r.workspace_id || 'default',
      description: r.description || '',
      hmac_secret: '',
      onebot_conn_ids: (r.onebot_conn_ids || []).join(', '),
      extra_channel_ids: (r.extra_channel_ids || []).join(', '),
    })
    setEditOpen(true)
  }

  const handleSave = async (e: React.FormEvent) => {
    e.preventDefault()
    setSaving(true)
    try {
      const payload = {
        code: form.code.trim(),
        name: form.name.trim() || null,
        path: form.path.trim(),
        token: form.token.trim(),
        verify_token: form.verify_token,
        users: splitList(form.usersText),
        groups: splitList(form.groupsText),
        domains: splitList(form.domainsText),
        dmview: form.dmview,
        ratelimit: form.ratelimit.trim() || null,
        clear_ratelimit: !form.ratelimit.trim(),
        allowed_templates: splitList(form.allowedTemplatesText),
        force_template: form.force_template,
        send_as_image: form.send_as_image,
        image_style: form.image_style,
        workspace_id: form.workspace_id || 'default',
        description: form.description.trim(),
        hmac_secret: form.hmac_secret.trim(),
        onebot_conn_ids: splitList(form.onebot_conn_ids),
        extra_channel_ids: splitList(form.extra_channel_ids),
      }
      if (editing) {
        await apiFetch(`${API_ENDPOINTS.routes}/${encodeURIComponent(editing.code)}`, {
          method: 'PATCH',
          body: JSON.stringify(payload),
        })
        toast.success(t('routes.updatedToast', { code: payload.code }))
      } else {
        await apiFetch(API_ENDPOINTS.routes, {
          method: 'POST',
          body: JSON.stringify(payload),
        })
        toast.success(t('routes.createdToast', { code: payload.code }))
      }
      setEditOpen(false)
      await Promise.all([load(), refreshWorkspaces()])
    } catch (err) {
      toast.error(err instanceof Error ? err.message : t('common.saveFailed'))
    } finally {
      setSaving(false)
    }
  }

  const handleToggleEnabled = async (r: WebhookRoute) => {
    setTogglingCode(r.code)
    try {
      await apiFetch(`${API_ENDPOINTS.routes}/${encodeURIComponent(r.code)}`, {
        method: 'PATCH',
        body: JSON.stringify({ enabled: !r.enabled }),
      })
      setRoutes((prev) =>
        prev.map((item) => (item.code === r.code ? { ...item, enabled: !r.enabled } : item)),
      )
      toast.success(
        t('routes.toggledToast', {
          code: r.code,
          state: !r.enabled ? t('common.enabled') : t('common.disabled'),
        }),
      )
    } catch (err) {
      toast.error(err instanceof Error ? err.message : t('common.saveFailed'))
    } finally {
      setTogglingCode(null)
    }
  }

  const confirmDelete = async () => {
    if (!deleteTarget) return
    try {
      await apiFetch(`${API_ENDPOINTS.routes}/${encodeURIComponent(deleteTarget.code)}`, {
        method: 'DELETE',
      })
      toast.success(t('routes.deletedToast', { code: deleteTarget.code }))
      setDeleteTarget(null)
      await Promise.all([load(), refreshWorkspaces()])
    } catch (err) {
      toast.error(err instanceof Error ? err.message : t('common.deleteFailed'))
    }
  }

  const handleRunTest = async (e: React.FormEvent) => {
    e.preventDefault()
    if (!testTarget) return
    setTesting(true)
    setTestResult(null)
    try {
      const parsed = JSON.parse(testPayload)
      const res = await apiFetch<Record<string, unknown>>(
        `${API_ENDPOINTS.routes}/${encodeURIComponent(testTarget.code)}/test`,
        {
          method: 'POST',
          body: JSON.stringify({ payload: parsed, template: testTemplate }),
        },
      )
      setTestResult(res)
      void load()
    } catch (err) {
      toast.error(err instanceof Error ? err.message : t('routes.testFailed'))
    } finally {
      setTesting(false)
    }
  }

  return (
    <div className="flex flex-col gap-6">
      <PageHeader
        title={t('nav.routes')}
        actions={
          <>
            <Button variant="outline" size="sm" onClick={() => void load()}>
              <RefreshCwIcon data-icon="inline-start" />
              {t('common.refresh')}
            </Button>
            <Button onClick={openCreate}>
              <PlusIcon data-icon="inline-start" />
              {t('routes.newRoute')}
            </Button>
          </>
        }
      />

      <Card>
        <CardHeader className="flex flex-col gap-3">
          <CardTitle className="text-base tabular-nums">
            {t('routes.listTitle', { count: filtered.length })}
          </CardTitle>
          <div className="flex flex-wrap items-center gap-2">
            <InputGroup className="w-full sm:w-64">
              <InputGroupAddon align="inline-start">
                <SearchIcon />
              </InputGroupAddon>
              <InputGroupInput
                placeholder={t('routes.searchPlaceholder')}
                value={search}
                onChange={(e) => setSearch(e.target.value)}
              />
            </InputGroup>
            <Combobox
              value={workspaceFilter}
              onValueChange={(v) => {
                setWorkspaceFilter(v)
                if (v === 'all') setSearchParams({})
                else setSearchParams({ workspace: v })
              }}
              className="w-44"
              options={[
                { value: 'all', label: t('routes.allWorkspaces') },
                ...workspaces.map((ws) => ({ value: ws.id, label: ws.name })),
              ]}
            />
          </div>
        </CardHeader>

        <CardContent>
          {filtered.length === 0 ? (
            <Empty>
              <EmptyHeader>
                <EmptyTitle>{t('routes.emptyTitle')}</EmptyTitle>
                <EmptyDescription>{t('routes.emptyDesc')}</EmptyDescription>
              </EmptyHeader>
              <EmptyContent>
                <Button size="sm" onClick={openCreate}>
                  <PlusIcon data-icon="inline-start" />
                  {t('routes.newRoute')}
                </Button>
              </EmptyContent>
            </Empty>
          ) : (
            <div className="overflow-x-auto">
              <Table>
                <TableHeader>
                  <TableRow>
                    <TableHead>{t('routes.colCode')}</TableHead>
                    <TableHead>{t('routes.colVerify')}</TableHead>
                    <TableHead>{t('routes.colTargets')}</TableHead>
                    <TableHead>{t('routes.colWorkspace')}</TableHead>
                    <TableHead className="text-right">{t('routes.colCalls')}</TableHead>
                    <TableHead>{t('common.enabled')}</TableHead>
                    <TableHead className="text-right">{t('common.actions')}</TableHead>
                  </TableRow>
                </TableHeader>
                <TableBody>
                  {filtered.map((r) => (
                    <TableRow key={r.code}>
                      <TableCell>
                        <div className="flex min-w-0 flex-col gap-0.5">
                          <span className="truncate font-medium">{r.name || r.code}</span>
                          <span className="truncate font-mono text-xs text-muted-foreground">
                            {r.code} · /webhook/{r.path}
                          </span>
                        </div>
                      </TableCell>
                      <TableCell>
                        <Badge variant="outline">
                          {r.verify_token === 'header'
                            ? t('routes.verifyHeader')
                            : t('routes.verifyJoin')}
                        </Badge>
                      </TableCell>
                      <TableCell className="text-xs text-muted-foreground tabular-nums">
                        <div className="flex flex-wrap items-center gap-1.5">
                          <span>U:{r.users.length} / G:{r.groups.length}</span>
                          {r.extra_channel_ids?.length > 0 && (
                            <span className="inline-flex items-center gap-1">
                              {(r.extra_channel_ids || []).slice(0, 4).map((cid) => {
                                const ch = channelMap.get(cid)
                                return ch ? (
                                  <PlatformIcon
                                    key={cid}
                                    platform={ch.kind}
                                    alt={ch.name}
                                    className="size-3.5"
                                  />
                                ) : null
                              })}
                              <span>C:{r.extra_channel_ids.length}</span>
                            </span>
                          )}
                        </div>
                      </TableCell>
                      <TableCell className="text-sm">
                        {workspaceMap.get(r.workspace_id || 'default') || r.workspace_id || 'default'}
                      </TableCell>
                      <TableCell className="text-right font-mono text-xs tabular-nums">
                        <span>{r.total_calls}</span>
                        {r.failed_calls > 0 && (
                          <span className="ml-1 text-destructive">({r.failed_calls})</span>
                        )}
                      </TableCell>
                      <TableCell>
                        <Switch
                          checked={r.enabled}
                          loading={togglingCode === r.code}
                          onCheckedChange={() => void handleToggleEnabled(r)}
                          aria-label={r.code}
                        />
                      </TableCell>
                      <TableCell className="text-right">
                        <div className="flex items-center justify-end gap-1">
                          <Button
                            variant="ghost"
                            size="icon-sm"
                            aria-label={t('routes.copyUrl')}
                            onClick={async () => {
                              await copyText(buildURL(r))
                              toast.success(t('routes.copiedUrl'))
                            }}
                          >
                            <CopyIcon />
                          </Button>
                          <Button
                            variant="ghost"
                            size="icon-sm"
                            aria-label={t('routes.testAria')}
                            onClick={() => {
                              setTestTarget(r)
                              setTestTemplate('')
                              setTestResult(null)
                            }}
                          >
                            <SendIcon />
                          </Button>
                          <Button
                            variant="ghost"
                            size="icon-sm"
                            aria-label={t('common.viewDetails')}
                            onClick={() => setDetailTarget(r)}
                          >
                            <EyeIcon />
                          </Button>
                          <Button
                            variant="ghost"
                            size="icon-sm"
                            aria-label={t('common.edit')}
                            onClick={() => openEdit(r)}
                          >
                            <PencilIcon />
                          </Button>
                          <Button
                            variant="ghost"
                            size="icon-sm"
                            aria-label={t('common.delete')}
                            onClick={() => setDeleteTarget(r)}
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
        </CardContent>
      </Card>

      {workspaceFilter !== 'all' && (
        <Card>
          <CardHeader className="flex flex-row flex-wrap items-center justify-between gap-2">
            <CardTitle className="text-base tabular-nums">
              {t('routes.wsChannelsTitle', {
                count: workspaceConnections.length + workspaceChannels.length,
              })}
            </CardTitle>
            <Button
              variant="outline"
              size="sm"
              onClick={() =>
                transitionNavigate(`/channels?workspace=${encodeURIComponent(workspaceFilter)}`)
              }
            >
              {t('routes.wsManageChannels')}
              <ArrowRightIcon data-icon="inline-end" />
            </Button>
          </CardHeader>
          <CardContent className="overflow-x-auto">
            {workspaceConnections.length + workspaceChannels.length === 0 ? (
              <Empty>
                <EmptyHeader>
                  <EmptyTitle>{t('routes.wsChannelsEmpty')}</EmptyTitle>
                </EmptyHeader>
                <EmptyContent>
                  <Button
                    variant="outline"
                    size="sm"
                    onClick={() =>
                      transitionNavigate(`/channels?workspace=${encodeURIComponent(workspaceFilter)}`)
                    }
                  >
                    {t('routes.wsManageChannels')}
                    <ArrowRightIcon data-icon="inline-end" />
                  </Button>
                </EmptyContent>
              </Empty>
            ) : (
              <Table>
                <TableHeader>
                  <TableRow>
                    <TableHead>{t('channels.colChannel')}</TableHead>
                    <TableHead>{t('channels.colPlatform')}</TableHead>
                    <TableHead>{t('common.status')}</TableHead>
                    <TableHead>{t('channels.colTarget')}</TableHead>
                  </TableRow>
                </TableHeader>
                <TableBody>
                  {workspaceConnections.map((c) => {
                    const modeText =
                      c.mode === 'ws_server'
                        ? t('onebot.modeWsServer')
                        : c.mode === 'ws_client'
                          ? t('onebot.modeWsClient')
                          : t('onebot.modeHttpPost')
                    return (
                      <TableRow
                        key={`ob-${c.id}`}
                        className="cursor-pointer"
                        onClick={() =>
                          transitionNavigate(
                            `/channels?workspace=${encodeURIComponent(workspaceFilter)}#onebot`,
                          )
                        }
                      >
                        <TableCell>
                          <div className="flex items-center gap-2">
                            <span className="font-medium">{c.name}</span>
                            {c.is_default && (
                              <Badge variant="secondary">{t('onebot.default')}</Badge>
                            )}
                          </div>
                          <span className="font-mono text-xs text-muted-foreground">{c.id}</span>
                        </TableCell>
                        <TableCell>
                          <div className="flex items-center gap-2">
                            <PlatformIcon platform="onebot" className="size-4" />
                            <span className="text-xs">{modeText}</span>
                          </div>
                        </TableCell>
                        <TableCell>
                          <Badge
                            variant={
                              !c.enabled ? 'outline' : c.connected ? 'success' : 'warning'
                            }
                          >
                            {!c.enabled
                              ? t('common.disabled')
                              : c.connected
                                ? t('onebot.online')
                                : t('onebot.offline')}
                          </Badge>
                        </TableCell>
                        <TableCell className="max-w-72 truncate font-mono text-xs">
                          {c.endpoint || c.callback_path || '—'}
                        </TableCell>
                      </TableRow>
                    )
                  })}
                  {workspaceChannels.map((ch) => {
                    const meta = getPlatformMeta(ch.kind)
                    return (
                      <TableRow
                        key={`ch-${ch.id}`}
                        className="cursor-pointer"
                        onClick={() =>
                          transitionNavigate(
                            `/channels?workspace=${encodeURIComponent(workspaceFilter)}#${ch.kind}`,
                          )
                        }
                      >
                        <TableCell>
                          <div className="flex items-center gap-2">
                            <span className="font-medium">{ch.name}</span>
                          </div>
                          <span className="font-mono text-xs text-muted-foreground">{ch.id}</span>
                        </TableCell>
                        <TableCell>
                          <div className="flex items-center gap-2">
                            <PlatformIcon platform={ch.kind} className="size-4" />
                            <span className="text-xs">{t(meta.labelKey)}</span>
                          </div>
                        </TableCell>
                        <TableCell>
                          <Badge variant={ch.enabled ? 'success' : 'outline'}>
                            {ch.enabled ? t('common.enabled') : t('common.disabled')}
                          </Badge>
                        </TableCell>
                        <TableCell className="max-w-72 truncate font-mono text-xs">
                          {ch.webhook_url || '—'}
                        </TableCell>
                      </TableRow>
                    )
                  })}
                </TableBody>
              </Table>
            )}
          </CardContent>
        </Card>
      )}

      {/* Detail Sheet */}
      <Sheet open={Boolean(detailTarget)} onOpenChange={(o) => !o && setDetailTarget(null)}>
        <SheetContent size="xl" className="flex flex-col">
          <SheetHeader>
            <SheetTitle>{detailTarget?.name || detailTarget?.code}</SheetTitle>
            <SheetDescription>{detailTarget?.description || detailTarget?.code}</SheetDescription>
          </SheetHeader>
          <div className="flex min-h-0 flex-1 flex-col gap-4 overflow-y-auto px-4 py-2">
            {detailTarget && (
              <>
                <HighlightedCodeBlock
                  title="Webhook URL"
                  language="bash"
                  code={buildURL(detailTarget)}
                  size="sm"
                  wrap
                />
                <DetailSections
                  sections={[
                    {
                      id: 'basic',
                      title: t('routes.detailBasic'),
                      kind: 'kv_grid',
                      data: {
                        Code: detailTarget.code,
                        Workspace:
                          workspaceMap.get(detailTarget.workspace_id || 'default') ||
                          detailTarget.workspace_id ||
                          'default',
                        Path: `/webhook/${detailTarget.path}`,
                        Token: detailTarget.token,
                        Verify: detailTarget.verify_token,
                        DMView: detailTarget.dmview ? 'true' : 'false',
                        RateLimit: detailTarget.ratelimit || '—',
                        ForceTemplate: detailTarget.force_template ? 'true' : 'false',
                        SendAsImage: detailTarget.send_as_image
                          ? `true (${detailTarget.image_style})`
                          : 'false',
                        Users: detailTarget.users.join(', ') || '—',
                        Groups: detailTarget.groups.join(', ') || '—',
                        ExternalChannels:
                          (detailTarget.extra_channel_ids || [])
                            .map((cid) => {
                              const ch = channelMap.get(cid)
                              return ch ? `${ch.name} (${ch.kind})` : cid
                            })
                            .join(', ') || '—',
                        Domains: detailTarget.domains.join(', ') || '—',
                        UpdatedAt: formatDateTime(detailTarget.updated_at, locale),
                      },
                    },
                  ]}
                />
              </>
            )}
          </div>
          <SheetFooter className="flex-row justify-end gap-2 border-t pt-3">
            <Button variant="outline" onClick={() => setDetailTarget(null)}>
              {t('common.close')}
            </Button>
            {detailTarget && (
              <Button
                onClick={() => {
                  const target = detailTarget
                  setDetailTarget(null)
                  openEdit(target)
                }}
              >
                {t('common.edit')}
              </Button>
            )}
          </SheetFooter>
        </SheetContent>
      </Sheet>

      {/* Create/Edit Sheet */}
      <Sheet open={editOpen} onOpenChange={setEditOpen}>
        <SheetContent size="xl" className="flex flex-col">
          <SheetHeader>
            <SheetTitle>
              {editing ? t('routes.editTitle') : t('routes.createTitle')}
            </SheetTitle>
            <SheetDescription>{t('routes.formDesc')}</SheetDescription>
          </SheetHeader>
          <form onSubmit={handleSave} className="flex min-h-0 flex-1 flex-col">
            <div className="min-h-0 flex-1 overflow-y-auto px-4 py-4">
              <FieldGroup>
                <div className="grid gap-4 sm:grid-cols-2">
                  <Field>
                    <FieldLabel htmlFor="rt-code">{t('routes.colCode')}</FieldLabel>
                    <Input
                      id="rt-code"
                      value={form.code}
                      onChange={(e) => setForm((p) => ({ ...p, code: e.target.value }))}
                      placeholder="github-ci"
                      required
                    />
                  </Field>
                  <Field>
                    <FieldLabel htmlFor="rt-name">{t('routes.fieldName')}</FieldLabel>
                    <Input
                      id="rt-name"
                      value={form.name}
                      onChange={(e) => setForm((p) => ({ ...p, name: e.target.value }))}
                      placeholder="GitHub Actions"
                    />
                  </Field>
                </div>

                <div className="grid gap-4 sm:grid-cols-2">
                  <Field>
                    <FieldLabel htmlFor="rt-ws">{t('routes.colWorkspace')}</FieldLabel>
                    <Combobox
                      id="rt-ws"
                      value={form.workspace_id}
                      onValueChange={(v) => setForm((p) => ({ ...p, workspace_id: v }))}
                      options={workspaces.map((ws) => ({ value: ws.id, label: ws.name }))}
                    />
                  </Field>
                  <Field>
                    <FieldLabel htmlFor="rt-vt">{t('routes.colVerify')}</FieldLabel>
                    <Combobox
                      id="rt-vt"
                      searchable={false}
                      value={form.verify_token}
                      onValueChange={(v) =>
                        setForm((p) => ({ ...p, verify_token: v as 'join' | 'header' }))
                      }
                      options={[
                        { value: 'join', label: t('routes.verifyJoin') },
                        { value: 'header', label: t('routes.verifyHeader') },
                      ]}
                    />
                  </Field>
                </div>

                <div className="grid gap-4 sm:grid-cols-2">
                  <Field>
                    <FieldLabel htmlFor="rt-path">{t('routes.fieldPath')}</FieldLabel>
                    <Input
                      id="rt-path"
                      value={form.path}
                      onChange={(e) => setForm((p) => ({ ...p, path: e.target.value }))}
                      placeholder={t('routes.autoGenHint')}
                    />
                  </Field>
                  <Field>
                    <FieldLabel htmlFor="rt-token">Token</FieldLabel>
                    <Input
                      id="rt-token"
                      value={form.token}
                      onChange={(e) => setForm((p) => ({ ...p, token: e.target.value }))}
                      placeholder={t('routes.autoGenHint')}
                    />
                  </Field>
                </div>

                <div className="flex flex-col gap-1.5">
                  <div className="grid gap-4 sm:grid-cols-2">
                    <Field>
                      <FieldLabel htmlFor="rt-users">{t('routes.fieldUsers')}</FieldLabel>
                      <Input
                        id="rt-users"
                        value={form.usersText}
                        onChange={(e) => setForm((p) => ({ ...p, usersText: e.target.value }))}
                        placeholder="10001, 10002"
                      />
                    </Field>
                    <Field>
                      <FieldLabel htmlFor="rt-groups">{t('routes.fieldGroups')}</FieldLabel>
                      <Input
                        id="rt-groups"
                        value={form.groupsText}
                        onChange={(e) => setForm((p) => ({ ...p, groupsText: e.target.value }))}
                        placeholder="20001, 20002"
                      />
                    </Field>
                  </div>
                  <p className="text-xs text-muted-foreground">
                    {t('routes.targetsOptionalHint')}
                  </p>
                </div>

                <div className="grid gap-4 sm:grid-cols-2">
                  <Field>
                    <FieldLabel htmlFor="rt-rl">{t('routes.fieldRateLimit')}</FieldLabel>
                    <Input
                      id="rt-rl"
                      value={form.ratelimit}
                      onChange={(e) => setForm((p) => ({ ...p, ratelimit: e.target.value }))}
                      placeholder="10,1"
                    />
                    <FieldDescription>{t('routes.fieldRateLimitDesc')}</FieldDescription>
                  </Field>
                  <Field>
                    <FieldLabel htmlFor="rt-hmac">HMAC-SHA256 Secret</FieldLabel>
                    <Input
                      id="rt-hmac"
                      value={form.hmac_secret}
                      onChange={(e) => setForm((p) => ({ ...p, hmac_secret: e.target.value }))}
                      placeholder={t('routes.optional')}
                    />
                  </Field>
                </div>

                <Field>
                  <FieldLabel htmlFor="rt-domains">{t('routes.fieldDomains')}</FieldLabel>
                  <Input
                    id="rt-domains"
                    value={form.domainsText}
                    onChange={(e) => setForm((p) => ({ ...p, domainsText: e.target.value }))}
                    placeholder="hooks.example.com"
                  />
                </Field>

                <Field
                  orientation="horizontal"
                  className="items-center justify-between rounded-lg border p-3"
                >
                  <div>
                    <FieldLabel htmlFor="rt-dmview">{t('routes.fieldDmview')}</FieldLabel>
                    <FieldDescription>{t('routes.fieldDmviewDesc')}</FieldDescription>
                  </div>
                  <Switch
                    id="rt-dmview"
                    checked={form.dmview}
                    onCheckedChange={(v) => setForm((p) => ({ ...p, dmview: v }))}
                  />
                </Field>

                <Field>
                  <FieldLabel htmlFor="rt-tpls">{t('routes.fieldAllowedTemplates')}</FieldLabel>
                  <Input
                    id="rt-tpls"
                    value={form.allowedTemplatesText}
                    onChange={(e) =>
                      setForm((p) => ({ ...p, allowedTemplatesText: e.target.value }))
                    }
                    placeholder={templates.map((tpl) => tpl.name).join(', ') || 'alert, deploy'}
                  />
                </Field>

                <Field>
                  <FieldLabel htmlFor="rt-conns">{t('routes.fieldOneBotConns')}</FieldLabel>
                  <Input
                    id="rt-conns"
                    value={form.onebot_conn_ids}
                    onChange={(e) => setForm((p) => ({ ...p, onebot_conn_ids: e.target.value }))}
                    placeholder={connections.map((c) => c.id).join(', ') || t('routes.optional')}
                  />
                  <FieldDescription>{t('routes.fieldOneBotConnsDesc')}</FieldDescription>
                </Field>

                <Field>
                  <FieldLabel htmlFor="rt-channels">{t('routes.fieldExtraChannels')}</FieldLabel>
                  <Input
                    id="rt-channels"
                    value={form.extra_channel_ids}
                    onChange={(e) => setForm((p) => ({ ...p, extra_channel_ids: e.target.value }))}
                    placeholder={channels.map((ch) => ch.id).join(', ') || t('routes.optional')}
                  />
                  {channels.length > 0 ? (
                    <div className="flex flex-wrap gap-1.5 pt-1">
                      {[...channels]
                        .sort((a, b) => {
                          const aMatch = (a.workspace_id || 'default') === (form.workspace_id || 'default') ? 0 : 1
                          const bMatch = (b.workspace_id || 'default') === (form.workspace_id || 'default') ? 0 : 1
                          return aMatch - bMatch
                        })
                        .map((ch) => {
                          const active = selectedChannelIds.has(ch.id)
                          const wsName =
                            workspaceMap.get(ch.workspace_id || 'default') ||
                            ch.workspace_id ||
                            'default'
                          return (
                            <Button
                              key={ch.id}
                              type="button"
                              size="sm"
                              title={`${ch.name} · ${wsName}`}
                              variant={active ? 'secondary' : 'outline'}
                              onClick={() => toggleExtraChannel(ch.id)}
                            >
                              <PlatformIcon platform={ch.kind} alt={ch.kind} className="size-3.5" data-icon="inline-start" />
                              {ch.name}
                              <Badge variant={active ? 'default' : 'outline'} className="ml-1">
                                {ch.kind}
                              </Badge>
                            </Button>
                          )
                        })}
                    </div>
                  ) : (
                    <FieldDescription>{t('routes.noChannelsHint')}</FieldDescription>
                  )}
                  <FieldDescription>{t('routes.fieldExtraChannelsDesc')}</FieldDescription>
                </Field>

                <div className="grid gap-3 sm:grid-cols-2">
                  <Field
                    orientation="horizontal"
                    className="items-center justify-between rounded-lg border p-3"
                  >
                    <FieldLabel htmlFor="rt-ft">{t('routes.fieldForceTemplate')}</FieldLabel>
                    <Switch
                      id="rt-ft"
                      checked={form.force_template}
                      onCheckedChange={(v) => setForm((p) => ({ ...p, force_template: v }))}
                    />
                  </Field>
                  <Field
                    orientation="horizontal"
                    className="items-center justify-between rounded-lg border p-3"
                  >
                    <FieldLabel htmlFor="rt-img">{t('routes.fieldSendImage')}</FieldLabel>
                    <Switch
                      id="rt-img"
                      checked={form.send_as_image}
                      onCheckedChange={(v) => setForm((p) => ({ ...p, send_as_image: v }))}
                    />
                  </Field>
                </div>

                {form.send_as_image && (
                  <Field>
                    <FieldLabel htmlFor="rt-style">{t('routes.fieldImageStyle')}</FieldLabel>
                    <Combobox
                      id="rt-style"
                      searchable={false}
                      value={form.image_style}
                      onValueChange={(v) => setForm((p) => ({ ...p, image_style: v }))}
                      options={[
                        { value: 'mac-light', label: 'Mac Light' },
                        { value: 'material-design', label: 'Material Design' },
                        { value: 'shadcn-ui', label: 'shadcn/ui' },
                        { value: 'terminal-dark', label: 'Terminal Dark' },
                      ]}
                    />
                  </Field>
                )}

                <Field>
                  <FieldLabel htmlFor="rt-desc">{t('routes.fieldDescription')}</FieldLabel>
                  <Textarea
                    id="rt-desc"
                    value={form.description}
                    onChange={(e) => setForm((p) => ({ ...p, description: e.target.value }))}
                  />
                </Field>
              </FieldGroup>
            </div>
            <SheetFooter className="flex-row justify-end gap-2 border-t pt-3">
              <Button type="button" variant="outline" onClick={() => setEditOpen(false)}>
                {t('common.cancel')}
              </Button>
              <Button type="submit" disabled={saving}>
                {saving && <Spinner data-icon="inline-start" />}
                {t('common.save')}
              </Button>
            </SheetFooter>
          </form>
        </SheetContent>
      </Sheet>

      {/* Test Route Sheet */}
      <Sheet open={Boolean(testTarget)} onOpenChange={(o) => !o && setTestTarget(null)}>
        <SheetContent size="xl" className="flex flex-col">
          <SheetHeader>
            <SheetTitle>{t('routes.testTitle', { code: testTarget?.code ?? '' })}</SheetTitle>
            <SheetDescription>{t('routes.testDesc')}</SheetDescription>
          </SheetHeader>
          <form onSubmit={handleRunTest} className="flex min-h-0 flex-1 flex-col">
            <div className="flex min-h-0 flex-1 flex-col gap-4 overflow-y-auto px-4 py-4">
              <FieldGroup>
                <Field>
                  <FieldLabel htmlFor="test-tpl">{t('routes.testTemplate')}</FieldLabel>
                  <Combobox
                    id="test-tpl"
                    value={testTemplate}
                    onValueChange={setTestTemplate}
                    options={[
                      { value: '', label: t('routes.testDefaultTpl') },
                      ...templates.map((tpl) => ({ value: tpl.name, label: tpl.name })),
                    ]}
                  />
                </Field>
                <Field>
                  <FieldLabel htmlFor="test-json">JSON Payload</FieldLabel>
                  <Textarea
                    id="test-json"
                    rows={8}
                    className="font-mono text-xs"
                    value={testPayload}
                    onChange={(e) => setTestPayload(e.target.value)}
                  />
                </Field>
              </FieldGroup>
              {testResult && (
                <HighlightedCodeBlock
                  title={t('routes.testResultTitle')}
                  language="json"
                  code={JSON.stringify(testResult, null, 2)}
                  size="sm"
                  wrap
                />
              )}
            </div>
            <SheetFooter className="flex-row justify-end gap-2 border-t pt-3">
              <Button type="button" variant="outline" onClick={() => setTestTarget(null)}>
                {t('common.close')}
              </Button>
              <Button type="submit" disabled={testing}>
                {testing && <Spinner data-icon="inline-start" />}
                <SendIcon data-icon="inline-start" />
                {t('routes.runTest')}
              </Button>
            </SheetFooter>
          </form>
        </SheetContent>
      </Sheet>

      <AlertDialog open={Boolean(deleteTarget)} onOpenChange={(o) => !o && setDeleteTarget(null)}>
        <AlertDialogContent>
          <AlertDialogHeader>
            <AlertDialogTitle>
              {t('routes.deleteTitle', { code: deleteTarget?.code ?? '' })}
            </AlertDialogTitle>
            <AlertDialogDescription>{t('routes.deleteDesc')}</AlertDialogDescription>
          </AlertDialogHeader>
          <AlertDialogFooter>
            <AlertDialogCancel>{t('common.cancel')}</AlertDialogCancel>
            <AlertDialogAction onClick={() => void confirmDelete()}>
              {t('common.confirmDelete')}
            </AlertDialogAction>
          </AlertDialogFooter>
        </AlertDialogContent>
      </AlertDialog>
    </div>
  )
}
