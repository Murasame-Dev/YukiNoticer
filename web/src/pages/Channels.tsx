import { useCallback, useEffect, useMemo, useState } from 'react'
import { useLocation, useNavigate, useSearchParams } from 'react-router-dom'
import {
  ActivityIcon,
  ArrowRightIcon,
  LayersIcon,
  LayoutGridIcon,
  PencilIcon,
  PlusIcon,
  RadioIcon,
  RefreshCwIcon,
  RotateCcwIcon,
  SendIcon,
  Trash2Icon,
  WifiIcon,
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
import {
  Empty,
  EmptyContent,
  EmptyDescription,
  EmptyHeader,
  EmptyTitle,
} from '@/components/ui/empty'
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
import { HighlightedCodeBlock } from '@/components/common/HighlightedCodeBlock'
import { PageHeader } from '@/components/common/PageHeader'
import { PlatformIcon } from '@/components/common/PlatformIcon'
import { StatCard } from '@/components/common/StatCard'
import { API_ENDPOINTS } from '@/config'
import { useAppSettings } from '@/context/app-settings'
import { useAuth } from '@/context/auth'
import { useHashTab } from '@/hooks/use-hash-tab'
import { useI18n } from '@/i18n'
import { apiFetch } from '@/lib/api'
import { formatDateTime } from '@/lib/format'
import {
  CHANNEL_PLATFORMS,
  EXTERNAL_PLATFORM_LIST,
  getPlatformMeta,
  type ExternalChannelKind,
} from '@/lib/platforms'
import type { NotificationChannel, OneBotConnection } from '@/types'

const CHANNEL_TABS = [
  'overview',
  'onebot',
  'feishu',
  'telegram',
  'dingtalk',
  'wecom',
  'discord',
  'bark',
  'generic',
] as const

const TAB_ALIASES = {
  channels: 'overview',
} as const

interface ConnForm {
  name: string
  mode: 'ws_server' | 'ws_client' | 'http_post'
  enabled: boolean
  endpoint: string
  access_token: string
  secret: string
  self_id: string
  reconnect_interval: number
  is_default: boolean
  workspace_id: string
}

const DEFAULT_FORM: ConnForm = {
  name: '',
  mode: 'ws_server',
  enabled: true,
  endpoint: '',
  access_token: '',
  secret: '',
  self_id: '',
  reconnect_interval: 5,
  is_default: false,
  workspace_id: 'default',
}

interface ChannelForm {
  name: string
  kind: ExternalChannelKind
  enabled: boolean
  webhook_url: string
  secret: string
  workspace_id: string
  extra_json: string
  fs_msg_type: 'text' | 'interactive' | 'post'
  fs_card_color: string
  fs_at_all: boolean
  tg_chat_id: string
  tg_parse_mode: string
  tg_thread_id: string
  tg_disable_notification: boolean
  tg_disable_preview: boolean
  gen_method: 'POST' | 'PUT' | 'PATCH'
  gen_content_type: string
  gen_signature_header: string
  gen_timeout_sec: string
  gen_headers_json: string
  gen_body_template: string
  gen_insecure_skip_verify: boolean
}

const DEFAULT_CHANNEL_FORM: ChannelForm = {
  name: '',
  kind: 'feishu',
  enabled: true,
  webhook_url: '',
  secret: '',
  workspace_id: 'default',
  extra_json: '{}',
  fs_msg_type: 'text',
  fs_card_color: 'blue',
  fs_at_all: false,
  tg_chat_id: '',
  tg_parse_mode: '',
  tg_thread_id: '',
  tg_disable_notification: false,
  tg_disable_preview: false,
  gen_method: 'POST',
  gen_content_type: 'application/json',
  gen_signature_header: 'X-Yuki-Signature',
  gen_timeout_sec: '',
  gen_headers_json: '{}',
  gen_body_template: '',
  gen_insecure_skip_verify: false,
}

function parseExtraObject(raw: string): Record<string, unknown> {
  if (!raw || !raw.trim()) return {}
  try {
    const parsed = JSON.parse(raw)
    return parsed && typeof parsed === 'object' && !Array.isArray(parsed)
      ? (parsed as Record<string, unknown>)
      : {}
  } catch {
    return {}
  }
}

function channelToForm(ch: NotificationChannel): ChannelForm {
  const extra = parseExtraObject(ch.extra_json)
  const fsType = String(extra.msg_type || 'text')
  const genMethod = String(extra.method || 'POST').toUpperCase()
  const chatIDList = Array.isArray(extra.chat_ids)
    ? (extra.chat_ids as unknown[]).map(String).filter(Boolean)
    : []
  const chatIDCombined = String(extra.chat_id || '').trim() || chatIDList.join(', ')
  const headersObj =
    extra.headers && typeof extra.headers === 'object' && !Array.isArray(extra.headers)
      ? extra.headers
      : {}

  return {
    name: ch.name,
    kind: ch.kind,
    enabled: ch.enabled,
    webhook_url: ch.webhook_url,
    secret: '',
    workspace_id: ch.workspace_id || 'default',
    extra_json: ch.extra_json || '{}',
    fs_msg_type: fsType === 'interactive' || fsType === 'post' ? fsType : 'text',
    fs_card_color: String(extra.card_color || 'blue'),
    fs_at_all: Boolean(extra.at_all),
    tg_chat_id: chatIDCombined,
    tg_parse_mode: String(extra.parse_mode || ''),
    tg_thread_id:
      extra.message_thread_id !== undefined && Number(extra.message_thread_id) > 0
        ? String(extra.message_thread_id)
        : '',
    tg_disable_notification: Boolean(extra.disable_notification),
    tg_disable_preview: Boolean(extra.disable_web_page_preview),
    gen_method: genMethod === 'PUT' || genMethod === 'PATCH' ? genMethod : 'POST',
    gen_content_type: String(extra.content_type || 'application/json'),
    gen_signature_header: String(extra.signature_header || 'X-Yuki-Signature'),
    gen_timeout_sec:
      extra.timeout_sec !== undefined && Number(extra.timeout_sec) > 0
        ? String(extra.timeout_sec)
        : '',
    gen_headers_json: JSON.stringify(headersObj, null, 2),
    gen_body_template: String(extra.body_template || ''),
    gen_insecure_skip_verify: Boolean(extra.insecure_skip_verify),
  }
}

function buildChannelExtraJSON(form: ChannelForm, invalidHeadersMsg: string): string {
  const base = parseExtraObject(form.extra_json)
  if (form.kind === 'feishu') {
    const out: Record<string, unknown> = {
      ...base,
      msg_type: form.fs_msg_type,
      at_all: form.fs_at_all,
    }
    if (form.fs_msg_type === 'interactive') {
      out.card_color = form.fs_card_color || 'blue'
    } else {
      delete out.card_color
    }
    return JSON.stringify(out)
  }
  if (form.kind === 'telegram') {
    const out: Record<string, unknown> = { ...base }
    delete out.chat_ids
    const cid = form.tg_chat_id.trim()
    if (cid) out.chat_id = cid
    else delete out.chat_id
    if (form.tg_parse_mode) out.parse_mode = form.tg_parse_mode
    else delete out.parse_mode
    const threadID = Number(form.tg_thread_id)
    if (Number.isInteger(threadID) && threadID > 0) out.message_thread_id = threadID
    else delete out.message_thread_id
    out.disable_notification = form.tg_disable_notification
    out.disable_web_page_preview = form.tg_disable_preview
    return JSON.stringify(out)
  }
  if (form.kind === 'generic') {
    const out: Record<string, unknown> = {
      ...base,
      method: form.gen_method || 'POST',
    }
    const ct = form.gen_content_type.trim()
    if (ct && ct !== 'application/json') out.content_type = ct
    else delete out.content_type
    const sigH = form.gen_signature_header.trim()
    if (sigH && sigH !== 'X-Yuki-Signature') out.signature_header = sigH
    else delete out.signature_header
    const timeout = Number(form.gen_timeout_sec)
    if (Number.isFinite(timeout) && timeout > 0) {
      out.timeout_sec = Math.min(120, Math.round(timeout))
    } else {
      delete out.timeout_sec
    }
    const rawHeaders = form.gen_headers_json.trim()
    if (rawHeaders && rawHeaders !== '{}') {
      let parsed: unknown
      try {
        parsed = JSON.parse(rawHeaders)
      } catch {
        throw new Error(invalidHeadersMsg)
      }
      if (!parsed || typeof parsed !== 'object' || Array.isArray(parsed)) {
        throw new Error(invalidHeadersMsg)
      }
      const headerMap: Record<string, string> = {}
      for (const [k, v] of Object.entries(parsed as Record<string, unknown>)) {
        if (k.trim()) headerMap[k.trim()] = String(v ?? '')
      }
      if (Object.keys(headerMap).length > 0) out.headers = headerMap
      else delete out.headers
    } else {
      delete out.headers
    }
    const tmpl = form.gen_body_template.trim()
    if (tmpl) out.body_template = form.gen_body_template
    else delete out.body_template
    if (form.gen_insecure_skip_verify) out.insecure_skip_verify = true
    else delete out.insecure_skip_verify
    return JSON.stringify(out)
  }
  return form.extra_json.trim() || '{}'
}

export function ChannelsPage() {
  const { user } = useAuth()
  const { workspaces, refreshWorkspaces } = useAppSettings()
  const { locale, t } = useI18n()
  const location = useLocation()
  const navigate = useNavigate()
  const [searchParams] = useSearchParams()
  const workspaceFromUrl = searchParams.get('workspace') || 'all'
  const [activeTab, setActiveTab] = useHashTab(CHANNEL_TABS, 'overview', { aliases: TAB_ALIASES })
  const isAdmin = user?.role === 'root' || user?.role === 'admin'

  const [workspaceFilter, setWorkspaceFilter] = useState(workspaceFromUrl)
  const [conns, setConns] = useState<OneBotConnection[]>([])
  const [channels, setChannels] = useState<NotificationChannel[]>([])
  const [loading, setLoading] = useState(false)

  useEffect(() => {
    setWorkspaceFilter(workspaceFromUrl)
  }, [workspaceFromUrl])

  const [editOpen, setEditOpen] = useState(false)
  const [editing, setEditing] = useState<OneBotConnection | null>(null)
  const [form, setForm] = useState<ConnForm>(DEFAULT_FORM)
  const [saving, setSaving] = useState(false)
  const [deleteTarget, setDeleteTarget] = useState<OneBotConnection | null>(null)

  const [chOpen, setChOpen] = useState(false)
  const [editingCh, setEditingCh] = useState<NotificationChannel | null>(null)
  const [chForm, setChForm] = useState<ChannelForm>(DEFAULT_CHANNEL_FORM)
  const [savingCh, setSavingCh] = useState(false)
  const [deleteChTarget, setDeleteChTarget] = useState<NotificationChannel | null>(null)

  const [sendTarget, setSendTarget] = useState<OneBotConnection | null>(null)
  const [sendType, setSendType] = useState<'private' | 'group'>('group')
  const [sendID, setSendID] = useState('')
  const [sendMsg, setSendMsg] = useState('YukiNoticer OneBot v11 test message')
  const [sending, setSending] = useState(false)

  const [probeData, setProbeData] = useState<{ name: string; data: unknown } | null>(null)

  const load = useCallback(async () => {
    setLoading(true)
    try {
      const [list, chList] = await Promise.all([
        apiFetch<OneBotConnection[]>(API_ENDPOINTS.onebot),
        apiFetch<NotificationChannel[]>(API_ENDPOINTS.channels, { skipLoadingBar: true }),
      ])
      setConns(list)
      setChannels(chList)
    } catch (err) {
      toast.error(err instanceof Error ? err.message : t('common.loadFailed'))
    } finally {
      setLoading(false)
    }
  }, [t])

  useEffect(() => {
    void load()
  }, [load])

  const workspaceMap = useMemo(
    () => new Map(workspaces.map((ws) => [ws.id, ws.name])),
    [workspaces],
  )

  const workspaceLabel = useCallback(
    (wsId?: string) => workspaceMap.get(wsId || 'default') || wsId || 'default',
    [workspaceMap],
  )

  const workspaceOptions = useMemo(
    () =>
      workspaces.length > 0
        ? workspaces.map((ws) => ({ value: ws.id, label: ws.name }))
        : [{ value: 'default', label: 'default' }],
    [workspaces],
  )

  const filteredConns = useMemo(
    () =>
      workspaceFilter === 'all'
        ? conns
        : conns.filter((c) => (c.workspace_id || 'default') === workspaceFilter),
    [conns, workspaceFilter],
  )

  const filteredChannels = useMemo(
    () =>
      workspaceFilter === 'all'
        ? channels
        : channels.filter((ch) => (ch.workspace_id || 'default') === workspaceFilter),
    [channels, workspaceFilter],
  )

  const channelsByKind = useMemo(() => {
    const map = new Map<string, NotificationChannel[]>()
    for (const ch of filteredChannels) {
      const k = ch.kind.toLowerCase()
      const arr = map.get(k)
      if (arr) arr.push(ch)
      else map.set(k, [ch])
    }
    return map
  }, [filteredChannels])

  const stats = useMemo(() => {
    const obOnline = filteredConns.filter((c) => c.enabled && c.connected).length
    const obEnabled = filteredConns.filter((c) => c.enabled).length
    const extEnabled = filteredChannels.filter((c) => c.enabled).length
    const activePlatforms =
      (filteredConns.length > 0 ? 1 : 0) +
      EXTERNAL_PLATFORM_LIST.filter((p) => (channelsByKind.get(p.id)?.length || 0) > 0).length
    return {
      total: filteredConns.length + filteredChannels.length,
      totalEnabled: obEnabled + extEnabled,
      obOnline,
      obTotal: filteredConns.length,
      extEnabled,
      extTotal: filteredChannels.length,
      activePlatforms,
      platformTotal: CHANNEL_PLATFORMS.length,
    }
  }, [filteredConns, filteredChannels, channelsByKind])

  const handleWorkspaceFilterChange = (v: string) => {
    setWorkspaceFilter(v)
    navigate(
      {
        pathname: '/channels',
        search: v === 'all' ? '' : `?workspace=${encodeURIComponent(v)}`,
        hash: location.hash,
      },
      { replace: true },
    )
  }

  const openCreateOB = () => {
    setEditing(null)
    setForm({
      ...DEFAULT_FORM,
      workspace_id: workspaceFilter !== 'all' ? workspaceFilter : workspaces[0]?.id || 'default',
    })
    setEditOpen(true)
  }

  const openEditOB = (c: OneBotConnection) => {
    setEditing(c)
    setForm({
      name: c.name,
      mode: c.mode,
      enabled: c.enabled,
      endpoint: c.endpoint,
      access_token: '',
      secret: '',
      self_id: c.self_id,
      reconnect_interval: c.reconnect_interval || 5,
      is_default: c.is_default,
      workspace_id: c.workspace_id || 'default',
    })
    setEditOpen(true)
  }

  const handleSaveOB = async (e: React.FormEvent) => {
    e.preventDefault()
    setSaving(true)
    try {
      if (editing) {
        const patch: Record<string, unknown> = {
          name: form.name.trim(),
          mode: form.mode,
          enabled: form.enabled,
          endpoint: form.endpoint.trim(),
          self_id: form.self_id.trim(),
          reconnect_interval: Number(form.reconnect_interval) || 5,
          is_default: form.is_default,
          workspace_id: form.workspace_id || 'default',
        }
        if (form.access_token) patch.access_token = form.access_token
        if (form.secret) patch.secret = form.secret
        await apiFetch(`${API_ENDPOINTS.onebot}/${encodeURIComponent(editing.id)}`, {
          method: 'PATCH',
          body: JSON.stringify(patch),
        })
        toast.success(t('onebot.updatedToast'))
      } else {
        await apiFetch(API_ENDPOINTS.onebot, {
          method: 'POST',
          body: JSON.stringify({
            ...form,
            name: form.name.trim(),
            endpoint: form.endpoint.trim(),
            reconnect_interval: Number(form.reconnect_interval) || 5,
            workspace_id: form.workspace_id || 'default',
          }),
        })
        toast.success(t('onebot.createdToast'))
      }
      setEditOpen(false)
      await Promise.all([load(), refreshWorkspaces()])
    } catch (err) {
      toast.error(err instanceof Error ? err.message : t('common.saveFailed'))
    } finally {
      setSaving(false)
    }
  }

  const openCreateCh = (presetKind: ExternalChannelKind = 'feishu') => {
    setEditingCh(null)
    setChForm({
      ...DEFAULT_CHANNEL_FORM,
      kind: presetKind,
      workspace_id: workspaceFilter !== 'all' ? workspaceFilter : workspaces[0]?.id || 'default',
    })
    setChOpen(true)
  }

  const openEditCh = (ch: NotificationChannel) => {
    setEditingCh(ch)
    setChForm(channelToForm(ch))
    setChOpen(true)
  }

  const handleSaveCh = async (e: React.FormEvent) => {
    e.preventDefault()
    setSavingCh(true)
    try {
      const extraJSON = buildChannelExtraJSON(chForm, t('onebot.genHeadersInvalid'))
      if (editingCh) {
        const patch: Record<string, unknown> = {
          name: chForm.name.trim(),
          kind: chForm.kind,
          enabled: chForm.enabled,
          webhook_url: chForm.webhook_url.trim(),
          extra_json: extraJSON,
          workspace_id: chForm.workspace_id || 'default',
        }
        if (chForm.secret) patch.secret = chForm.secret
        await apiFetch(`${API_ENDPOINTS.channels}/${encodeURIComponent(editingCh.id)}`, {
          method: 'PATCH',
          body: JSON.stringify(patch),
        })
      } else {
        await apiFetch(API_ENDPOINTS.channels, {
          method: 'POST',
          body: JSON.stringify({
            name: chForm.name.trim(),
            kind: chForm.kind,
            enabled: chForm.enabled,
            webhook_url: chForm.webhook_url.trim(),
            secret: chForm.secret,
            extra_json: extraJSON,
            workspace_id: chForm.workspace_id || 'default',
          }),
        })
      }
      toast.success(t('common.saved'))
      setChOpen(false)
      await Promise.all([load(), refreshWorkspaces()])
    } catch (err) {
      toast.error(err instanceof Error ? err.message : t('common.saveFailed'))
    } finally {
      setSavingCh(false)
    }
  }

  const confirmDeleteCh = async () => {
    if (!deleteChTarget) return
    try {
      await apiFetch(`${API_ENDPOINTS.channels}/${encodeURIComponent(deleteChTarget.id)}`, {
        method: 'DELETE',
      })
      toast.success(t('common.deleted'))
      setDeleteChTarget(null)
      await Promise.all([load(), refreshWorkspaces()])
    } catch (err) {
      toast.error(err instanceof Error ? err.message : t('common.deleteFailed'))
    }
  }

  const handleTestCh = async (ch: NotificationChannel) => {
    try {
      await apiFetch(`${API_ENDPOINTS.channels}/${encodeURIComponent(ch.id)}/test`, {
        method: 'POST',
        body: JSON.stringify({ title: 'YukiNoticer', text: 'Channel test message' }),
      })
      toast.success(t('onebot.channelTestSent'))
    } catch (err) {
      toast.error(err instanceof Error ? err.message : t('onebot.sendFailed'))
    }
  }

  const handleProbe = async (c: OneBotConnection) => {
    try {
      const res = await apiFetch<Record<string, unknown>>(
        `${API_ENDPOINTS.onebot}/${encodeURIComponent(c.id)}/probe`,
        { method: 'POST' },
      )
      setProbeData({ name: c.name, data: res })
      await load()
    } catch (err) {
      toast.error(err instanceof Error ? err.message : t('onebot.probeFailed'))
    }
  }

  const handleReconnect = async (c: OneBotConnection) => {
    try {
      await apiFetch(`${API_ENDPOINTS.onebot}/${encodeURIComponent(c.id)}/reconnect`, {
        method: 'POST',
      })
      toast.success(t('onebot.reconnectingToast'))
      setTimeout(() => void load(), 800)
    } catch (err) {
      toast.error(err instanceof Error ? err.message : t('onebot.probeFailed'))
    }
  }

  const handleTestSend = async (e: React.FormEvent) => {
    e.preventDefault()
    if (!sendTarget) return
    setSending(true)
    try {
      await apiFetch(`${API_ENDPOINTS.onebot}/${encodeURIComponent(sendTarget.id)}/test-send`, {
        method: 'POST',
        body: JSON.stringify({
          target_type: sendType,
          target_id: sendID.trim(),
          message: sendMsg,
        }),
      })
      toast.success(t('onebot.sentToast'))
      setSendTarget(null)
    } catch (err) {
      toast.error(err instanceof Error ? err.message : t('onebot.sendFailed'))
    } finally {
      setSending(false)
    }
  }

  const confirmDeleteOB = async () => {
    if (!deleteTarget) return
    try {
      await apiFetch(`${API_ENDPOINTS.onebot}/${encodeURIComponent(deleteTarget.id)}`, {
        method: 'DELETE',
      })
      toast.success(t('onebot.deletedToast'))
      setDeleteTarget(null)
      await Promise.all([load(), refreshWorkspaces()])
    } catch (err) {
      toast.error(err instanceof Error ? err.message : t('common.deleteFailed'))
    }
  }

  const modeLabel = (mode: OneBotConnection['mode']) => {
    if (mode === 'ws_server') return t('onebot.modeWsServer')
    if (mode === 'ws_client') return t('onebot.modeWsClient')
    return t('onebot.modeHttpPost')
  }

  const channelSummary = (ch: NotificationChannel) => {
    const extra = parseExtraObject(ch.extra_json)
    if (ch.kind === 'telegram') {
      const cid = String(extra.chat_id || '').trim()
      const base = ch.webhook_url || 'https://api.telegram.org'
      return cid ? `${base} · chat_id: ${cid}` : base
    }
    if (ch.kind === 'feishu') {
      const mt = String(extra.msg_type || 'text')
      return ch.webhook_url ? `[${mt}] ${ch.webhook_url}` : `[${mt}]`
    }
    if (ch.kind === 'generic') {
      const method = String(extra.method || 'POST').toUpperCase()
      return ch.webhook_url ? `[${method}] ${ch.webhook_url}` : `[${method}]`
    }
    return ch.webhook_url || '—'
  }

  const origin = typeof window !== 'undefined' ? window.location.origin : 'http://127.0.0.1:8080'
  const wsOrigin = origin.replace(/^http/, 'ws')

  const onebotEndpointAddr = (c: OneBotConnection) =>
    c.mode === 'ws_server'
      ? `${wsOrigin}${c.callback_path || '/onebot/v11/ws'}`
      : c.mode === 'http_post'
        ? `${origin}${c.callback_path || '/onebot/v11/http'}`
        : c.endpoint

  const activeExternalKind =
    activeTab !== 'overview' && activeTab !== 'onebot'
      ? (activeTab as ExternalChannelKind)
      : null

  return (
    <div className="flex flex-col gap-6">
      <PageHeader
        title={t('nav.channels')}
        actions={
          <>
            <Combobox
              value={workspaceFilter}
              searchable={false}
              onValueChange={handleWorkspaceFilterChange}
              className="w-44"
              options={[
                { value: 'all', label: t('channels.allWorkspaces') },
                ...workspaces.map((ws) => ({ value: ws.id, label: ws.name })),
              ]}
            />
            <Button variant="outline" size="sm" onClick={() => void load()} disabled={loading}>
              <RefreshCwIcon data-icon="inline-start" />
              {t('common.refresh')}
            </Button>
            {activeTab === 'overview' && (
              <>
                <Button variant="outline" size="sm" onClick={openCreateOB}>
                  <PlusIcon data-icon="inline-start" />
                  {t('onebot.newConn')}
                </Button>
                {isAdmin && (
                  <Button size="sm" onClick={() => openCreateCh('feishu')}>
                    <PlusIcon data-icon="inline-start" />
                    {t('onebot.newChannel')}
                  </Button>
                )}
              </>
            )}
            {activeTab === 'onebot' && (
              <Button size="sm" onClick={openCreateOB}>
                <PlusIcon data-icon="inline-start" />
                {t('onebot.newConn')}
              </Button>
            )}
            {activeExternalKind && isAdmin && (
              <Button size="sm" onClick={() => openCreateCh(activeExternalKind)}>
                <PlusIcon data-icon="inline-start" />
                {t('channels.addPlatformChannel', {
                  platform: t(getPlatformMeta(activeExternalKind).shortLabelKey),
                })}
              </Button>
            )}
          </>
        }
      />

      <Tabs value={activeTab} onValueChange={setActiveTab} className="flex flex-col gap-4">
        <div className="overflow-x-auto pb-1">
          <TabsList className="w-max">
            <TabsTrigger value="overview" className="gap-1.5">
              <LayoutGridIcon className="size-4" />
              <span>{t('channels.tabOverview')}</span>
              {stats.total > 0 && (
                <Badge variant="secondary" className="h-5 px-1.5 text-[11px] tabular-nums">
                  {stats.total}
                </Badge>
              )}
            </TabsTrigger>
            {CHANNEL_PLATFORMS.map((p) => {
              const count =
                p.id === 'onebot'
                  ? filteredConns.length
                  : channelsByKind.get(p.id)?.length || 0
              return (
                <TabsTrigger key={p.id} value={p.id} className="gap-1.5">
                  <PlatformIcon platform={p.id} alt={t(p.labelKey)} className="size-4" />
                  <span>{t(p.shortLabelKey)}</span>
                  {count > 0 && (
                    <Badge variant="secondary" className="h-5 px-1.5 text-[11px] tabular-nums">
                      {count}
                    </Badge>
                  )}
                </TabsTrigger>
              )
            })}
          </TabsList>
        </div>

        {/* Overview Tab */}
        <TabsContent value="overview" className="flex flex-col gap-6">
          <div className="grid gap-4 sm:grid-cols-2 lg:grid-cols-4">
            <StatCard
              title={t('channels.kpiTotal')}
              icon={LayersIcon}
              value={stats.total}
              loading={loading}
              subtitle={t('channels.kpiTotalSub', { count: stats.totalEnabled })}
            />
            <StatCard
              title={t('channels.kpiPlatforms')}
              icon={LayoutGridIcon}
              valueText={`${stats.activePlatforms} / ${stats.platformTotal}`}
              loading={loading}
              subtitle={t('channels.kpiPlatformsSub')}
            />
            <StatCard
              title={t('channels.kpiOneBot')}
              icon={WifiIcon}
              valueText={`${stats.obOnline} / ${stats.obTotal}`}
              loading={loading}
              subtitle={t('channels.kpiOneBotSub')}
            />
            <StatCard
              title={t('channels.kpiExternal')}
              icon={RadioIcon}
              valueText={`${stats.extEnabled} / ${stats.extTotal}`}
              loading={loading}
              subtitle={t('channels.kpiExternalSub')}
            />
          </div>

          <div className="grid gap-4 sm:grid-cols-2 lg:grid-cols-4">
            {CHANNEL_PLATFORMS.map((p) => {
              const isOB = p.id === 'onebot'
              const list = isOB ? filteredConns : channelsByKind.get(p.id) || []
              const onlineOrEnabled = isOB
                ? filteredConns.filter((c) => c.enabled && c.connected).length
                : (channelsByKind.get(p.id) || []).filter((c) => c.enabled).length
              const configured = list.length > 0

              return (
                <Card key={p.id} className="flex flex-col">
                  <CardHeader className="flex flex-row items-start justify-between gap-3">
                    <div className="flex min-w-0 items-center gap-3">
                      <PlatformIcon platform={p.id} alt={t(p.labelKey)} framed />
                      <div className="flex min-w-0 flex-col gap-0.5">
                        <CardTitle className="truncate text-sm">{t(p.labelKey)}</CardTitle>
                        <span className="text-xs text-muted-foreground tabular-nums">
                          {configured
                            ? isOB
                              ? t('channels.onlineRatio', {
                                  active: onlineOrEnabled,
                                  total: list.length,
                                })
                              : t('channels.enabledRatio', {
                                  active: onlineOrEnabled,
                                  total: list.length,
                                })
                            : t('channels.unconfigured')}
                        </span>
                      </div>
                    </div>
                    <Badge
                      variant={
                        !configured
                          ? 'outline'
                          : onlineOrEnabled > 0
                            ? 'success'
                            : 'warning'
                      }
                      className="shrink-0"
                    >
                      {configured ? list.length : '0'}
                    </Badge>
                  </CardHeader>
                  <CardContent className="flex-1 pt-0">
                    <CardDescription className="line-clamp-2 text-xs">
                      {t(p.descKey)}
                    </CardDescription>
                  </CardContent>
                  <CardFooter className="flex items-center justify-between gap-2 border-t pt-3">
                    <Button
                      variant="ghost"
                      size="sm"
                      onClick={() => setActiveTab(p.id)}
                    >
                      {t('channels.managePlatform')}
                      <ArrowRightIcon data-icon="inline-end" />
                    </Button>
                    {(isOB || isAdmin) && (
                      <Button
                        variant="outline"
                        size="sm"
                        onClick={() =>
                          isOB
                            ? openCreateOB()
                            : openCreateCh(p.id as ExternalChannelKind)
                        }
                      >
                        <PlusIcon data-icon="inline-start" />
                        {t('common.add')}
                      </Button>
                    )}
                  </CardFooter>
                </Card>
              )
            })}
          </div>

          <Card>
            <CardHeader>
              <CardTitle className="text-base">{t('channels.allTitle')}</CardTitle>
              <CardDescription>{t('channels.allDesc')}</CardDescription>
            </CardHeader>
            <CardContent className="overflow-x-auto">
              {stats.total === 0 ? (
                <Empty>
                  <EmptyHeader>
                    <EmptyTitle>{t('channels.allEmptyTitle')}</EmptyTitle>
                    <EmptyDescription>{t('channels.allEmptyDesc')}</EmptyDescription>
                  </EmptyHeader>
                </Empty>
              ) : (
                <Table>
                  <TableHeader>
                    <TableRow>
                      <TableHead>{t('channels.colChannel')}</TableHead>
                      <TableHead>{t('channels.colPlatform')}</TableHead>
                      <TableHead>{t('routes.colWorkspace')}</TableHead>
                      <TableHead>{t('common.status')}</TableHead>
                      <TableHead>{t('channels.colTarget')}</TableHead>
                      <TableHead className="text-right">{t('common.actions')}</TableHead>
                    </TableRow>
                  </TableHeader>
                  <TableBody>
                    {filteredConns.map((c) => (
                      <TableRow key={`ob-${c.id}`}>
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
                            <span className="text-xs">{modeLabel(c.mode)}</span>
                          </div>
                        </TableCell>
                        <TableCell>
                          <Badge variant="outline">{workspaceLabel(c.workspace_id)}</Badge>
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
                          {onebotEndpointAddr(c) || '—'}
                        </TableCell>
                        <TableCell className="text-right">
                          <div className="flex items-center justify-end gap-1">
                            <Button
                              variant="ghost"
                              size="icon-sm"
                              aria-label={t('onebot.testSend')}
                              onClick={() => {
                                setSendTarget(c)
                                setSendID('')
                              }}
                            >
                              <SendIcon />
                            </Button>
                            <Button
                              variant="ghost"
                              size="icon-sm"
                              aria-label={t('common.edit')}
                              onClick={() => openEditOB(c)}
                            >
                              <PencilIcon />
                            </Button>
                            <Button
                              variant="ghost"
                              size="sm"
                              onClick={() => setActiveTab('onebot')}
                            >
                              {t('channels.viewTab')}
                            </Button>
                          </div>
                        </TableCell>
                      </TableRow>
                    ))}
                    {filteredChannels.map((ch) => {
                      const meta = getPlatformMeta(ch.kind)
                      return (
                        <TableRow key={`ch-${ch.id}`}>
                          <TableCell>
                            <div className="flex items-center gap-2">
                              <span className="font-medium">{ch.name}</span>
                              {ch.has_secret && (
                                <Badge variant="secondary">{t('onebot.secretConfigured')}</Badge>
                              )}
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
                            <Badge variant="outline">{workspaceLabel(ch.workspace_id)}</Badge>
                          </TableCell>
                          <TableCell>
                            <Badge variant={ch.enabled ? 'success' : 'outline'}>
                              {ch.enabled ? t('common.enabled') : t('common.disabled')}
                            </Badge>
                          </TableCell>
                          <TableCell className="max-w-72 truncate font-mono text-xs">
                            {channelSummary(ch)}
                          </TableCell>
                          <TableCell className="text-right">
                            <div className="flex items-center justify-end gap-1">
                              {isAdmin && (
                                <>
                                  <Button
                                    variant="ghost"
                                    size="icon-sm"
                                    aria-label={t('common.test')}
                                    onClick={() => void handleTestCh(ch)}
                                  >
                                    <SendIcon />
                                  </Button>
                                  <Button
                                    variant="ghost"
                                    size="icon-sm"
                                    aria-label={t('common.edit')}
                                    onClick={() => openEditCh(ch)}
                                  >
                                    <PencilIcon />
                                  </Button>
                                </>
                              )}
                              <Button
                                variant="ghost"
                                size="sm"
                                onClick={() => setActiveTab(ch.kind)}
                              >
                                {t('channels.viewTab')}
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

        {/* OneBot v11 Platform Tab */}
        <TabsContent value="onebot" className="flex flex-col gap-4">
          <Card>
            <CardHeader className="flex flex-row flex-wrap items-center justify-between gap-3">
              <div className="flex items-center gap-3">
                <PlatformIcon platform="onebot" alt="OneBot v11" framed />
                <div className="flex flex-col gap-0.5">
                  <CardTitle className="text-base">{t('channels.platformOneBot')}</CardTitle>
                  <CardDescription>{t('onebot.cardDesc')}</CardDescription>
                </div>
              </div>
              <Button size="sm" onClick={openCreateOB}>
                <PlusIcon data-icon="inline-start" />
                {t('onebot.newConn')}
              </Button>
            </CardHeader>
            <CardContent>
              {filteredConns.length === 0 ? (
                <Empty>
                  <EmptyHeader>
                    <EmptyTitle>{t('onebot.emptyTitle')}</EmptyTitle>
                    <EmptyDescription>{t('onebot.emptyDesc')}</EmptyDescription>
                  </EmptyHeader>
                  <EmptyContent>
                    <Button size="sm" onClick={openCreateOB}>
                      <PlusIcon data-icon="inline-start" />
                      {t('onebot.newConn')}
                    </Button>
                  </EmptyContent>
                </Empty>
              ) : (
                <div className="overflow-x-auto">
                  <Table>
                    <TableHeader>
                      <TableRow>
                        <TableHead>{t('onebot.colName')}</TableHead>
                        <TableHead>{t('onebot.colMode')}</TableHead>
                        <TableHead>{t('routes.colWorkspace')}</TableHead>
                        <TableHead>{t('common.status')}</TableHead>
                        <TableHead>{t('onebot.colEndpoint')}</TableHead>
                        <TableHead>{t('onebot.colBot')}</TableHead>
                        <TableHead>{t('onebot.colHeartbeat')}</TableHead>
                        <TableHead className="text-right">{t('common.actions')}</TableHead>
                      </TableRow>
                    </TableHeader>
                    <TableBody>
                      {filteredConns.map((c) => (
                        <TableRow key={c.id}>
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
                            <Badge variant="outline">{modeLabel(c.mode)}</Badge>
                          </TableCell>
                          <TableCell>
                            <Badge variant="outline">{workspaceLabel(c.workspace_id)}</Badge>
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
                          <TableCell className="max-w-56 truncate font-mono text-xs">
                            {onebotEndpointAddr(c) || '—'}
                          </TableCell>
                          <TableCell className="text-xs tabular-nums">
                            {c.nickname ? `${c.nickname} (${c.self_id})` : c.self_id || '—'}
                          </TableCell>
                          <TableCell className="text-xs text-muted-foreground tabular-nums">
                            {formatDateTime(c.last_heartbeat, locale)}
                          </TableCell>
                          <TableCell className="text-right">
                            <div className="flex items-center justify-end gap-1">
                              <Button
                                variant="ghost"
                                size="icon-sm"
                                aria-label={t('onebot.probe')}
                                onClick={() => void handleProbe(c)}
                              >
                                <ActivityIcon />
                              </Button>
                              {c.mode === 'ws_client' && (
                                <Button
                                  variant="ghost"
                                  size="icon-sm"
                                  aria-label={t('onebot.reconnect')}
                                  onClick={() => void handleReconnect(c)}
                                >
                                  <RotateCcwIcon />
                                </Button>
                              )}
                              <Button
                                variant="ghost"
                                size="icon-sm"
                                aria-label={t('onebot.testSend')}
                                onClick={() => {
                                  setSendTarget(c)
                                  setSendID('')
                                }}
                              >
                                <SendIcon />
                              </Button>
                              <Button
                                variant="ghost"
                                size="icon-sm"
                                aria-label={t('common.edit')}
                                onClick={() => openEditOB(c)}
                              >
                                <PencilIcon />
                              </Button>
                              <Button
                                variant="ghost"
                                size="icon-sm"
                                aria-label={t('common.delete')}
                                onClick={() => setDeleteTarget(c)}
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

          {probeData && (
            <Card>
              <CardHeader className="flex flex-row items-center justify-between gap-2">
                <CardTitle className="text-base">
                  {t('onebot.probeTitle', { name: probeData.name })}
                </CardTitle>
                <Button variant="ghost" size="sm" onClick={() => setProbeData(null)}>
                  {t('common.close')}
                </Button>
              </CardHeader>
              <CardContent>
                <HighlightedCodeBlock
                  language="json"
                  code={JSON.stringify(probeData.data, null, 2)}
                  size="sm"
                  wrap
                />
              </CardContent>
            </Card>
          )}
        </TabsContent>

        {/* Individual External Platform Tabs */}
        {EXTERNAL_PLATFORM_LIST.map((platform) => {
          const list = channelsByKind.get(platform.id) || []
          return (
            <TabsContent key={platform.id} value={platform.id}>
              <Card>
                <CardHeader className="flex flex-row flex-wrap items-center justify-between gap-3">
                  <div className="flex items-center gap-3">
                    <PlatformIcon platform={platform.id} alt={t(platform.labelKey)} framed />
                    <div className="flex flex-col gap-0.5">
                      <CardTitle className="text-base">{t(platform.labelKey)}</CardTitle>
                      <CardDescription>{t(platform.descKey)}</CardDescription>
                    </div>
                  </div>
                  {isAdmin && (
                    <Button size="sm" onClick={() => openCreateCh(platform.id)}>
                      <PlusIcon data-icon="inline-start" />
                      {t('channels.addPlatformChannel', {
                        platform: t(platform.shortLabelKey),
                      })}
                    </Button>
                  )}
                </CardHeader>
                <CardContent className="overflow-x-auto">
                  {list.length === 0 ? (
                    <Empty>
                      <EmptyHeader>
                        <EmptyTitle>
                          {t('channels.platformEmptyTitle', { platform: t(platform.labelKey) })}
                        </EmptyTitle>
                        <EmptyDescription>{t(platform.descKey)}</EmptyDescription>
                      </EmptyHeader>
                      {isAdmin && (
                        <EmptyContent>
                          <Button size="sm" onClick={() => openCreateCh(platform.id)}>
                            <PlusIcon data-icon="inline-start" />
                            {t('channels.addPlatformChannel', {
                              platform: t(platform.shortLabelKey),
                            })}
                          </Button>
                        </EmptyContent>
                      )}
                    </Empty>
                  ) : (
                    <Table>
                      <TableHeader>
                        <TableRow>
                          <TableHead>{t('onebot.colName')}</TableHead>
                          <TableHead>{t('routes.colWorkspace')}</TableHead>
                          <TableHead>{t('common.status')}</TableHead>
                          <TableHead>{t('onebot.channelUrl')}</TableHead>
                          <TableHead className="text-right">{t('common.actions')}</TableHead>
                        </TableRow>
                      </TableHeader>
                      <TableBody>
                        {list.map((ch) => (
                          <TableRow key={ch.id}>
                            <TableCell>
                              <div className="flex items-center gap-2">
                                <span className="font-medium">{ch.name}</span>
                                {ch.has_secret && (
                                  <Badge variant="secondary">
                                    {t('onebot.secretConfigured')}
                                  </Badge>
                                )}
                              </div>
                              <span className="font-mono text-xs text-muted-foreground">
                                {ch.id}
                              </span>
                            </TableCell>
                            <TableCell>
                              <Badge variant="outline">{workspaceLabel(ch.workspace_id)}</Badge>
                            </TableCell>
                            <TableCell>
                              <Badge variant={ch.enabled ? 'success' : 'outline'}>
                                {ch.enabled ? t('common.enabled') : t('common.disabled')}
                              </Badge>
                            </TableCell>
                            <TableCell className="max-w-96 truncate font-mono text-xs">
                              {channelSummary(ch)}
                            </TableCell>
                            <TableCell className="text-right">
                              {isAdmin && (
                                <div className="flex items-center justify-end gap-1">
                                  <Button
                                    variant="ghost"
                                    size="icon-sm"
                                    aria-label={t('common.test')}
                                    onClick={() => void handleTestCh(ch)}
                                  >
                                    <SendIcon />
                                  </Button>
                                  <Button
                                    variant="ghost"
                                    size="icon-sm"
                                    aria-label={t('common.edit')}
                                    onClick={() => openEditCh(ch)}
                                  >
                                    <PencilIcon />
                                  </Button>
                                  <Button
                                    variant="ghost"
                                    size="icon-sm"
                                    aria-label={t('common.delete')}
                                    onClick={() => setDeleteChTarget(ch)}
                                  >
                                    <Trash2Icon />
                                  </Button>
                                </div>
                              )}
                            </TableCell>
                          </TableRow>
                        ))}
                      </TableBody>
                    </Table>
                  )}
                </CardContent>
              </Card>
            </TabsContent>
          )
        })}
      </Tabs>

      {/* OneBot Create / Edit Sheet */}
      <Sheet open={editOpen} onOpenChange={setEditOpen}>
        <SheetContent size="xl" className="flex flex-col">
          <SheetHeader>
            <div className="flex items-center gap-3">
              <PlatformIcon platform="onebot" framed />
              <div>
                <SheetTitle>
                  {editing ? t('onebot.editTitle') : t('onebot.createTitle')}
                </SheetTitle>
                <SheetDescription>{t('onebot.formDesc')}</SheetDescription>
              </div>
            </div>
          </SheetHeader>
          <form onSubmit={handleSaveOB} className="flex min-h-0 flex-1 flex-col">
            <div className="min-h-0 flex-1 overflow-y-auto px-4 py-4">
              <FieldGroup>
                <div className="grid gap-4 sm:grid-cols-2">
                  <Field>
                    <FieldLabel htmlFor="ob-name">{t('onebot.colName')}</FieldLabel>
                    <Input
                      id="ob-name"
                      value={form.name}
                      onChange={(e) => setForm((p) => ({ ...p, name: e.target.value }))}
                      required
                    />
                  </Field>
                  <Field>
                    <FieldLabel htmlFor="ob-mode">{t('onebot.colMode')}</FieldLabel>
                    <Combobox
                      id="ob-mode"
                      searchable={false}
                      value={form.mode}
                      onValueChange={(v) =>
                        setForm((p) => ({ ...p, mode: v as ConnForm['mode'] }))
                      }
                      options={[
                        { value: 'ws_server', label: t('onebot.modeWsServer') },
                        { value: 'ws_client', label: t('onebot.modeWsClient') },
                        { value: 'http_post', label: t('onebot.modeHttpPost') },
                      ]}
                    />
                  </Field>
                </div>

                <Field>
                  <FieldLabel htmlFor="ob-workspace">{t('channels.fieldWorkspace')}</FieldLabel>
                  <Combobox
                    id="ob-workspace"
                    searchable={false}
                    value={form.workspace_id}
                    onValueChange={(v) => setForm((p) => ({ ...p, workspace_id: v }))}
                    options={workspaceOptions}
                  />
                </Field>

                {(form.mode === 'ws_client' || form.mode === 'http_post') && (
                  <Field>
                    <FieldLabel htmlFor="ob-endpoint">{t('onebot.fieldEndpoint')}</FieldLabel>
                    <Input
                      id="ob-endpoint"
                      value={form.endpoint}
                      onChange={(e) => setForm((p) => ({ ...p, endpoint: e.target.value }))}
                      placeholder={
                        form.mode === 'ws_client'
                          ? 'ws://127.0.0.1:3001'
                          : 'http://127.0.0.1:3000'
                      }
                      required={form.mode === 'ws_client'}
                    />
                  </Field>
                )}

                <div className="grid gap-4 sm:grid-cols-2">
                  <Field>
                    <FieldLabel htmlFor="ob-token">Access Token</FieldLabel>
                    <Input
                      id="ob-token"
                      value={form.access_token}
                      onChange={(e) => setForm((p) => ({ ...p, access_token: e.target.value }))}
                      placeholder={editing ? t('onebot.keepEmptyHint') : ''}
                    />
                  </Field>
                  {form.mode === 'http_post' && (
                    <Field>
                      <FieldLabel htmlFor="ob-secret">Secret (HMAC-SHA1)</FieldLabel>
                      <Input
                        id="ob-secret"
                        value={form.secret}
                        onChange={(e) => setForm((p) => ({ ...p, secret: e.target.value }))}
                        placeholder={editing ? t('onebot.keepEmptyHint') : ''}
                      />
                    </Field>
                  )}
                </div>

                {form.mode === 'ws_client' && (
                  <Field>
                    <FieldLabel htmlFor="ob-rc">{t('onebot.fieldReconnect')}</FieldLabel>
                    <Input
                      id="ob-rc"
                      type="number"
                      min={1}
                      max={300}
                      value={form.reconnect_interval}
                      onChange={(e) =>
                        setForm((p) => ({
                          ...p,
                          reconnect_interval: Number(e.target.value) || 5,
                        }))
                      }
                    />
                  </Field>
                )}

                <div className="grid gap-3 sm:grid-cols-2">
                  <Field
                    orientation="horizontal"
                    className="items-center justify-between rounded-lg border p-3"
                  >
                    <FieldLabel htmlFor="ob-enabled">{t('common.enabled')}</FieldLabel>
                    <Switch
                      id="ob-enabled"
                      checked={form.enabled}
                      onCheckedChange={(v) => setForm((p) => ({ ...p, enabled: v }))}
                    />
                  </Field>
                  <Field
                    orientation="horizontal"
                    className="items-center justify-between rounded-lg border p-3"
                  >
                    <div>
                      <FieldLabel htmlFor="ob-default">{t('onebot.default')}</FieldLabel>
                      <FieldDescription>{t('onebot.defaultDesc')}</FieldDescription>
                    </div>
                    <Switch
                      id="ob-default"
                      checked={form.is_default}
                      onCheckedChange={(v) => setForm((p) => ({ ...p, is_default: v }))}
                    />
                  </Field>
                </div>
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

      {/* External Channel Create / Edit Sheet */}
      <Sheet open={chOpen} onOpenChange={setChOpen}>
        <SheetContent size="xl" className="flex flex-col">
          <SheetHeader>
            <div className="flex items-center gap-3">
              <PlatformIcon platform={chForm.kind} framed />
              <div>
                <SheetTitle>
                  {editingCh ? t('onebot.editChannel') : t('onebot.newChannel')}
                </SheetTitle>
                <SheetDescription>{t(getPlatformMeta(chForm.kind).descKey)}</SheetDescription>
              </div>
            </div>
          </SheetHeader>
          <form onSubmit={handleSaveCh} className="flex min-h-0 flex-1 flex-col">
            <div className="min-h-0 flex-1 overflow-y-auto px-4 py-4">
              <FieldGroup>
                <div className="grid gap-4 sm:grid-cols-2">
                  <Field>
                    <FieldLabel htmlFor="ch-name">{t('onebot.colName')}</FieldLabel>
                    <Input
                      id="ch-name"
                      value={chForm.name}
                      onChange={(e) => setChForm((p) => ({ ...p, name: e.target.value }))}
                      required
                    />
                  </Field>
                  <Field>
                    <FieldLabel htmlFor="ch-kind">{t('onebot.channelKind')}</FieldLabel>
                    <Combobox
                      id="ch-kind"
                      searchable={false}
                      value={chForm.kind}
                      onValueChange={(v) =>
                        setChForm((p) => ({ ...p, kind: v as ExternalChannelKind }))
                      }
                      options={EXTERNAL_PLATFORM_LIST.map((p) => ({
                        value: p.id,
                        label: t(p.labelKey),
                      }))}
                    />
                  </Field>
                </div>

                <Field>
                  <FieldLabel htmlFor="ch-workspace">{t('channels.fieldWorkspace')}</FieldLabel>
                  <Combobox
                    id="ch-workspace"
                    searchable={false}
                    value={chForm.workspace_id}
                    onValueChange={(v) => setChForm((p) => ({ ...p, workspace_id: v }))}
                    options={workspaceOptions}
                  />
                </Field>

                <Field>
                  <FieldLabel htmlFor="ch-url">
                    {chForm.kind === 'feishu'
                      ? t('onebot.chUrlFeishu')
                      : chForm.kind === 'telegram'
                        ? t('onebot.chUrlTelegram')
                        : chForm.kind === 'generic'
                          ? t('onebot.chUrlGeneric')
                          : t('onebot.channelUrl')}
                  </FieldLabel>
                  <Input
                    id="ch-url"
                    value={chForm.webhook_url}
                    onChange={(e) => setChForm((p) => ({ ...p, webhook_url: e.target.value }))}
                    placeholder={
                      chForm.kind === 'telegram'
                        ? 'https://api.telegram.org'
                        : chForm.kind === 'feishu'
                          ? 'https://open.feishu.cn/open-apis/bot/v2/hook/...'
                          : 'https://...'
                    }
                    required={chForm.kind !== 'telegram'}
                  />
                  {chForm.kind === 'telegram' && (
                    <FieldDescription>{t('onebot.chUrlTelegramDesc')}</FieldDescription>
                  )}
                </Field>

                <Field>
                  <FieldLabel htmlFor="ch-secret">
                    {chForm.kind === 'feishu'
                      ? t('onebot.chSecretFeishu')
                      : chForm.kind === 'telegram'
                        ? t('onebot.chSecretTelegram')
                        : chForm.kind === 'generic'
                          ? t('onebot.chSecretGeneric')
                          : 'Secret / Bot Token'}
                  </FieldLabel>
                  <Input
                    id="ch-secret"
                    value={chForm.secret}
                    onChange={(e) => setChForm((p) => ({ ...p, secret: e.target.value }))}
                    placeholder={
                      editingCh
                        ? t('onebot.keepEmptyHint')
                        : chForm.kind === 'telegram'
                          ? '123456:ABC-DEF...'
                          : ''
                    }
                  />
                </Field>

                {chForm.kind === 'feishu' && (
                  <>
                    <div className="grid gap-4 sm:grid-cols-2">
                      <Field>
                        <FieldLabel htmlFor="ch-fs-type">{t('onebot.fsMsgType')}</FieldLabel>
                        <Combobox
                          id="ch-fs-type"
                          searchable={false}
                          value={chForm.fs_msg_type}
                          onValueChange={(v) =>
                            setChForm((p) => ({
                              ...p,
                              fs_msg_type: v as ChannelForm['fs_msg_type'],
                            }))
                          }
                          options={[
                            { value: 'text', label: t('onebot.fsTypeText') },
                            { value: 'interactive', label: t('onebot.fsTypeCard') },
                            { value: 'post', label: t('onebot.fsTypePost') },
                          ]}
                        />
                      </Field>
                      {chForm.fs_msg_type === 'interactive' && (
                        <Field>
                          <FieldLabel htmlFor="ch-fs-color">{t('onebot.fsCardColor')}</FieldLabel>
                          <Combobox
                            id="ch-fs-color"
                            searchable={false}
                            value={chForm.fs_card_color}
                            onValueChange={(v) =>
                              setChForm((p) => ({ ...p, fs_card_color: v }))
                            }
                            options={[
                              { value: 'blue', label: 'blue' },
                              { value: 'green', label: 'green' },
                              { value: 'orange', label: 'orange' },
                              { value: 'red', label: 'red' },
                              { value: 'purple', label: 'purple' },
                              { value: 'indigo', label: 'indigo' },
                              { value: 'grey', label: 'grey' },
                              { value: 'wathet', label: 'wathet' },
                              { value: 'turquoise', label: 'turquoise' },
                              { value: 'yellow', label: 'yellow' },
                              { value: 'carmine', label: 'carmine' },
                              { value: 'violet', label: 'violet' },
                            ]}
                          />
                        </Field>
                      )}
                    </div>
                    <Field
                      orientation="horizontal"
                      className="items-center justify-between rounded-lg border p-3"
                    >
                      <div>
                        <FieldLabel htmlFor="ch-fs-atall">{t('onebot.fsAtAll')}</FieldLabel>
                        <FieldDescription>{t('onebot.fsAtAllDesc')}</FieldDescription>
                      </div>
                      <Switch
                        id="ch-fs-atall"
                        checked={chForm.fs_at_all}
                        onCheckedChange={(v) => setChForm((p) => ({ ...p, fs_at_all: v }))}
                      />
                    </Field>
                  </>
                )}

                {chForm.kind === 'telegram' && (
                  <>
                    <Field>
                      <FieldLabel htmlFor="ch-tg-chat">{t('onebot.tgChatIds')}</FieldLabel>
                      <Input
                        id="ch-tg-chat"
                        value={chForm.tg_chat_id}
                        onChange={(e) => setChForm((p) => ({ ...p, tg_chat_id: e.target.value }))}
                        placeholder="-1001234567890, 987654321"
                      />
                      <FieldDescription>{t('onebot.tgChatIdsDesc')}</FieldDescription>
                    </Field>
                    <div className="grid gap-4 sm:grid-cols-2">
                      <Field>
                        <FieldLabel htmlFor="ch-tg-mode">{t('onebot.tgParseMode')}</FieldLabel>
                        <Combobox
                          id="ch-tg-mode"
                          searchable={false}
                          value={chForm.tg_parse_mode}
                          onValueChange={(v) =>
                            setChForm((p) => ({ ...p, tg_parse_mode: v }))
                          }
                          options={[
                            { value: '', label: t('onebot.tgParsePlain') },
                            { value: 'HTML', label: 'HTML' },
                            { value: 'Markdown', label: 'Markdown' },
                            { value: 'MarkdownV2', label: 'MarkdownV2' },
                          ]}
                        />
                      </Field>
                      <Field>
                        <FieldLabel htmlFor="ch-tg-thread">{t('onebot.tgThreadId')}</FieldLabel>
                        <Input
                          id="ch-tg-thread"
                          type="number"
                          min={0}
                          value={chForm.tg_thread_id}
                          onChange={(e) =>
                            setChForm((p) => ({ ...p, tg_thread_id: e.target.value }))
                          }
                          placeholder={t('routes.optional')}
                        />
                        <FieldDescription>{t('onebot.tgThreadIdDesc')}</FieldDescription>
                      </Field>
                    </div>
                    <div className="grid gap-3 sm:grid-cols-2">
                      <Field
                        orientation="horizontal"
                        className="items-center justify-between rounded-lg border p-3"
                      >
                        <FieldLabel htmlFor="ch-tg-silent">{t('onebot.tgSilent')}</FieldLabel>
                        <Switch
                          id="ch-tg-silent"
                          checked={chForm.tg_disable_notification}
                          onCheckedChange={(v) =>
                            setChForm((p) => ({ ...p, tg_disable_notification: v }))
                          }
                        />
                      </Field>
                      <Field
                        orientation="horizontal"
                        className="items-center justify-between rounded-lg border p-3"
                      >
                        <FieldLabel htmlFor="ch-tg-preview">{t('onebot.tgNoPreview')}</FieldLabel>
                        <Switch
                          id="ch-tg-preview"
                          checked={chForm.tg_disable_preview}
                          onCheckedChange={(v) =>
                            setChForm((p) => ({ ...p, tg_disable_preview: v }))
                          }
                        />
                      </Field>
                    </div>
                  </>
                )}

                {chForm.kind === 'generic' && (
                  <>
                    <div className="grid gap-4 sm:grid-cols-2">
                      <Field>
                        <FieldLabel htmlFor="ch-gen-method">{t('onebot.genMethod')}</FieldLabel>
                        <Combobox
                          id="ch-gen-method"
                          searchable={false}
                          value={chForm.gen_method}
                          onValueChange={(v) =>
                            setChForm((p) => ({
                              ...p,
                              gen_method: v as ChannelForm['gen_method'],
                            }))
                          }
                          options={[
                            { value: 'POST', label: 'POST' },
                            { value: 'PUT', label: 'PUT' },
                            { value: 'PATCH', label: 'PATCH' },
                          ]}
                        />
                      </Field>
                      <Field>
                        <FieldLabel htmlFor="ch-gen-timeout">{t('onebot.genTimeout')}</FieldLabel>
                        <Input
                          id="ch-gen-timeout"
                          type="number"
                          min={1}
                          max={120}
                          value={chForm.gen_timeout_sec}
                          onChange={(e) =>
                            setChForm((p) => ({ ...p, gen_timeout_sec: e.target.value }))
                          }
                          placeholder="10"
                        />
                      </Field>
                    </div>
                    <div className="grid gap-4 sm:grid-cols-2">
                      <Field>
                        <FieldLabel htmlFor="ch-gen-ct">{t('onebot.genContentType')}</FieldLabel>
                        <Input
                          id="ch-gen-ct"
                          value={chForm.gen_content_type}
                          onChange={(e) =>
                            setChForm((p) => ({ ...p, gen_content_type: e.target.value }))
                          }
                          placeholder="application/json"
                        />
                      </Field>
                      <Field>
                        <FieldLabel htmlFor="ch-gen-sig">{t('onebot.genSigHeader')}</FieldLabel>
                        <Input
                          id="ch-gen-sig"
                          value={chForm.gen_signature_header}
                          onChange={(e) =>
                            setChForm((p) => ({ ...p, gen_signature_header: e.target.value }))
                          }
                          placeholder="X-Yuki-Signature"
                        />
                        <FieldDescription>{t('onebot.genSigHeaderDesc')}</FieldDescription>
                      </Field>
                    </div>
                    <Field>
                      <FieldLabel htmlFor="ch-gen-headers">{t('onebot.genHeaders')}</FieldLabel>
                      <Textarea
                        id="ch-gen-headers"
                        rows={3}
                        className="font-mono text-xs"
                        value={chForm.gen_headers_json}
                        onChange={(e) =>
                          setChForm((p) => ({ ...p, gen_headers_json: e.target.value }))
                        }
                        placeholder='{"Authorization": "Bearer ..."}'
                      />
                    </Field>
                    <Field>
                      <FieldLabel htmlFor="ch-gen-tmpl">{t('onebot.genBodyTemplate')}</FieldLabel>
                      <Textarea
                        id="ch-gen-tmpl"
                        rows={4}
                        className="font-mono text-xs"
                        value={chForm.gen_body_template}
                        onChange={(e) =>
                          setChForm((p) => ({ ...p, gen_body_template: e.target.value }))
                        }
                        placeholder='{"title":{{json .Title}},"text":{{json .Text}},"data":{{json .Payload}}}'
                      />
                      <FieldDescription>{t('onebot.genBodyTemplateDesc')}</FieldDescription>
                    </Field>
                    <Field
                      orientation="horizontal"
                      className="items-center justify-between rounded-lg border p-3"
                    >
                      <div>
                        <FieldLabel htmlFor="ch-gen-tls">{t('onebot.genSkipTLS')}</FieldLabel>
                        <FieldDescription>{t('onebot.genSkipTLSDesc')}</FieldDescription>
                      </div>
                      <Switch
                        id="ch-gen-tls"
                        checked={chForm.gen_insecure_skip_verify}
                        onCheckedChange={(v) =>
                          setChForm((p) => ({ ...p, gen_insecure_skip_verify: v }))
                        }
                      />
                    </Field>
                  </>
                )}

                {chForm.kind !== 'feishu' &&
                  chForm.kind !== 'telegram' &&
                  chForm.kind !== 'generic' && (
                    <Field>
                      <FieldLabel htmlFor="ch-extra">{t('onebot.channelExtra')}</FieldLabel>
                      <Textarea
                        id="ch-extra"
                        rows={3}
                        className="font-mono text-xs"
                        value={chForm.extra_json}
                        onChange={(e) => setChForm((p) => ({ ...p, extra_json: e.target.value }))}
                      />
                    </Field>
                  )}

                <Field
                  orientation="horizontal"
                  className="items-center justify-between rounded-lg border p-3"
                >
                  <FieldLabel htmlFor="ch-enabled">{t('common.enabled')}</FieldLabel>
                  <Switch
                    id="ch-enabled"
                    checked={chForm.enabled}
                    onCheckedChange={(v) => setChForm((p) => ({ ...p, enabled: v }))}
                  />
                </Field>
              </FieldGroup>
            </div>
            <SheetFooter className="flex-row justify-end gap-2 border-t pt-3">
              <Button type="button" variant="outline" onClick={() => setChOpen(false)}>
                {t('common.cancel')}
              </Button>
              <Button type="submit" disabled={savingCh}>
                {savingCh && <Spinner data-icon="inline-start" />}
                {t('common.save')}
              </Button>
            </SheetFooter>
          </form>
        </SheetContent>
      </Sheet>

      {/* OneBot Test Send Sheet */}
      <Sheet open={Boolean(sendTarget)} onOpenChange={(o) => !o && setSendTarget(null)}>
        <SheetContent size="xl" className="flex flex-col">
          <SheetHeader>
            <SheetTitle>{t('onebot.testSendTitle', { name: sendTarget?.name ?? '' })}</SheetTitle>
            <SheetDescription>{t('onebot.testSendDesc')}</SheetDescription>
          </SheetHeader>
          <form onSubmit={handleTestSend} className="flex min-h-0 flex-1 flex-col">
            <div className="min-h-0 flex-1 overflow-y-auto px-4 py-4">
              <FieldGroup>
                <Field>
                  <FieldLabel htmlFor="send-type">{t('onebot.targetType')}</FieldLabel>
                  <Combobox
                    id="send-type"
                    searchable={false}
                    value={sendType}
                    onValueChange={(v) => setSendType(v as 'private' | 'group')}
                    options={[
                      { value: 'group', label: t('onebot.targetGroup') },
                      { value: 'private', label: t('onebot.targetPrivate') },
                    ]}
                  />
                </Field>
                <Field>
                  <FieldLabel htmlFor="send-id">{t('onebot.targetId')}</FieldLabel>
                  <Input
                    id="send-id"
                    value={sendID}
                    onChange={(e) => setSendID(e.target.value)}
                    placeholder="123456789"
                    required
                  />
                </Field>
                <Field>
                  <FieldLabel htmlFor="send-msg">{t('onebot.message')}</FieldLabel>
                  <Textarea
                    id="send-msg"
                    rows={4}
                    value={sendMsg}
                    onChange={(e) => setSendMsg(e.target.value)}
                    required
                  />
                </Field>
              </FieldGroup>
            </div>
            <SheetFooter className="flex-row justify-end gap-2 border-t pt-3">
              <Button type="button" variant="outline" onClick={() => setSendTarget(null)}>
                {t('common.cancel')}
              </Button>
              <Button type="submit" disabled={sending}>
                {sending && <Spinner data-icon="inline-start" />}
                {t('onebot.sendBtn')}
              </Button>
            </SheetFooter>
          </form>
        </SheetContent>
      </Sheet>

      <AlertDialog open={Boolean(deleteTarget)} onOpenChange={(o) => !o && setDeleteTarget(null)}>
        <AlertDialogContent>
          <AlertDialogHeader>
            <AlertDialogTitle>
              {t('onebot.deleteTitle', { name: deleteTarget?.name ?? '' })}
            </AlertDialogTitle>
            <AlertDialogDescription>{t('onebot.deleteDesc')}</AlertDialogDescription>
          </AlertDialogHeader>
          <AlertDialogFooter>
            <AlertDialogCancel>{t('common.cancel')}</AlertDialogCancel>
            <AlertDialogAction onClick={() => void confirmDeleteOB()}>
              {t('common.confirmDelete')}
            </AlertDialogAction>
          </AlertDialogFooter>
        </AlertDialogContent>
      </AlertDialog>

      <AlertDialog
        open={Boolean(deleteChTarget)}
        onOpenChange={(o) => !o && setDeleteChTarget(null)}
      >
        <AlertDialogContent>
          <AlertDialogHeader>
            <AlertDialogTitle>
              {t('onebot.channelDeleteTitle', { name: deleteChTarget?.name ?? '' })}
            </AlertDialogTitle>
            <AlertDialogDescription>{t('onebot.channelDeleteDesc')}</AlertDialogDescription>
          </AlertDialogHeader>
          <AlertDialogFooter>
            <AlertDialogCancel>{t('common.cancel')}</AlertDialogCancel>
            <AlertDialogAction onClick={() => void confirmDeleteCh()}>
              {t('common.confirmDelete')}
            </AlertDialogAction>
          </AlertDialogFooter>
        </AlertDialogContent>
      </AlertDialog>
    </div>
  )
}
