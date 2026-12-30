export type Locale = 'zh-CN' | 'en-US'

export type UserRole = 'root' | 'admin' | 'user'

export interface UserProfile {
  id: string
  username: string
  displayName: string
  email: string | null
  role: UserRole
  status: 'active' | 'disabled'
  department: string
  createdAt: string | null
  lastActiveAt?: string | null
}

export interface WallpaperItem {
  id: string
  url: string
  label: string
  builtin?: boolean
  source?: 'builtin' | 'upload' | 'url'
  filename?: string | null
}

export interface AuthWallpapersConfig {
  items: WallpaperItem[]
  rotationEnabled: boolean
  intervalSeconds: number
  order: 'sequential' | 'random'
  blurStrength: number
}

export type OverlayPosition =
  | 'top-left'
  | 'top-center'
  | 'top-right'
  | 'bottom-left'
  | 'bottom-center'
  | 'bottom-right'

export interface SiteSettings {
  siteName: string
  logoUrl: string
  allowRegistration: boolean
  toastPosition: OverlayPosition
  locale: Locale
  authWallpapers: AuthWallpapersConfig
}

export interface PasskeyConfig {
  enabled: boolean
  rp_display_name: string
  rp_id: string
  rp_origins: string[]
  user_verification: 'preferred' | 'required' | 'discouraged'
}

export interface PasskeyCredentialItem {
  id: string
  name: string
  aaguid: string
  deviceType: string
  backedUp: boolean
  transports: string[]
  signCount: number
  registeredAt: number
  lastUsedAt: number | null
}

export interface PublicOAuthProvider {
  id: string
  name: string
  kind: 'github' | 'google' | 'oidc' | 'custom'
}

export interface OAuthProviderConfig {
  id: string
  name: string
  kind: 'github' | 'google' | 'oidc' | 'custom'
  enabled: boolean
  client_id: string
  has_client_secret: boolean
  issuer_url: string
  auth_url: string
  token_url: string
  userinfo_url: string
  redirect_url: string
  scopes: string[]
  username_claim: string
  email_claim: string
  allow_signup: boolean
  auto_link_by_email: boolean
  default_role: 'user' | 'admin'
  created_at: string
  updated_at: string
}

export interface UserOAuthIdentity {
  id: string
  user_id: string
  provider_id: string
  subject: string
  email: string
  username: string
  created_at: string
  updated_at: string
}

export interface FontFileInfo {
  name: string
  size: number
}

export interface WorkspaceCollection {
  id: string
  name: string
  description: string
  item_count: number
  itemCount?: number
  is_default: boolean
  isDefault?: boolean
  created_at?: string
}

export interface WebhookRoute {
  id: number
  code: string
  name: string | null
  path: string
  token: string
  verify_token: 'join' | 'header'
  users: string[]
  groups: string[]
  domains: string[]
  dmview: boolean
  ratelimit: string | null
  template: string | null
  allowed_templates: string[]
  force_template: boolean
  send_as_image: boolean
  image_style: string
  total_calls: number
  failed_calls: number
  created_at: string
  updated_at: string
  enabled: boolean
  description: string
  tags: string[]
  onebot_conn_ids: string[]
  extra_channel_ids: string[]
  workspace_id: string
  hmac_secret?: string
  has_hmac_secret?: boolean
}

export interface DeliveryJob {
  id: number
  route_code: string
  payload: string
  template_content?: string | null
  client_ip: string
  status: 'pending' | 'processing' | 'succeeded' | 'dead_letter'
  attempts: number
  max_attempts: number
  next_run_at: string
  last_error: string
  created_at: string
  updated_at: string
}

export interface DeliveryJobPage {
  total: number
  page: number
  page_size: number
  dead_count: number
  pending_count: number
  items: DeliveryJob[]
}

export interface NotificationChannel {
  id: string
  name: string
  kind: 'feishu' | 'dingtalk' | 'wecom' | 'discord' | 'telegram' | 'bark' | 'generic'
  enabled: boolean
  webhook_url: string
  has_secret: boolean
  extra_json: string
  workspace_id: string
  created_at: string
  updated_at: string
}

export interface MessageTemplate {
  id: number
  name: string
  description: string | null
  content: string
  created_at: string
  updated_at: string
}

export interface FieldMapItem {
  id: number
  raw_field: string
  mapped_field: string
}

export interface BlackWordItem {
  id: number
  word: string
  mapped: string
  match_type: '模糊' | '严格'
  created_at: string
}

export interface AuditLogItem {
  id: number
  route_code: string
  payload: string
  status: string
  message: string | null
  client_ip: string | null
  called_at: string
}

export interface AuditLogPage {
  total: number
  page: number
  page_size: number
  items: AuditLogItem[]
}

export interface OneBotEventSummary {
  time: string
  post_type: string
  sub_type?: string
  self_id?: string
  summary: string
}

export interface OneBotConnection {
  id: string
  name: string
  mode: 'ws_server' | 'ws_client' | 'http_post'
  enabled: boolean
  endpoint: string
  has_access_token: boolean
  has_secret: boolean
  is_default: boolean
  workspace_id: string
  heartbeat_interval: number
  reconnect_interval: number
  connected: boolean
  active_clients: number
  self_id: string
  nickname: string
  last_heartbeat: string | null
  last_error: string
  recent_events: OneBotEventSummary[]
  callback_path?: string
  created_at: string
  updated_at: string
}

export interface ListenerInfo {
  id: string
  addr: string
  role: 'primary' | 'webhook_only'
  source: 'config' | 'managed'
  enabled: boolean
  listening: boolean
  error?: string
}

export interface ListenersResponse {
  share_webhook_on_admin: boolean
  share_webhook_locked: boolean
  share_webhook_source?: 'config' | 'cli' | 'database' | 'forced' | 'unavailable'
  listeners: ListenerInfo[]
}

export interface CORSConfig {
  enabled: boolean
  apply_to_admin: boolean
  apply_to_webhook: boolean
  strict_origin_check: boolean
  allowed_origins: string[]
  allowed_methods: string[]
  allowed_headers: string[]
  expose_headers: string[]
  allow_credentials: boolean
  max_age_sec: number
}

export interface SystemSettings {
  runtime?: {
    configured_workers: number
    workers: number
    configured_connections: number
    connections: number
    max_body_bytes: number
    notification_timeout_ms: number
  }
  secure_mode: boolean
  nginx_mode: boolean
  font_en: string
  font_zh: string
  trusted_proxies: string
  delivery_retries: number
  retry_backoff_ms: number
  prune_interval_min: number
  succeeded_job_retention_days: number
  log_retention_days: number
  log_max_rows: number
  db_driver: string
  encryption_enabled: boolean
  metrics_token_configured: boolean
}

export interface DashboardStats {
  route_count: number
  enabled_routes: number
  total_calls: number
  failed_calls: number
  success_rate: number
  trend: Array<{ time: string; total: number; success: number; failed: number }>
  top_routes: Array<{
    code: string
    name: string
    workspace_id: string
    total_calls: number
    failed_calls: number
    enabled: boolean
  }>
  recent_logs: AuditLogItem[]
  onebot_online: number
  onebot_total: number
  active_webhook_ports: number
  share_webhook_primary: boolean
}

export interface DetailSection {
  id: string
  title: string
  kind: 'kv_grid' | 'progress_bars' | 'badge_list' | 'table' | 'alert'
  data: unknown
}

export interface TaskProgressItem {
  id: string
  title: string
  status: 'running' | 'completed' | 'failed'
  total: number
  done: number
  succeeded: number
  failed: number
  error?: string | null
}

export interface FieldOption {
  label: string
  value: string
}

export interface FieldHint {
  name: string
  label: string
  description?: string
  input_type:
    | 'text'
    | 'password'
    | 'number'
    | 'boolean'
    | 'select'
    | 'textarea'
    | 'tags'
    | 'time'
    | 'cron'
    | 'json'
  required?: boolean
  default?: unknown
  placeholder?: string
  options?: FieldOption[]
  min_value?: number
  max_value?: number
  group?: string
}

export interface SettingsSectionSpec {
  id: string
  title: string
  description?: string
  fields: FieldHint[]
}
