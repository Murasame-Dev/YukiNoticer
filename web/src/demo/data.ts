import { DEFAULT_SITE_SETTINGS } from '@/config'
import type {
  AuditLogItem, BlackWordItem, CORSConfig, DashboardStats, DeliveryJob, FieldMapItem,
  ListenersResponse, MessageTemplate, NotificationChannel, OneBotConnection, PasskeyConfig,
  SystemSettings, UserProfile, WebhookRoute, WorkspaceCollection,
} from '@/types'

// One copy per browser tab. No localStorage, server state, or real credentials.
const now = Date.now()
const ago = (minutes: number) => new Date(now - minutes * 60_000).toISOString()
const dates = { created_at: ago(45 * 1440), updated_at: ago(42) }
export const site = structuredClone(DEFAULT_SITE_SETTINGS)

export const members: UserProfile[] = [
  { id: 'demo-root', username: 'demo', displayName: 'Yuki', role: 'root', department: 'Platform',
    email: 'demo@example.com', status: 'active', createdAt: ago(65000), lastActiveAt: ago(0) },
  { id: 'demo-ops', username: 'sora', displayName: 'Sora', role: 'admin', department: 'SRE',
    email: 'sora@example.com', status: 'active', createdAt: ago(31000), lastActiveAt: ago(18) },
  { id: 'demo-dev', username: 'rin', displayName: 'Rin', role: 'user', department: 'Web',
    email: 'rin@example.com', status: 'disabled', createdAt: ago(21000), lastActiveAt: ago(12480) },
]

export const workspaces: WorkspaceCollection[] = [
  { id: 'default', name: '生产环境', description: '应用监控与值班通知', item_count: 0, is_default: true },
  { id: 'ci', name: '研发与发布', description: '代码、构建与上线', item_count: 0, is_default: false },
  { id: 'community', name: '社区运营', description: '反馈与活动提醒', item_count: 0, is_default: false },
]

export const bots: OneBotConnection[] = workspaces.map(({ id }, i) => ({
  ...dates, id: `ob-${id}`, workspace_id: id, enabled: true, is_default: i === 0,
  name: ['值班助手', '发布机器人', '社区小助手'][i],
  mode: i === 0 ? 'ws_server' : i === 1 ? 'ws_client' : 'http_post',
  endpoint: ['', 'ws://bot.example.com/ws', 'https://bot.example.com'][i],
  has_access_token: true, has_secret: i === 2, self_id: `1000200${i}`, nickname: `Yuki ${i + 1}`,
  heartbeat_interval: 30, reconnect_interval: 5, connected: i !== 2, active_clients: i === 0 ? 1 : 0,
  last_heartbeat: i === 2 ? ago(26) : ago(0.2), last_error: i === 2 ? 'HTTP 503 · Service unavailable' : '',
  recent_events: [{ time: ago(i === 2 ? 26 : 0.2), post_type: 'meta_event', summary: 'heartbeat' }],
}))

const destinations: [NotificationChannel['kind'], string, string][] = [
  ['feishu', '生产告警群', 'default'], ['telegram', 'On-call', 'default'],
  ['wecom', '发布通知', 'ci'], ['generic', 'CI Events', 'ci'],
  ['discord', 'Community', 'community'], ['bark', '移动提醒', 'default'],
  ['dingtalk', '测试群', 'ci'],
]
export const channels: NotificationChannel[] = destinations.map(([kind, name, workspace_id]) => ({
  ...dates, id: `ch-${kind}`, name, kind, workspace_id, enabled: kind !== 'dingtalk',
  webhook_url: `https://example.com/demo/${kind}`, has_secret: true, extra_json: '{}',
}))

const sources: [string, string, string, string, number, number][] = [
  ['api-latency', '接口延迟告警', 'default', 'feishu', 13482, 97],
  ['release', '版本发布通知', 'ci', 'wecom', 8120, 42],
  ['uptime', '服务可用性监控', 'default', 'telegram', 5872, 136],
  ['pull-request', '合并请求提醒', 'ci', 'generic', 3810, 25],
  ['feedback', '社区反馈', 'community', 'discord', 1258, 38],
  ['backup', '每日备份报告', 'default', 'bark', 384, 0],
  ['staging', '预发布联调', 'ci', 'dingtalk', 236, 8],
]
export const routes: WebhookRoute[] = sources.map(
  ([code, name, workspace_id, target, total_calls, failed_calls], i) => ({
    ...dates, id: i + 1, code, name, workspace_id, path: code, total_calls, failed_calls,
    enabled: code !== 'staging', token: `demo-${code}`, verify_token: i % 2 ? 'header' : 'join',
    users: [], groups: [`20010${i}`], domains: [], dmview: true, ratelimit: i === 0 ? '60,1' : null,
    template: null, allowed_templates: [], force_template: false, send_as_image: i === 1,
    image_style: 'mac-light', description: name, tags: [workspace_id],
    onebot_conn_ids: [`ob-${workspace_id}`], extra_channel_ids: [`ch-${target}`],
  }),
)

export const logs: AuditLogItem[] = Array.from({ length: 56 }, (_, i) => {
  const route = routes[i % 6]
  const status = ['success', 'success', 'partial', 'success', 'failed', 'success', 'success', 'success', '429', '403'][i % 10]
  return {
    id: 2086 - i, route_code: route.code, status, called_at: ago(1 + i * 7),
    client_ip: `192.0.2.${10 + i % 9}`,
    payload: JSON.stringify({ title: route.name, service: route.code, env: route.workspace_id, seq: 2086 - i }),
    message: status === 'success' ? 'Delivered' : status === 'partial' ? '1 / 2 delivered' : 'Delivery failed',
  }
})

export const jobs: DeliveryJob[] = logs.filter((log) => log.status === 'failed').map((log, i) => ({
  id: log.id, route_code: log.route_code, payload: log.payload, client_ip: log.client_ip!,
  status: i < 3 ? 'dead_letter' : 'pending', attempts: i < 3 ? 4 : 1, max_attempts: 4,
  last_error: 'HTTP 503 · Service unavailable', next_run_at: ago(-2),
  created_at: log.called_at, updated_at: log.called_at,
}))

export const templates: MessageTemplate[] = [
  { ...dates, id: 1, name: 'build', description: '构建完成', content: '{title} · {repository.full_name}\n{commits.0.message}' },
  { ...dates, id: 2, name: 'alert', description: '服务告警', content: '[{_code}] {title}\n{_time}' },
]
export const mapwords: FieldMapItem[] = [{ id: 1, raw_field: 'repository.full_name', mapped_field: '项目' }]
export const blackwords: BlackWordItem[] = [{ id: 1, word: 'internal', mapped: '***', match_type: '模糊', created_at: ago(1440) }]

export const system: SystemSettings = {
  secure_mode: false, nginx_mode: false, font_en: '', font_zh: '', trusted_proxies: '',
  delivery_retries: 3, retry_backoff_ms: 1000, prune_interval_min: 360,
  succeeded_job_retention_days: 7, log_retention_days: 30, log_max_rows: 50000,
  db_driver: 'sqlite', encryption_enabled: true, metrics_token_configured: false,
  runtime: { configured_workers: 16, workers: 4, configured_connections: 20, connections: 1,
    max_body_bytes: 2097152, notification_timeout_ms: 15000 },
}
export const cors: CORSConfig = {
  enabled: true, apply_to_admin: true, apply_to_webhook: true, strict_origin_check: false,
  allowed_origins: [location.origin], allowed_methods: ['GET', 'POST', 'PUT', 'PATCH', 'DELETE', 'OPTIONS'],
  allowed_headers: ['Content-Type', 'Authorization'], expose_headers: [], allow_credentials: true, max_age_sec: 600,
}
export const passkey: PasskeyConfig = {
  enabled: false, rp_display_name: site.siteName, rp_id: '', rp_origins: [], user_verification: 'preferred',
}
export const ports: ListenersResponse = {
  share_webhook_on_admin: true, share_webhook_locked: false, share_webhook_source: 'config',
  listeners: [
    { id: 'primary', addr: '0.0.0.0:8080', role: 'primary', source: 'config', enabled: true, listening: true },
    { id: 'hooks', addr: '0.0.0.0:8081', role: 'webhook_only', source: 'managed', enabled: true, listening: true },
  ],
}

// Derive all dashboard figures from the same sample so tabs and edits stay consistent.
export function dashboard(period: string | null): DashboardStats {
  const hours = period === '720' ? 720 : period === '168' ? 168 : 24
  const ranking = routes.map((r) => ({
    code: r.code, name: r.name || r.code, enabled: r.enabled, workspace_id: r.workspace_id,
    total_calls: Math.round(r.total_calls * hours / 720),
    failed_calls: Math.round(r.failed_calls * hours / 720),
  })).sort((a, b) => b.total_calls - a.total_calls)
  const total_calls = ranking.reduce((sum, r) => sum + r.total_calls, 0)
  const failed_calls = ranking.reduce((sum, r) => sum + r.failed_calls, 0)
  const buckets = hours === 24 ? 24 : hours / 24
  const weights = Array.from({ length: buckets }, (_, i) =>
    5 + 2 * Math.sin(i * 0.6) + Math.cos(i * 1.7) + (i * 7 % 5) + (i % 9 === 4 ? 5 : 0),
  )
  const sum = weights.reduce((a, b) => a + b, 0)
  let cumulative = 0, prevTotal = 0, prevFailed = 0
  const trend = weights.map((weight, i) => {
    cumulative += weight
    const date = new Date(now - (buckets - i - 1) * hours / buckets * 3600000)
    const time = hours === 24 ? `${String(date.getHours()).padStart(2, '0')}:00` : `${date.getMonth() + 1}/${date.getDate()}`
    const nextTotal = Math.round(total_calls * cumulative / sum)
    const nextFailed = Math.round(failed_calls * cumulative / sum)
    const total = nextTotal - prevTotal, failed = nextFailed - prevFailed
    prevTotal = nextTotal
    prevFailed = nextFailed
    return { time, total, success: total - failed, failed }
  })
  return {
    route_count: routes.length, enabled_routes: routes.filter((r) => r.enabled).length,
    total_calls, failed_calls, success_rate: total_calls ? 100 * (1 - failed_calls / total_calls) : 100,
    trend, top_routes: ranking.slice(0, 5), recent_logs: logs.slice(0, 6),
    onebot_online: bots.filter((b) => b.enabled && b.connected).length, onebot_total: bots.length,
    active_webhook_ports: ports.listeners.filter((p) => p.listening && (p.role !== 'primary' || ports.share_webhook_on_admin)).length,
    share_webhook_primary: ports.share_webhook_on_admin,
  }
}
