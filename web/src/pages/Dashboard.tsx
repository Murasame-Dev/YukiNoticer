import { useCallback, useEffect, useState } from 'react'
import { Area, AreaChart, CartesianGrid, XAxis, YAxis } from 'recharts'
import {
  ActivityIcon,
  BotIcon,
  RadioIcon,
  RefreshCwIcon,
  WebhookIcon,
} from 'lucide-react'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import {
  Card,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from '@/components/ui/card'
import {
  ChartContainer,
  ChartTooltip,
  ChartTooltipContent,
  type ChartConfig,
} from '@/components/ui/chart'
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from '@/components/ui/table'
import { Tabs, TabsContent, TabsList, TabsTrigger } from '@/components/ui/tabs'
import { ToggleGroup, ToggleGroupItem } from '@/components/ui/toggle-group'
import { HighlightedCodeBlock } from '@/components/common/HighlightedCodeBlock'
import { PageHeader } from '@/components/common/PageHeader'
import { StatCard } from '@/components/common/StatCard'
import { API_ENDPOINTS } from '@/config'
import { useI18n } from '@/i18n'
import { apiFetch } from '@/lib/api'
import { formatCompact, formatDateTime, formatPercent } from '@/lib/format'
import type { DashboardStats } from '@/types'

const EMPTY_STATS: DashboardStats = {
  route_count: 0,
  enabled_routes: 0,
  total_calls: 0,
  failed_calls: 0,
  success_rate: 100,
  trend: [],
  top_routes: [],
  recent_logs: [],
  onebot_online: 0,
  onebot_total: 0,
  active_webhook_ports: 1,
  share_webhook_primary: true,
}

export function DashboardPage() {
  const { locale, t } = useI18n()
  const [period, setPeriod] = useState<'24' | '168' | '720'>('24')
  const [stats, setStats] = useState<DashboardStats>(EMPTY_STATS)
  const [loading, setLoading] = useState(true)

  const load = useCallback(async (p: string) => {
    setLoading(true)
    try {
      const data = await apiFetch<DashboardStats>(`${API_ENDPOINTS.stats}?period=${p}`)
      setStats(data)
    } catch {
      // handled gracefully
    } finally {
      setLoading(false)
    }
  }, [])

  useEffect(() => {
    void load(period)
  }, [load, period])

  const chartConfig = {
    success: { label: t('status.ok'), color: 'var(--chart-2)' },
    failed: { label: t('status.error'), color: 'var(--chart-1)' },
  } satisfies ChartConfig

  const origin = typeof window !== 'undefined' ? window.location.origin : 'http://127.0.0.1:8080'
  const curlJoin = `curl -X POST "${origin}/webhook/<path>?token=<token>" \\
  -H "Content-Type: application/json" \\
  -d '{"title":"Deploy Done","service":"api","env":"prod"}'`

  const curlHeader = `curl -X POST "${origin}/webhook/<path>" \\
  -H "Content-Type: application/json" \\
  -H "Token: <token>" \\
  -d '{"_template":"alert","title":"CPU High","value":"92%"}'`

  return (
    <div className="flex flex-col gap-6">
      <PageHeader
        title={t('nav.dashboard')}
        description={__YUKI_DEMO__ ? t('demo.hint') : undefined}
        actions={
          <>
            <ToggleGroup
              type="single"
              value={period}
              onValueChange={(v) => {
                if (v === '24' || v === '168' || v === '720') {
                  setPeriod(v)
                }
              }}
              variant="outline"
              size="sm"
            >
              <ToggleGroupItem value="24">24H</ToggleGroupItem>
              <ToggleGroupItem value="168">7D</ToggleGroupItem>
              <ToggleGroupItem value="720">30D</ToggleGroupItem>
            </ToggleGroup>
            <Button variant="outline" size="sm" onClick={() => void load(period)}>
              <RefreshCwIcon data-icon="inline-start" />
              {t('common.refresh')}
            </Button>
          </>
        }
      />

      <div className="grid gap-4 sm:grid-cols-2 lg:grid-cols-4">
        <StatCard
          title={t('dashboard.kpiRoutes')}
          icon={WebhookIcon}
          value={stats.route_count}
          loading={loading}
          subtitle={t('dashboard.kpiEnabledRoutes', { count: stats.enabled_routes })}
        />
        <StatCard
          title={t('dashboard.kpiCalls')}
          icon={ActivityIcon}
          value={stats.total_calls}
          loading={loading}
          subtitle={t('dashboard.kpiSuccessRate', { rate: formatPercent(stats.success_rate) })}
        />
        <StatCard
          title={t('dashboard.kpiOneBot')}
          icon={BotIcon}
          valueText={`${stats.onebot_online} / ${stats.onebot_total}`}
          loading={loading}
          subtitle={t('dashboard.kpiOneBotSub')}
        />
        <StatCard
          title={t('dashboard.kpiPorts')}
          icon={RadioIcon}
          value={stats.active_webhook_ports}
          loading={loading}
          subtitle={
            stats.share_webhook_primary
              ? t('dashboard.kpiPortsShared')
              : t('dashboard.kpiPortsIsolated')
          }
        />
      </div>

      <div className="grid gap-4 lg:grid-cols-3">
        <Card className="lg:col-span-2">
          <CardHeader>
            <CardTitle>{t('dashboard.trendTitle')}</CardTitle>
            <CardDescription>{t('dashboard.trendDesc')}</CardDescription>
          </CardHeader>
          <CardContent>
            <ChartContainer config={chartConfig} className="h-64 w-full">
              <AreaChart data={stats.trend}>
                <CartesianGrid vertical={false} />
                <XAxis dataKey="time" tickLine={false} axisLine={false} tickMargin={8} />
                <YAxis tickLine={false} axisLine={false} width={36} allowDecimals={false} />
                <ChartTooltip content={<ChartTooltipContent />} />
                <Area
                  type="monotone"
                  dataKey="success"
                  stackId="1"
                  stroke="var(--color-success)"
                  fill="var(--color-success)"
                  fillOpacity={0.22}
                  strokeWidth={2}
                />
                <Area
                  type="monotone"
                  dataKey="failed"
                  stackId="1"
                  stroke="var(--color-failed)"
                  fill="var(--color-failed)"
                  fillOpacity={0.2}
                  strokeWidth={2}
                />
              </AreaChart>
            </ChartContainer>
          </CardContent>
        </Card>

        <Card>
          <CardHeader>
            <CardTitle>{t('dashboard.topTitle')}</CardTitle>
            <CardDescription>{t('dashboard.topDesc')}</CardDescription>
          </CardHeader>
          <CardContent className="overflow-x-auto">
            <Table>
              <TableHeader>
                <TableRow>
                  <TableHead>{t('routes.colCode')}</TableHead>
                  <TableHead className="text-right">{t('dashboard.colCalls')}</TableHead>
                  <TableHead className="text-right">{t('common.status')}</TableHead>
                </TableRow>
              </TableHeader>
              <TableBody>
                {stats.top_routes.length === 0 ? (
                  <TableRow>
                    <TableCell colSpan={3} className="text-center text-sm text-muted-foreground">
                      {t('dashboard.emptyRoutes')}
                    </TableCell>
                  </TableRow>
                ) : (
                  stats.top_routes.map((r) => (
                    <TableRow key={r.code}>
                      <TableCell>
                        <div className="flex min-w-0 flex-col">
                          <span className="max-w-36 truncate font-medium">{r.name}</span>
                          <span className="max-w-36 truncate font-mono text-xs text-muted-foreground">
                            {r.code}
                          </span>
                        </div>
                      </TableCell>
                      <TableCell className="text-right tabular-nums">
                        {formatCompact(r.total_calls)}
                      </TableCell>
                      <TableCell className="text-right">
                        <Badge variant={r.enabled ? 'success' : 'outline'}>
                          {r.enabled ? t('common.enabled') : t('common.disabled')}
                        </Badge>
                      </TableCell>
                    </TableRow>
                  ))
                )}
              </TableBody>
            </Table>
          </CardContent>
        </Card>
      </div>

      <div className="grid gap-4 lg:grid-cols-2">
        <Card>
          <CardHeader>
            <CardTitle>{t('dashboard.recentLogsTitle')}</CardTitle>
            <CardDescription>{t('dashboard.recentLogsDesc')}</CardDescription>
          </CardHeader>
          <CardContent className="overflow-x-auto">
            <Table>
              <TableHeader>
                <TableRow>
                  <TableHead>{t('logs.colTime')}</TableHead>
                  <TableHead>{t('routes.colCode')}</TableHead>
                  <TableHead>{t('common.status')}</TableHead>
                  <TableHead>{t('logs.colIp')}</TableHead>
                </TableRow>
              </TableHeader>
              <TableBody>
                {stats.recent_logs.length === 0 ? (
                  <TableRow>
                    <TableCell colSpan={4} className="text-center text-sm text-muted-foreground">
                      {t('logs.emptyTitle')}
                    </TableCell>
                  </TableRow>
                ) : (
                  stats.recent_logs.slice(0, 6).map((log) => (
                    <TableRow key={log.id}>
                      <TableCell className="text-xs text-muted-foreground tabular-nums">
                        {formatDateTime(log.called_at, locale)}
                      </TableCell>
                      <TableCell className="font-mono text-xs">{log.route_code}</TableCell>
                      <TableCell>
                        <Badge
                          variant={
                            log.status === 'success'
                              ? 'success'
                              : log.status === 'partial'
                                ? 'warning'
                                : 'destructive'
                          }
                        >
                          {log.status}
                        </Badge>
                      </TableCell>
                      <TableCell className="font-mono text-xs text-muted-foreground">
                        {log.client_ip || '—'}
                      </TableCell>
                    </TableRow>
                  ))
                )}
              </TableBody>
            </Table>
          </CardContent>
        </Card>

        <Card>
          <CardHeader>
            <CardTitle>{t('dashboard.quickStartTitle')}</CardTitle>
            <CardDescription>{t('dashboard.quickStartDesc')}</CardDescription>
          </CardHeader>
          <CardContent>
            <Tabs defaultValue="join" className="flex flex-col gap-3">
              <TabsList>
                <TabsTrigger value="join">{t('routes.verifyJoin')}</TabsTrigger>
                <TabsTrigger value="header">{t('routes.verifyHeader')}</TabsTrigger>
              </TabsList>
              <TabsContent value="join">
                <HighlightedCodeBlock title="cURL (Query Token)" language="bash" code={curlJoin} wrap />
              </TabsContent>
              <TabsContent value="header">
                <HighlightedCodeBlock title="cURL (Header Token)" language="bash" code={curlHeader} wrap />
              </TabsContent>
            </Tabs>
          </CardContent>
        </Card>
      </div>
    </div>
  )
}
