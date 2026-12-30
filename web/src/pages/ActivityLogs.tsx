import { useCallback, useEffect, useState } from 'react'
import {
  ChevronLeftIcon,
  ChevronRightIcon,
  EyeIcon,
  RefreshCwIcon,
  RotateCcwIcon,
  SearchIcon,
  Trash2Icon,
} from 'lucide-react'
import { toast } from 'sonner'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card'
import { Combobox } from '@/components/ui/combobox'
import { Empty, EmptyDescription, EmptyHeader, EmptyTitle } from '@/components/ui/empty'
import { InputGroup, InputGroupAddon, InputGroupInput } from '@/components/ui/input-group'
import {
  Sheet,
  SheetContent,
  SheetDescription,
  SheetFooter,
  SheetHeader,
  SheetTitle,
} from '@/components/ui/sheet'
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from '@/components/ui/table'
import { Tabs, TabsContent, TabsList, TabsTrigger } from '@/components/ui/tabs'
import { DetailSections } from '@/components/common/DetailSections'
import { HighlightedCodeBlock } from '@/components/common/HighlightedCodeBlock'
import { PageHeader } from '@/components/common/PageHeader'
import { API_ENDPOINTS } from '@/config'
import { useAuth } from '@/context/auth'
import { useHashTab } from '@/hooks/use-hash-tab'
import { useI18n } from '@/i18n'
import { apiFetch } from '@/lib/api'
import { formatDateTime } from '@/lib/format'
import type {
  AuditLogItem,
  AuditLogPage,
  DeliveryJob,
  DeliveryJobPage,
  WebhookRoute,
} from '@/types'

const LOG_TABS = ['logs', 'deadletter'] as const

function statusVariant(status: string): 'success' | 'warning' | 'destructive' | 'outline' {
  if (status === 'success' || status === 'succeeded') return 'success'
  if (status === 'partial' || status === 'pending' || status === 'processing') return 'warning'
  if (
    status === 'failed' ||
    status === 'dead_letter' ||
    status === '400' ||
    status === '403' ||
    status === '404' ||
    status === '429' ||
    status === '503'
  ) {
    return 'destructive'
  }
  return 'outline'
}

function prettyJSON(raw: string): string {
  try {
    return JSON.stringify(JSON.parse(raw), null, 2)
  } catch {
    return raw
  }
}

export function ActivityLogsPage() {
  const { user } = useAuth()
  const { locale, t } = useI18n()
  const [activeTab, setActiveTab] = useHashTab(LOG_TABS, 'logs')
  const isAdmin = user?.role === 'root' || user?.role === 'admin'

  const [data, setData] = useState<AuditLogPage>({ total: 0, page: 1, page_size: 20, items: [] })
  const [jobsData, setJobsData] = useState<DeliveryJobPage>({
    total: 0,
    page: 1,
    page_size: 20,
    dead_count: 0,
    pending_count: 0,
    items: [],
  })
  const [routes, setRoutes] = useState<WebhookRoute[]>([])
  const [page, setPage] = useState(1)
  const [jobPage, setJobPage] = useState(1)
  const [search, setSearch] = useState('')
  const [routeFilter, setRouteFilter] = useState('all')
  const [statusFilter, setStatusFilter] = useState('all')
  const [jobStatusFilter, setJobStatusFilter] = useState('dead_letter')
  const [selected, setSelected] = useState<AuditLogItem | null>(null)
  const [selectedJob, setSelectedJob] = useState<DeliveryJob | null>(null)

  const loadLogs = useCallback(async () => {
    const params = new URLSearchParams({ page: String(page), page_size: '20' })
    if (routeFilter !== 'all') params.set('route_code', routeFilter)
    if (statusFilter !== 'all') params.set('status', statusFilter)
    if (search.trim()) params.set('search', search.trim())
    const res = await apiFetch<AuditLogPage>(`${API_ENDPOINTS.logs}?${params.toString()}`)
    setData(res)
  }, [page, routeFilter, statusFilter, search])

  const loadJobs = useCallback(async () => {
    const params = new URLSearchParams({ page: String(jobPage), page_size: '20' })
    if (jobStatusFilter !== 'all') params.set('status', jobStatusFilter)
    const res = await apiFetch<DeliveryJobPage>(`${API_ENDPOINTS.jobs}?${params.toString()}`)
    setJobsData(res)
  }, [jobPage, jobStatusFilter])

  useEffect(() => {
    void loadLogs()
  }, [loadLogs])

  useEffect(() => {
    void loadJobs()
  }, [loadJobs])

  useEffect(() => {
    void apiFetch<WebhookRoute[]>(API_ENDPOINTS.routes, { skipLoadingBar: true })
      .then(setRoutes)
      .catch(() => undefined)
  }, [])

  const handleReplayLog = async (logId: number) => {
    try {
      const res = await apiFetch<{ job_id: number }>(`${API_ENDPOINTS.logs}/${logId}/replay`, {
        method: 'POST',
      })
      toast.success(t('logs.replayedToast', { id: res.job_id }))
      void loadJobs()
    } catch (err) {
      toast.error(err instanceof Error ? err.message : t('common.saveFailed'))
    }
  }

  const handleReplayJob = async (jobId: number) => {
    try {
      await apiFetch(`${API_ENDPOINTS.jobs}/${jobId}/replay`, { method: 'POST' })
      toast.success(t('logs.replayedToast', { id: jobId }))
      setSelectedJob((prev) =>
        prev && prev.id === jobId ? { ...prev, status: 'pending', last_error: '' } : prev,
      )
      void loadJobs()
    } catch (err) {
      toast.error(err instanceof Error ? err.message : t('common.saveFailed'))
    }
  }

  const handleDeleteJob = async (jobId: number) => {
    try {
      await apiFetch(`${API_ENDPOINTS.jobs}/${jobId}`, { method: 'DELETE' })
      toast.success(t('common.deleted'))
      setSelectedJob((prev) => (prev && prev.id === jobId ? null : prev))
      void loadJobs()
    } catch (err) {
      toast.error(err instanceof Error ? err.message : t('common.deleteFailed'))
    }
  }

  const handlePrune = async () => {
    try {
      const res = await apiFetch<{ deleted_logs: number; deleted_jobs: number }>(
        API_ENDPOINTS.logsPrune,
        { method: 'POST' },
      )
      toast.success(
        t('logs.prunedToast', { logs: res.deleted_logs, jobs: res.deleted_jobs }),
      )
      void loadLogs()
      void loadJobs()
    } catch (err) {
      toast.error(err instanceof Error ? err.message : t('common.saveFailed'))
    }
  }

  const totalPages = Math.max(1, Math.ceil(data.total / 20))
  const totalJobPages = Math.max(1, Math.ceil(jobsData.total / 20))

  return (
    <div className="flex flex-col gap-6">
      <PageHeader
        title={t('nav.logs')}
        actions={
          <>
            {isAdmin && (
              <Button variant="outline" size="sm" onClick={() => void handlePrune()}>
                <Trash2Icon data-icon="inline-start" />
                {t('logs.pruneBtn')}
              </Button>
            )}
            <Button
              variant="outline"
              size="sm"
              onClick={() => {
                void loadLogs()
                void loadJobs()
              }}
            >
              <RefreshCwIcon data-icon="inline-start" />
              {t('common.refresh')}
            </Button>
          </>
        }
      />

      <Tabs value={activeTab} onValueChange={setActiveTab} className="flex flex-col gap-4">
        <TabsList>
          <TabsTrigger value="logs">{t('logs.tabLogs')}</TabsTrigger>
          <TabsTrigger value="deadletter">
            {t('logs.tabDeadLetter')}
            {jobsData.dead_count > 0 && (
              <Badge variant="destructive" className="ml-1.5 tabular-nums">
                {jobsData.dead_count}
              </Badge>
            )}
          </TabsTrigger>
        </TabsList>

        <TabsContent value="logs">
          <Card>
            <CardHeader className="flex flex-col gap-3">
              <div className="flex flex-wrap items-center justify-between gap-2">
                <CardTitle className="text-base tabular-nums">
                  {t('logs.listTitle', { count: data.total })}
                </CardTitle>
                <div className="flex items-center gap-2 text-xs text-muted-foreground tabular-nums">
                  <Button
                    variant="outline"
                    size="icon-sm"
                    disabled={page <= 1}
                    onClick={() => setPage((p) => Math.max(1, p - 1))}
                    aria-label="Prev"
                  >
                    <ChevronLeftIcon />
                  </Button>
                  <span>
                    {page} / {totalPages}
                  </span>
                  <Button
                    variant="outline"
                    size="icon-sm"
                    disabled={page >= totalPages}
                    onClick={() => setPage((p) => Math.min(totalPages, p + 1))}
                    aria-label="Next"
                  >
                    <ChevronRightIcon />
                  </Button>
                </div>
              </div>

              <div className="flex flex-wrap items-center gap-2">
                <InputGroup className="w-full sm:w-64">
                  <InputGroupAddon align="inline-start">
                    <SearchIcon />
                  </InputGroupAddon>
                  <InputGroupInput
                    placeholder={t('logs.searchPlaceholder')}
                    value={search}
                    onChange={(e) => {
                      setSearch(e.target.value)
                      setPage(1)
                    }}
                  />
                </InputGroup>
                <Combobox
                  value={routeFilter}
                  onValueChange={(v) => {
                    setRouteFilter(v)
                    setPage(1)
                  }}
                  className="w-44"
                  options={[
                    { value: 'all', label: t('logs.allRoutes') },
                    ...routes.map((r) => ({ value: r.code, label: r.code })),
                  ]}
                />
                <Combobox
                  value={statusFilter}
                  searchable={false}
                  onValueChange={(v) => {
                    setStatusFilter(v)
                    setPage(1)
                  }}
                  className="w-36"
                  options={[
                    { value: 'all', label: t('logs.allStatuses') },
                    { value: 'success', label: 'success' },
                    { value: 'partial', label: 'partial' },
                    { value: 'failed', label: 'failed' },
                    { value: '403', label: '403' },
                    { value: '429', label: '429' },
                  ]}
                />
              </div>
            </CardHeader>

            <CardContent>
              {data.items.length === 0 ? (
                <Empty>
                  <EmptyHeader>
                    <EmptyTitle>{t('logs.emptyTitle')}</EmptyTitle>
                    <EmptyDescription>{t('logs.emptyDesc')}</EmptyDescription>
                  </EmptyHeader>
                </Empty>
              ) : (
                <div className="overflow-x-auto">
                  <Table>
                    <TableHeader>
                      <TableRow>
                        <TableHead>{t('logs.colTime')}</TableHead>
                        <TableHead>{t('routes.colCode')}</TableHead>
                        <TableHead>{t('common.status')}</TableHead>
                        <TableHead>{t('logs.colMessage')}</TableHead>
                        <TableHead>{t('logs.colIp')}</TableHead>
                        <TableHead className="text-right">{t('common.actions')}</TableHead>
                      </TableRow>
                    </TableHeader>
                    <TableBody>
                      {data.items.map((item) => (
                        <TableRow
                          key={item.id}
                          className="cursor-pointer"
                          onClick={() => setSelected(item)}
                        >
                          <TableCell className="text-xs text-muted-foreground tabular-nums">
                            {formatDateTime(item.called_at, locale)}
                          </TableCell>
                          <TableCell className="font-mono text-xs">{item.route_code}</TableCell>
                          <TableCell>
                            <Badge variant={statusVariant(item.status)}>{item.status}</Badge>
                          </TableCell>
                          <TableCell className="max-w-72 truncate text-sm">
                            {item.message || '—'}
                          </TableCell>
                          <TableCell className="font-mono text-xs text-muted-foreground">
                            {item.client_ip || '—'}
                          </TableCell>
                          <TableCell className="text-right">
                            <Button
                              variant="ghost"
                              size="sm"
                              onClick={(e) => {
                                e.stopPropagation()
                                void handleReplayLog(item.id)
                              }}
                            >
                              <RotateCcwIcon data-icon="inline-start" />
                              {t('logs.replayBtn')}
                            </Button>
                          </TableCell>
                        </TableRow>
                      ))}
                    </TableBody>
                  </Table>
                </div>
              )}
            </CardContent>
          </Card>
        </TabsContent>

        <TabsContent value="deadletter">
          <Card>
            <CardHeader className="flex flex-col gap-3">
              <div className="flex flex-wrap items-center justify-between gap-2">
                <CardTitle className="text-base tabular-nums">
                  {t('logs.jobsTitle', { count: jobsData.total, dead: jobsData.dead_count })}
                </CardTitle>
                <div className="flex items-center gap-2 text-xs text-muted-foreground tabular-nums">
                  <Combobox
                    value={jobStatusFilter}
                    searchable={false}
                    onValueChange={(v) => {
                      setJobStatusFilter(v)
                      setJobPage(1)
                    }}
                    className="w-36"
                    options={[
                      { value: 'dead_letter', label: 'dead_letter' },
                      { value: 'pending', label: 'pending' },
                      { value: 'processing', label: 'processing' },
                      { value: 'succeeded', label: 'succeeded' },
                      { value: 'all', label: t('common.all') },
                    ]}
                  />
                  <Button
                    variant="outline"
                    size="icon-sm"
                    disabled={jobPage <= 1}
                    onClick={() => setJobPage((p) => Math.max(1, p - 1))}
                    aria-label="Prev"
                  >
                    <ChevronLeftIcon />
                  </Button>
                  <span>
                    {jobPage} / {totalJobPages}
                  </span>
                  <Button
                    variant="outline"
                    size="icon-sm"
                    disabled={jobPage >= totalJobPages}
                    onClick={() => setJobPage((p) => Math.min(totalJobPages, p + 1))}
                    aria-label="Next"
                  >
                    <ChevronRightIcon />
                  </Button>
                </div>
              </div>
            </CardHeader>
            <CardContent>
              {jobsData.items.length === 0 ? (
                <Empty>
                  <EmptyHeader>
                    <EmptyTitle>{t('logs.jobsEmpty')}</EmptyTitle>
                  </EmptyHeader>
                </Empty>
              ) : (
                <div className="overflow-x-auto">
                  <Table>
                    <TableHeader>
                      <TableRow>
                        <TableHead>ID</TableHead>
                        <TableHead>{t('routes.colCode')}</TableHead>
                        <TableHead>{t('common.status')}</TableHead>
                        <TableHead>{t('logs.colAttempts')}</TableHead>
                        <TableHead>{t('logs.colLastError')}</TableHead>
                        <TableHead>{t('logs.colTime')}</TableHead>
                        <TableHead className="text-right">{t('common.actions')}</TableHead>
                      </TableRow>
                    </TableHeader>
                    <TableBody>
                      {jobsData.items.map((j) => (
                        <TableRow
                          key={j.id}
                          className="cursor-pointer"
                          onClick={() => setSelectedJob(j)}
                        >
                          <TableCell className="font-mono text-xs tabular-nums">#{j.id}</TableCell>
                          <TableCell className="font-mono text-xs">{j.route_code}</TableCell>
                          <TableCell>
                            <Badge variant={statusVariant(j.status)}>{j.status}</Badge>
                          </TableCell>
                          <TableCell className="font-mono text-xs tabular-nums">
                            {j.attempts} / {j.max_attempts}
                          </TableCell>
                          <TableCell className="max-w-64 truncate text-xs text-muted-foreground">
                            {j.last_error || '—'}
                          </TableCell>
                          <TableCell className="text-xs text-muted-foreground tabular-nums">
                            {formatDateTime(j.updated_at, locale)}
                          </TableCell>
                          <TableCell className="text-right">
                            <div className="flex items-center justify-end gap-1">
                              <Button
                                variant="ghost"
                                size="icon-sm"
                                aria-label={t('logs.viewDetail')}
                                onClick={(e) => {
                                  e.stopPropagation()
                                  setSelectedJob(j)
                                }}
                              >
                                <EyeIcon />
                              </Button>
                              <Button
                                variant="ghost"
                                size="sm"
                                onClick={(e) => {
                                  e.stopPropagation()
                                  void handleReplayJob(j.id)
                                }}
                              >
                                <RotateCcwIcon data-icon="inline-start" />
                                {t('logs.replayBtn')}
                              </Button>
                              <Button
                                variant="ghost"
                                size="icon-sm"
                                aria-label={t('common.delete')}
                                onClick={(e) => {
                                  e.stopPropagation()
                                  void handleDeleteJob(j.id)
                                }}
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
        </TabsContent>
      </Tabs>

      <Sheet open={Boolean(selected)} onOpenChange={(open) => !open && setSelected(null)}>
        <SheetContent size="xl" className="flex flex-col">
          <SheetHeader>
            <SheetTitle>{t('logs.detailTitle', { id: selected?.id ?? '' })}</SheetTitle>
            <SheetDescription>{selected?.message || selected?.route_code}</SheetDescription>
          </SheetHeader>
          <div className="flex min-h-0 flex-1 flex-col gap-4 overflow-y-auto px-4 py-2">
            {selected && (
              <>
                <DetailSections
                  sections={[
                    {
                      id: 'meta',
                      title: t('logs.sectionMeta'),
                      kind: 'kv_grid',
                      data: {
                        ID: selected.id,
                        Route: selected.route_code,
                        Status: selected.status,
                        Message: selected.message || '—',
                        IP: selected.client_ip || '—',
                        Time: formatDateTime(selected.called_at, locale),
                      },
                    },
                  ]}
                />
                <HighlightedCodeBlock
                  title={t('logs.payloadTitle')}
                  language="json"
                  code={prettyJSON(selected.payload)}
                  size="sm"
                  lineNumbers
                  wrap
                />
              </>
            )}
          </div>
          {selected && (
            <SheetFooter className="flex-row justify-end gap-2 border-t pt-3">
              <Button variant="outline" onClick={() => setSelected(null)}>
                {t('common.close')}
              </Button>
              <Button onClick={() => void handleReplayLog(selected.id)}>
                <RotateCcwIcon data-icon="inline-start" />
                {t('logs.replayBtn')}
              </Button>
            </SheetFooter>
          )}
        </SheetContent>
      </Sheet>

      <Sheet open={Boolean(selectedJob)} onOpenChange={(open) => !open && setSelectedJob(null)}>
        <SheetContent size="xl" className="flex flex-col">
          <SheetHeader>
            <SheetTitle>{t('logs.jobDetailTitle', { id: selectedJob?.id ?? '' })}</SheetTitle>
            <SheetDescription>
              {selectedJob ? `${selectedJob.route_code} · ${selectedJob.status}` : ''}
            </SheetDescription>
          </SheetHeader>
          <div className="flex min-h-0 flex-1 flex-col gap-4 overflow-y-auto px-4 py-2">
            {selectedJob && (
              <>
                <DetailSections
                  sections={[
                    {
                      id: 'job-meta',
                      title: t('logs.sectionMeta'),
                      kind: 'kv_grid',
                      data: {
                        ID: `#${selectedJob.id}`,
                        [t('routes.colCode')]: selectedJob.route_code,
                        [t('common.status')]: selectedJob.status,
                        [t('logs.colAttempts')]: `${selectedJob.attempts} / ${selectedJob.max_attempts}`,
                        [t('logs.colIp')]: selectedJob.client_ip || '—',
                        [t('logs.jobNextRun')]: formatDateTime(selectedJob.next_run_at, locale),
                        [t('logs.jobCreated')]: formatDateTime(selectedJob.created_at, locale),
                        [t('logs.jobUpdated')]: formatDateTime(selectedJob.updated_at, locale),
                      },
                    },
                  ]}
                />
                {selectedJob.last_error && (
                  <HighlightedCodeBlock
                    title={t('logs.colLastError')}
                    language="text"
                    code={selectedJob.last_error}
                    size="sm"
                    wrap
                  />
                )}
                <HighlightedCodeBlock
                  title={t('logs.payloadTitle')}
                  language="json"
                  code={prettyJSON(selectedJob.payload)}
                  size="sm"
                  lineNumbers
                  wrap
                />
                {selectedJob.template_content && (
                  <HighlightedCodeBlock
                    title={t('logs.jobTemplateTitle')}
                    language="text"
                    code={selectedJob.template_content}
                    size="sm"
                    lineNumbers
                    wrap
                  />
                )}
              </>
            )}
          </div>
          {selectedJob && (
            <SheetFooter className="flex-row justify-end gap-2 border-t pt-3">
              <Button variant="outline" onClick={() => setSelectedJob(null)}>
                {t('common.close')}
              </Button>
              <Button
                variant="destructive"
                onClick={() => void handleDeleteJob(selectedJob.id)}
              >
                <Trash2Icon data-icon="inline-start" />
                {t('common.delete')}
              </Button>
              <Button onClick={() => void handleReplayJob(selectedJob.id)}>
                <RotateCcwIcon data-icon="inline-start" />
                {t('logs.replayBtn')}
              </Button>
            </SheetFooter>
          )}
        </SheetContent>
      </Sheet>
    </div>
  )
}
