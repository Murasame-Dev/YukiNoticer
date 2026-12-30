import { API_ENDPOINTS as api, DEFAULT_AUTH_WALLPAPERS, DEFAULT_SITE_SETTINGS } from '@/config'
import type { AuditLogItem, DeliveryJob, WebhookRoute } from '@/types'
import {
  blackwords, bots, channels, cors, dashboard, jobs, logs, mapwords, members, passkey,
  ports, routes, site, system, templates, workspaces,
} from './data'

const json = (data: unknown) => Response.json(data)
const ok = () => json({ ok: true, demo: true })
function unavailable() {
  const detail = site.locale === 'zh-CN'
    ? '演示模式不执行此操作，请连接真实后端。'
    : 'This action requires a real backend and is disabled in demo mode.'
  return Response.json({ detail }, { status: 501 })
}

function page<T extends AuditLogItem | DeliveryJob>(rows: T[], query: URLSearchParams) {
  const page = Math.max(1, Number(query.get('page')) || 1)
  const page_size = Math.max(1, Number(query.get('page_size')) || 20)
  const status = query.get('status'), route = query.get('route_code')
  const search = query.get('search')?.toLowerCase()
  const filtered = rows.filter((r) =>
    (!status || r.status === status) && (!route || r.route_code === route) &&
    (!search || [r.route_code, r.payload, r.client_ip, 'message' in r ? r.message : r.last_error]
      .join(' ').toLowerCase().includes(search)),
  )
  const items = filtered.slice((page - 1) * page_size, page * page_size)
  return { items, total: filtered.length, page, page_size }
}

function read(path: string, query: URLSearchParams) {
  switch (path) {
    case api.bootstrap:
      return json({ initialized: true, allowRegistration: false, passkeyEnabled: false, oauthProviders: [] })
    case api.me: return json({ user: members[0] })
    case api.passkeyCredentials: return json({ enabled: false, credentials: [], rpId: '', userId: '' })
    case api.oauthIdentities: return json({ providers: [], identities: [] })
    case api.publicSite:
    case api.siteSettings: return json(site)
    case api.stats: return json(dashboard(query.get('period')))
    case api.workspaces: {
      const items = [...routes, ...bots, ...channels]
      return json(workspaces.map((ws) => ({
        ...ws, item_count: items.filter((item) => item.workspace_id === ws.id).length,
      })))
    }
    case api.routes: return json(routes)
    case api.channels: return json(channels)
    case api.onebot: return json(bots)
    case api.templates: return json(templates)
    case api.mapwords: return json(mapwords)
    case api.blackwords: return json(blackwords)
    case api.logs: return json(page(logs, query))
    case api.jobs: return json({
      ...page(jobs, query),
      dead_count: jobs.filter((j) => j.status === 'dead_letter').length,
      pending_count: jobs.filter((j) => j.status === 'pending').length,
    })
    case api.members: return json(members)
    case api.listeners: return json(ports)
    case api.systemSettings: return json(system)
    case api.corsSettings: return json(cors)
    case api.passkeySettings: return json(passkey)
    case api.wallpapers: return json(site.authWallpapers)
    case api.oauthSettings:
    case api.fonts:
    case api.fontFiles: return json([])
    default: return unavailable()
  }
}

let sequence = 3000

// Requests are handled entirely within this module. Unsupported actions never fall back to fetch.
export function demoRequest(url: string, init: RequestInit): Response {
  const { pathname: path, searchParams } = new URL(url, location.origin)
  const method = init.method?.toUpperCase() || 'GET'
  if (method === 'GET') return read(path, searchParams)
  if (path === api.login && method === 'POST') return json({ user: members[0] })
  if (path === api.logout && method === 'POST') return ok()
  if (init.body instanceof FormData) return unavailable()
  const body = typeof init.body === 'string' ? JSON.parse(init.body) : {}
  const now = new Date().toISOString()
  const parts = path.split('/')
  const id = decodeURIComponent(parts[3] ?? '')
  if (method === 'POST') {
    switch (path) {
      case api.workspaces: {
        const ws = { id: `ws-${++sequence}`, name: body.name, description: body.description,
          item_count: 0, is_default: !!body.isDefault, created_at: now }
        if (ws.is_default) workspaces.forEach((w) => { w.is_default = false })
        workspaces.push(ws)
        return json(ws)
      }
      case api.routes: {
        const route: WebhookRoute = {
          ...body, id: ++sequence, enabled: true, token: 'demo-token', hmac_secret: '',
          total_calls: 0, failed_calls: 0, template: null, tags: [], created_at: now, updated_at: now,
        }
        routes.unshift(route)
        return json(route)
      }
      case api.templates:
        templates.push({ id: ++sequence, name: body.name, description: body.description,
          content: body.content, created_at: now, updated_at: now })
        return ok()
      case `${api.templates}/preview`: {
        const values = { ...body.payload, _code: body.code, _time: now, _index: 1 }
        const rendered = String(body.content).replace(/\{([\w.]+)\}/g, (_, key: string) =>
          String(key.split('.').reduce((obj, k) => obj?.[k], values) ?? ''),
        )
        return json({ rendered })
      }
      case api.mapwords:
        mapwords.push({ id: ++sequence, raw_field: body.raw, mapped_field: body.mapped })
        return ok()
      case api.blackwords:
        blackwords.push({ id: ++sequence, word: body.word, mapped: body.mapped, match_type: body.match_type, created_at: now })
        return ok()
      case api.brandReset:
        site.logoUrl = DEFAULT_SITE_SETTINGS.logoUrl
        return json({ logoUrl: site.logoUrl })
      case api.wallpapersReset:
        site.authWallpapers = structuredClone(DEFAULT_AUTH_WALLPAPERS)
        return json(site.authWallpapers)
    }
    if (parts[4] === 'replay') {
      if (parts[2] === 'jobs') {
        const job = jobs.find((j) => j.id === Number(id))
        if (!job) return unavailable()
        Object.assign(job, { status: 'pending', attempts: 0, last_error: '', next_run_at: now, updated_at: now })
        return json({ job_id: job.id })
      }
      const log = parts[2] === 'logs' && logs.find((l) => l.id === Number(id))
      if (log) {
        jobs.unshift({ id: ++sequence, route_code: log.route_code, payload: log.payload,
          client_ip: 'demo', status: 'pending', attempts: 0, max_attempts: system.delivery_retries + 1,
          last_error: '', next_run_at: now, created_at: now, updated_at: now })
        return json({ job_id: sequence })
      }
    }
    if (parts[2] === 'routes' && parts[4] === 'test') {
      const route = routes.find((r) => r.code === id)
      if (!route) return unavailable()
      route.total_calls++
      logs.unshift({ id: ++sequence, route_code: id, payload: JSON.stringify(body.payload),
        status: 'success', message: 'Demo · simulated delivery', client_ip: '127.0.0.1', called_at: now })
      return json({ demo: true, sent: false, route_code: id, payload: body.payload })
    }
  }
  if (method === 'PATCH' || method === 'PUT') {
    switch (path) {
      case api.siteSettings: return json(Object.assign(site, body))
      case api.systemSettings: return json(Object.assign(system, body))
      case api.corsSettings: return json(Object.assign(cors, body))
      case api.wallpapers: return json(Object.assign(site.authWallpapers, body))
      case api.listenersPrimary:
        ports.share_webhook_source = 'database'
        ports.share_webhook_on_admin = !!body.share_webhook_on_admin
        return json(ports)
    }
    if (parts[2] === 'routes') {
      const route = routes.find((r) => r.code === id)
      if (route) return json(Object.assign(route, body, { token: route.token, hmac_secret: '', updated_at: now }))
    }
    if (parts[2] === 'templates') {
      const tpl = templates.find((t) => t.name === id)
      if (tpl) return json(Object.assign(tpl, body, { updated_at: now }))
    }
  }
  if (method === 'DELETE') {
    switch (parts[2]) {
      case 'routes': return remove(routes, (r) => r.code === id)
      case 'templates': return remove(templates, (t) => t.name === id)
      case 'mapwords': return remove(mapwords, (m) => m.raw_field === id)
      case 'blackwords': return remove(blackwords, (w) => w.word === id)
      case 'jobs': return remove(jobs, (j) => j.id === Number(id))
    }
  }
  return unavailable()
}

function remove<T>(items: T[], match: (item: T) => boolean) {
  const index = items.findIndex(match)
  if (index < 0) return unavailable()
  items.splice(index, 1)
  return ok()
}
