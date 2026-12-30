import { CheckIcon, LanguagesIcon } from 'lucide-react'
import { Button } from '@/components/ui/button'
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuGroup,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from '@/components/ui/dropdown-menu'
import { SUPPORTED_LOCALES, useI18n } from '@/i18n'

export function LanguageToggle() {
  const { locale, setLocale, t } = useI18n()

  return (
    <DropdownMenu>
      <DropdownMenuTrigger asChild>
        <Button
          type="button"
          variant="ghost"
          size="icon"
          aria-label={t('lang.switchAria')}
          title={t('lang.label')}
        >
          <LanguagesIcon />
        </Button>
      </DropdownMenuTrigger>
      <DropdownMenuContent align="end" className="min-w-32">
        <DropdownMenuGroup>
          {SUPPORTED_LOCALES.map((item) => (
            <DropdownMenuItem
              key={item.value}
              onSelect={() => setLocale(item.value)}
            >
              <span className="flex-1">{item.label}</span>
              {locale === item.value && (
                <CheckIcon className="size-3.5 shrink-0 text-info" />
              )}
            </DropdownMenuItem>
          ))}
        </DropdownMenuGroup>
      </DropdownMenuContent>
    </DropdownMenu>
  )
}
