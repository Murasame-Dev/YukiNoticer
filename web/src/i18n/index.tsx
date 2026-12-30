import {
  createContext,
  useCallback,
  useContext,
  useEffect,
  useMemo,
  type ReactNode,
} from 'react'
import { useAppSettings } from '@/context/app-settings'
import { enUS } from '@/i18n/en-US'
import { zhCN, type TranslationDict, type TranslationKey } from '@/i18n/zh-CN'
import type { Locale } from '@/types'

export type { TranslationKey } from '@/i18n/zh-CN'

const MESSAGES: Record<Locale, TranslationDict> = {
  'zh-CN': zhCN,
  'en-US': enUS,
}

export const SUPPORTED_LOCALES: ReadonlyArray<{
  value: Locale
  label: string
}> = [
  { value: 'zh-CN', label: '简体中文' },
  { value: 'en-US', label: 'English' },
]

export type TranslateFn = (
  key: TranslationKey,
  vars?: Record<string, string | number>,
) => string

export function translate(
  locale: Locale,
  key: TranslationKey,
  vars?: Record<string, string | number>,
): string {
  const dict = MESSAGES[locale] ?? zhCN
  const template = dict[key] ?? zhCN[key] ?? key
  if (!vars) return template
  return template.replace(/\{\{(\w+)\}\}/g, (_, name: string) =>
    vars[name] !== undefined ? String(vars[name]) : '',
  )
}

interface I18nContextValue {
  locale: Locale
  setLocale: (locale: Locale) => void
  t: TranslateFn
}

const I18nContext = createContext<I18nContextValue | null>(null)

export function I18nProvider({ children }: { children: ReactNode }) {
  const { settings, updateSettings } = useAppSettings()
  const locale: Locale = settings.locale === 'en-US' ? 'en-US' : 'zh-CN'

  useEffect(() => {
    if (typeof document !== 'undefined') {
      document.documentElement.lang = locale
    }
  }, [locale])

  const setLocale = useCallback(
    (next: Locale) => {
      updateSettings({ locale: next })
    },
    [updateSettings],
  )

  const t = useCallback<TranslateFn>(
    (key, vars) => translate(locale, key, vars),
    [locale],
  )

  const value = useMemo<I18nContextValue>(
    () => ({ locale, setLocale, t }),
    [locale, setLocale, t],
  )

  return <I18nContext.Provider value={value}>{children}</I18nContext.Provider>
}

export function useI18n(): I18nContextValue {
  const ctx = useContext(I18nContext)
  if (!ctx) {
    throw new Error('useI18n must be used inside I18nProvider')
  }
  return ctx
}
