import {
  BellRingIcon,
  FileCode2Icon,
  LayoutDashboardIcon,
  ScrollTextIcon,
  SettingsIcon,
  UsersIcon,
  WebhookIcon,
  type LucideIcon,
} from 'lucide-react'
import type { TranslateFn, TranslationKey } from '@/i18n'
import type {
  AuthWallpapersConfig,
  Locale,
  OverlayPosition,
  SiteSettings,
  WallpaperItem,
  WorkspaceCollection,
} from '@/types'

const rawLocale = String(import.meta.env.VITE_DEFAULT_LOCALE ?? 'zh-CN')

export const APP_CONFIG = {
  name: String(import.meta.env.VITE_APP_NAME || 'YukiNoticer'),
  favicon: '/favicon.svg',
  logo: '/brand-logo.svg',
  locale: (rawLocale === 'en-US' ? 'en-US' : 'zh-CN') as Locale,
  authMode: __YUKI_DEMO__ ? 'demo' as const : 'api' as const,
  defaultTheme: 'system' as 'system' | 'light' | 'dark',
  allowRegistration: false,
  toastPosition: 'bottom-right' as OverlayPosition,
  loadingBar: {
    routePulseMs: 260,
  },
  mobileNav: {
    maxVisibleCompact: 3,
    maxVisibleWide: 4,
    wideBreakpointPx: 390,
  },
} as const

export const OVERLAY_POSITION_OPTIONS: ReadonlyArray<{
  value: OverlayPosition
  labelKey: TranslationKey
}> = [
  { value: 'top-left', labelKey: 'position.top-left' },
  { value: 'top-center', labelKey: 'position.top-center' },
  { value: 'top-right', labelKey: 'position.top-right' },
  { value: 'bottom-left', labelKey: 'position.bottom-left' },
  { value: 'bottom-center', labelKey: 'position.bottom-center' },
  { value: 'bottom-right', labelKey: 'position.bottom-right' },
]

export const API_ENDPOINTS = {
  publicSite: '/api/public/site',
  bootstrap: '/api/auth/bootstrap',
  me: '/api/auth/me',
  login: '/api/auth/login',
  register: '/api/auth/register',
  setup: '/api/auth/setup',
  password: '/api/auth/password',
  logout: '/api/auth/logout',
  passkeyLoginOptions: '/api/auth/passkey/login/options',
  passkeyLoginVerify: '/api/auth/passkey/login/verify',
  passkeyCredentials: '/api/auth/passkey/credentials',
  passkeyRegisterOptions: '/api/auth/passkey/register/options',
  passkeyRegisterVerify: '/api/auth/passkey/register/verify',
  oauthIdentities: '/api/auth/oauth/identities',
  oauthBase: '/api/auth/oauth',
  passkeySettings: '/api/settings/auth/passkey',
  oauthSettings: '/api/settings/auth/oauth',
  oauthDiscover: '/api/settings/auth/oauth/discover',
  brandUpload: '/api/settings/brand/upload',
  brandReset: '/api/settings/brand/reset',
  stats: '/api/stats',
  workspaces: '/api/workspaces',
  routes: '/api/routes',
  templates: '/api/templates',
  mapwords: '/api/mapwords',
  blackwords: '/api/blackwords',
  logs: '/api/logs',
  logsPrune: '/api/logs/prune',
  jobs: '/api/jobs',
  channels: '/api/channels',
  onebot: '/api/onebot/connections',
  fonts: '/api/system/fonts',
  fontFiles: '/api/system/fonts/files',
  fontUpload: '/api/system/fonts/upload',
  fontPreview: '/api/system/fonts/preview',
  siteSettings: '/api/settings/site',
  systemSettings: '/api/settings/system',
  corsSettings: '/api/settings/cors',
  wallpapers: '/api/settings/wallpapers',
  wallpapersUpload: '/api/settings/wallpapers/upload',
  wallpapersReset: '/api/settings/wallpapers/reset',
  listeners: '/api/listeners',
  listenersPrimary: '/api/listeners/primary',
  members: '/api/members',
} as const

export const DEFAULT_WALLPAPER_ITEM: WallpaperItem = {
  id: 'default',
  url: '/wallpapers/default-auth.jpg',
  label: 'Default Wallpaper',
  builtin: true,
  source: 'builtin',
}

export const DEFAULT_AUTH_WALLPAPERS: AuthWallpapersConfig = {
  items: [DEFAULT_WALLPAPER_ITEM],
  rotationEnabled: true,
  intervalSeconds: 8,
  order: 'sequential',
  blurStrength: 24,
}

export const DEFAULT_SITE_SETTINGS: SiteSettings = {
  siteName: APP_CONFIG.name,
  logoUrl: APP_CONFIG.logo,
  allowRegistration: APP_CONFIG.allowRegistration,
  toastPosition: APP_CONFIG.toastPosition,
  locale: APP_CONFIG.locale,
  authWallpapers: DEFAULT_AUTH_WALLPAPERS,
}

export const AUTH_ROUTES = {
  login: '/login',
  register: '/register',
  recovery: '/recovery',
  setup: '/setup',
} as const

export interface NavSubPageConfig {
  hash: string
  labelKey: TranslationKey
  aliases?: readonly string[]
  keywords?: string[]
}

export interface NavItemConfig {
  to: string
  labelKey: TranslationKey
  shortLabelKey?: TranslationKey
  mobilePin?: boolean
  icon: LucideIcon
  end?: boolean
  adminOnly?: boolean
  keywords?: string[]
  subPages?: readonly NavSubPageConfig[]
}

export interface NavGroupConfig {
  id: string
  labelKey: TranslationKey
  adminOnly?: boolean
  items: NavItemConfig[]
}

export const NAV_GROUPS: NavGroupConfig[] = [
  {
    id: 'workspace',
    labelKey: 'nav.group.workspace',
    adminOnly: true,
    items: [
      {
        to: '/',
        labelKey: 'nav.dashboard',
        shortLabelKey: 'nav.dashboard.short',
        mobilePin: true,
        icon: LayoutDashboardIcon,
        end: true,
        keywords: ['dashboard', 'home', 'overview', 'stats', '仪表盘', '概览'],
      },
      {
        to: '/routes',
        labelKey: 'nav.routes',
        shortLabelKey: 'nav.routes.short',
        mobilePin: true,
        icon: WebhookIcon,
        keywords: ['routes', 'webhook', 'hook', '路由', '收信'],
      },
      {
        to: '/channels',
        labelKey: 'nav.channels',
        shortLabelKey: 'nav.channels.short',
        mobilePin: true,
        icon: BellRingIcon,
        keywords: ['channels', 'onebot', 'v11', 'ws', 'websocket', 'http', 'qq', 'bot', 'feishu', 'lark', 'telegram', 'dingtalk', 'wecom', 'discord', 'bark', 'webhook', '通知', '渠道'],
        subPages: [
          { hash: 'overview', aliases: ['channels'], labelKey: 'channels.tabOverview', keywords: ['overview', 'all', 'summary', '总览'] },
          { hash: 'onebot', labelKey: 'channels.platformOneBot', keywords: ['onebot', 'qq', 'ws'] },
          { hash: 'feishu', labelKey: 'onebot.kindFeishu', keywords: ['feishu', 'lark', '飞书'] },
          { hash: 'telegram', labelKey: 'onebot.kindTelegram', keywords: ['telegram', 'tg'] },
          { hash: 'dingtalk', labelKey: 'onebot.kindDingtalk', keywords: ['dingtalk', '钉钉'] },
          { hash: 'wecom', labelKey: 'onebot.kindWecom', keywords: ['wecom', '企业微信'] },
          { hash: 'discord', labelKey: 'onebot.kindDiscord', keywords: ['discord'] },
          { hash: 'bark', labelKey: 'onebot.kindBark', keywords: ['bark', 'ios'] },
          { hash: 'generic', labelKey: 'onebot.kindGeneric', keywords: ['generic', 'webhook', '通用'] },
        ],
      },
      {
        to: '/templates',
        labelKey: 'nav.templates',
        shortLabelKey: 'nav.templates.short',
        icon: FileCode2Icon,
        keywords: ['templates', 'mapwords', 'blackwords', '模板', '映射', '黑名单'],
        subPages: [
          { hash: 'templates', labelKey: 'tpl.tabTemplates', keywords: ['template', '模板'] },
          { hash: 'mapwords', labelKey: 'tpl.tabMapwords', keywords: ['map', 'field', '映射'] },
          { hash: 'blackwords', labelKey: 'tpl.tabBlackwords', keywords: ['blackword', 'filter', '黑名单'] },
        ],
      },
      {
        to: '/logs',
        labelKey: 'nav.logs',
        shortLabelKey: 'nav.logs.short',
        mobilePin: true,
        icon: ScrollTextIcon,
        keywords: ['logs', 'audit', 'history', 'deadletter', 'queue', '日志', '审计', '死信'],
        subPages: [
          { hash: 'logs', labelKey: 'logs.tabLogs', keywords: ['logs', 'audit', '日志'] },
          { hash: 'deadletter', labelKey: 'logs.tabDeadLetter', keywords: ['deadletter', 'queue', 'retry', '死信', '队列'] },
        ],
      },
    ],
  },
  {
    id: 'admin',
    labelKey: 'nav.group.admin',
    adminOnly: true,
    items: [
      {
        to: '/admin/members',
        labelKey: 'nav.members',
        shortLabelKey: 'nav.members.short',
        icon: UsersIcon,
        adminOnly: true,
        keywords: ['members', 'users', 'team', '成员', '用户'],
      },
      {
        to: '/admin/settings',
        labelKey: 'nav.settings',
        shortLabelKey: 'nav.settings.short',
        icon: SettingsIcon,
        adminOnly: true,
        keywords: ['settings', 'cors', 'ports', 'wallpaper', '设置', '跨域', '端口'],
        subPages: [
          { hash: 'general', labelKey: 'settings.tabGeneral', keywords: ['general', 'site', 'font', 'logo', '基础'] },
          { hash: 'auth', labelKey: 'settings.tabAuth', keywords: ['passkey', 'webauthn', 'oauth', 'oidc', 'github', 'google', 'sso', '登录', '认证'] },
          { hash: 'security', labelKey: 'settings.tabSecurity', keywords: ['cors', 'security', 'nginx', '安全', '跨域'] },
          { hash: 'listeners', labelKey: 'settings.tabListeners', keywords: ['ports', 'listen', 'webhook', '端口'] },
          { hash: 'wallpaper', labelKey: 'settings.tabWallpaper', keywords: ['wallpaper', 'blur', '壁纸'] },
        ],
      },
    ],
  },
]

// A workspace always opens its routes. On other pages, workspace is just a filter.
export function workspaceRoute(id: string): string {
  return `/routes?workspace=${encodeURIComponent(id)}`
}

export function activeWorkspaceId(pathname: string, search: string): string | null {
  if (pathname !== '/routes') return null
  const id = new URLSearchParams(search).get('workspace')
  return id && id !== 'all' ? id : null
}

export function isNavItemActive(
  item: NavItemConfig,
  pathname: string,
  currentWorkspaceId: string | null,
): boolean {
  if (item.to === '/routes' && currentWorkspaceId) return false
  return item.end
    ? pathname === item.to
    : pathname === item.to || pathname.startsWith(`${item.to}/`)
}

export function resolveRouteTitle(
  pathname: string,
  search = '',
  workspaces: WorkspaceCollection[] = [],
  t: TranslateFn,
): string {
  if ((pathname === '/routes' || pathname === '/channels') && search) {
    const params = new URLSearchParams(search)
    const workspaceId = params.get('workspace')
    if (workspaceId) {
      const ws = workspaces.find((item) => item.id === workspaceId)
      if (ws) {
        const base = pathname === '/channels' ? t('nav.channels') : t('nav.routes')
        return `${base} · ${ws.name}`
      }
    }
  }

  for (const group of NAV_GROUPS) {
    for (const item of group.items) {
      if (
        item.end
          ? pathname === item.to
          : pathname === item.to || pathname.startsWith(`${item.to}/`)
      ) {
        return t(item.labelKey)
      }
    }
  }

  return t('nav.console')
}

export function resolveRouteSubTitle(
  pathname: string,
  hash = '',
  t: TranslateFn,
): string | null {
  const raw = hash.replace(/^#/, '').trim()
  if (!raw) return null
  let normalized = raw
  try {
    normalized = decodeURIComponent(raw)
  } catch {
    normalized = raw
  }

  for (const group of NAV_GROUPS) {
    for (const item of group.items) {
      const matchedRoute = item.end
        ? pathname === item.to
        : pathname === item.to || pathname.startsWith(`${item.to}/`)
      if (!matchedRoute || !item.subPages?.length) continue

      const sub = item.subPages.find(
        (entry) => entry.hash === normalized || entry.aliases?.includes(normalized),
      )
      return sub ? t(sub.labelKey) : null
    }
  }

  return null
}
