import {
  createContext,
  useCallback,
  useContext,
  useEffect,
  useRef,
  type ReactNode,
} from 'react'
import { toast } from 'sonner'
import { TaskProgressToastCard } from '@/components/layout/TaskProgressCard'
import { useI18n } from '@/i18n'
import type { TaskProgressItem } from '@/types'

interface TaskProgressContextValue {
  showTask: (task: TaskProgressItem) => void
  startDemoTask: (title?: string, totalSteps?: number) => void
  dismissTask: (id?: string) => void
}

const TaskProgressContext = createContext<TaskProgressContextValue | null>(null)

export function TaskProgressProvider({ children }: { children: ReactNode }) {
  const { locale, t } = useI18n()
  const localeRef = useRef(locale)
  localeRef.current = locale

  const timerRef = useRef<number | null>(null)
  const activeTaskIdRef = useRef<string | null>(null)

  const clearTimer = useCallback(() => {
    if (timerRef.current !== null) {
      window.clearInterval(timerRef.current)
      timerRef.current = null
    }
  }, [])

  const dismissTask = useCallback(
    (id?: string) => {
      const targetId = id ?? activeTaskIdRef.current
      if (!targetId) return
      if (targetId === activeTaskIdRef.current) {
        clearTimer()
        activeTaskIdRef.current = null
      }
      toast.dismiss(targetId)
    },
    [clearTimer],
  )

  const renderTaskToast = useCallback(
    (task: TaskProgressItem) => {
      toast.custom(
        (toastId) => (
          <TaskProgressToastCard
            task={task}
            locale={localeRef.current}
            onClose={() => dismissTask(String(toastId))}
          />
        ),
        {
          id: task.id,
          duration: task.status === 'running' ? Number.POSITIVE_INFINITY : 4000,
        },
      )
    },
    [dismissTask],
  )

  const showTask = useCallback(
    (task: TaskProgressItem) => {
      activeTaskIdRef.current = task.id
      renderTaskToast(task)
    },
    [renderTaskToast],
  )

  const startDemoTask = useCallback(
    (title?: string, totalSteps = 6) => {
      clearTimer()
      if (activeTaskIdRef.current) {
        toast.dismiss(activeTaskIdRef.current)
      }
      const total = Math.max(1, totalSteps)
      const resolvedTitle = title || t('task.defaultTitle')
      let current: TaskProgressItem = {
        id: `task-${Date.now().toString(36)}`,
        title: resolvedTitle,
        status: 'running',
        total,
        done: 0,
        succeeded: 0,
        failed: 0,
      }
      activeTaskIdRef.current = current.id
      renderTaskToast(current)

      timerRef.current = window.setInterval(() => {
        if (current.status !== 'running') {
          clearTimer()
          return
        }
        const nextDone = Math.min(current.total, current.done + 1)
        const finished = nextDone >= current.total
        current = {
          ...current,
          done: nextDone,
          succeeded: nextDone,
          status: finished ? 'completed' : 'running',
        }
        if (finished) {
          clearTimer()
        }
        renderTaskToast(current)
      }, 480)
    },
    [clearTimer, renderTaskToast, t],
  )

  useEffect(() => clearTimer, [clearTimer])

  return (
    <TaskProgressContext.Provider value={{ showTask, startDemoTask, dismissTask }}>
      {children}
    </TaskProgressContext.Provider>
  )
}

export function useTaskProgress(): TaskProgressContextValue {
  const ctx = useContext(TaskProgressContext)
  if (!ctx) throw new Error('useTaskProgress must be used inside TaskProgressProvider')
  return ctx
}
