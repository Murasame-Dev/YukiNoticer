import { useEffect, useState } from 'react'
import { CheckCircle2Icon, XCircleIcon, XIcon } from 'lucide-react'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Progress } from '@/components/ui/progress'
import { Spinner } from '@/components/ui/spinner'
import { translate } from '@/i18n'
import type { Locale, TaskProgressItem } from '@/types'

export function useTaskEventSource(streamUrl: string | null) {
  const [task, setTask] = useState<TaskProgressItem | null>(null)

  useEffect(() => {
    if (!streamUrl) {
      setTask(null)
      return
    }
    const es = new EventSource(streamUrl, { withCredentials: true })
    es.onmessage = (ev) => {
      try {
        const parsed = JSON.parse(ev.data) as TaskProgressItem
        setTask(parsed)
        if (parsed.status !== 'running') {
          es.close()
        }
      } catch {
        // ignore malformed chunk
      }
    }
    es.onerror = () => {
      es.close()
    }
    return () => es.close()
  }, [streamUrl])

  return task
}

export function TaskProgressToastCard({
  task,
  locale = 'zh-CN',
  onClose,
}: {
  task: TaskProgressItem
  locale?: Locale
  onClose: () => void
}) {
  const pct = task.total > 0 ? Math.round((task.done / task.total) * 100) : 100
  const t = (key: Parameters<typeof translate>[1], vars?: Record<string, string | number>) =>
    translate(locale, key, vars)

  return (
    <div className="flex w-[340px] max-w-full flex-col gap-2.5 rounded-lg border bg-popover p-3.5 text-popover-foreground shadow-lg">
      <div className="flex items-center justify-between gap-2">
        <div className="flex min-w-0 items-center gap-2 text-sm font-medium">
          {task.status === 'running' ? (
            <Spinner className="shrink-0" />
          ) : task.status === 'completed' ? (
            <CheckCircle2Icon className="size-4 shrink-0 text-success" />
          ) : (
            <XCircleIcon className="size-4 shrink-0 text-destructive" />
          )}
          <span className="truncate">{task.title}</span>
        </div>
        <Button
          type="button"
          variant="ghost"
          size="icon-xs"
          onClick={onClose}
          aria-label={t('task.closeAria')}
          className="shrink-0"
        >
          <XIcon />
        </Button>
      </div>
      <Progress value={pct} className="h-1.5" />
      <div className="flex items-center justify-between text-xs text-muted-foreground tabular-nums">
        <span>
          {task.done} / {task.total}
        </span>
        <div className="flex items-center gap-1.5">
          <Badge variant="success">
            {t('task.succeeded', { count: task.succeeded })}
          </Badge>
          {task.failed > 0 && (
            <Badge variant="destructive">
              {t('task.failed', { count: task.failed })}
            </Badge>
          )}
        </div>
      </div>
      {task.error && <p className="text-xs text-destructive">{task.error}</p>}
    </div>
  )
}
