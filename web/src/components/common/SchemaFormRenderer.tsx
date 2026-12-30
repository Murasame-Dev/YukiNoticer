import { useState } from 'react'
import { XIcon } from 'lucide-react'
import { Field, FieldDescription, FieldGroup, FieldLabel } from '@/components/ui/field'
import { Input } from '@/components/ui/input'
import { Switch } from '@/components/ui/switch'
import { Textarea } from '@/components/ui/textarea'
import { Combobox } from '@/components/ui/combobox'
import { Tabs, TabsContent, TabsList, TabsTrigger } from '@/components/ui/tabs'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { useI18n, type TranslateFn } from '@/i18n'
import type { FieldHint, SettingsSectionSpec } from '@/types'

function TagListInput({
  value,
  onChange,
  placeholder,
  t,
}: {
  value: string[]
  onChange: (next: string[]) => void
  placeholder?: string
  t: TranslateFn
}) {
  const [draft, setDraft] = useState('')
  const add = () => {
    const clean = draft.trim()
    if (!clean) return
    if (!value.includes(clean)) onChange([...value, clean])
    setDraft('')
  }
  return (
    <div className="flex flex-col gap-2">
      <div className="flex gap-2">
        <Input
          value={draft}
          onChange={(e) => setDraft(e.target.value)}
          placeholder={placeholder || t('schema.tagPlaceholder')}
          onKeyDown={(e) => {
            if (e.key === 'Enter') {
              e.preventDefault()
              add()
            }
          }}
        />
        <Button type="button" variant="outline" onClick={add}>
          {t('common.add')}
        </Button>
      </div>
      {value.length > 0 && (
        <div className="flex flex-wrap gap-1.5">
          {value.map((tag) => (
            <Badge key={tag} variant="secondary" className="gap-1 font-mono">
              {tag}
              <button
                type="button"
                className="inline-flex items-center"
                onClick={() => onChange(value.filter((item) => item !== tag))}
                aria-label={t('common.remove', { item: tag })}
              >
                <XIcon className="size-3" />
              </button>
            </Badge>
          ))}
        </div>
      )}
    </div>
  )
}

function renderField(
  field: FieldHint,
  value: unknown,
  onChange: (name: string, val: unknown) => void,
  t: TranslateFn,
) {
  const id = `sf-${field.name}`

  if (field.input_type === 'boolean') {
    return (
      <Field
        key={field.name}
        orientation="horizontal"
        className="items-center justify-between gap-4 rounded-lg border p-3"
      >
        <div className="flex flex-col gap-0.5">
          <FieldLabel htmlFor={id}>{field.label}</FieldLabel>
          {field.description && <FieldDescription>{field.description}</FieldDescription>}
        </div>
        <Switch
          id={id}
          checked={Boolean(value)}
          onCheckedChange={(checked) => onChange(field.name, checked)}
        />
      </Field>
    )
  }

  if (field.input_type === 'select') {
    return (
      <Field key={field.name}>
        <FieldLabel htmlFor={id}>{field.label}</FieldLabel>
        <Combobox
          id={id}
          value={String(value ?? '')}
          onValueChange={(v) => onChange(field.name, v)}
          placeholder={field.placeholder || t('common.selectPlaceholder')}
          searchPlaceholder={t('common.searchOptions')}
          searchable={(field.options || []).length > 4}
          options={(field.options || []).map((opt) => ({
            value: opt.value,
            label: opt.label,
          }))}
        />
        {field.description && <FieldDescription>{field.description}</FieldDescription>}
      </Field>
    )
  }

  if (field.input_type === 'textarea' || field.input_type === 'json') {
    const strVal =
      field.input_type === 'json' && typeof value !== 'string'
        ? JSON.stringify(value ?? {}, null, 2)
        : String(value ?? '')
    return (
      <Field key={field.name}>
        <FieldLabel htmlFor={id}>{field.label}</FieldLabel>
        <Textarea
          id={id}
          value={strVal}
          placeholder={field.placeholder}
          onChange={(e) => {
            if (field.input_type === 'json') {
              try {
                onChange(field.name, JSON.parse(e.target.value))
              } catch {
                onChange(field.name, e.target.value)
              }
            } else {
              onChange(field.name, e.target.value)
            }
          }}
        />
        {field.description && <FieldDescription>{field.description}</FieldDescription>}
      </Field>
    )
  }

  if (field.input_type === 'tags') {
    const arr = Array.isArray(value) ? value.map(String) : []
    return (
      <Field key={field.name}>
        <FieldLabel>{field.label}</FieldLabel>
        <TagListInput
          value={arr}
          placeholder={field.placeholder}
          onChange={(next) => onChange(field.name, next)}
          t={t}
        />
        {field.description && <FieldDescription>{field.description}</FieldDescription>}
      </Field>
    )
  }

  const htmlType =
    field.input_type === 'password'
      ? 'password'
      : field.input_type === 'number'
        ? 'number'
        : field.input_type === 'time'
          ? 'time'
          : 'text'

  return (
    <Field key={field.name}>
      <FieldLabel htmlFor={id}>{field.label}</FieldLabel>
      <Input
        id={id}
        type={htmlType}
        min={field.min_value}
        max={field.max_value}
        value={String(value ?? '')}
        placeholder={field.placeholder}
        onChange={(e) =>
          onChange(
            field.name,
            field.input_type === 'number' ? Number(e.target.value || 0) : e.target.value,
          )
        }
      />
      {field.description && <FieldDescription>{field.description}</FieldDescription>}
    </Field>
  )
}

export function SchemaFormRenderer({
  sections,
  values,
  onChange,
}: {
  sections: SettingsSectionSpec[]
  values: Record<string, unknown>
  onChange: (name: string, val: unknown) => void
}) {
  const { t } = useI18n()
  if (!sections.length) {
    return (
      <p className="text-sm text-muted-foreground">{t('schema.empty')}</p>
    )
  }

  if (sections.length === 1) {
    return (
      <FieldGroup>
        {sections[0].fields.map((f) => renderField(f, values[f.name], onChange, t))}
      </FieldGroup>
    )
  }

  return (
    <Tabs defaultValue={sections[0].id} className="flex flex-col gap-4">
      <TabsList>
        {sections.map((sec) => (
          <TabsTrigger key={sec.id} value={sec.id}>
            {sec.title}
          </TabsTrigger>
        ))}
      </TabsList>
      {sections.map((sec) => (
        <TabsContent key={sec.id} value={sec.id}>
          <FieldGroup>
            {sec.fields.map((f) => renderField(f, values[f.name], onChange, t))}
          </FieldGroup>
        </TabsContent>
      ))}
    </Tabs>
  )
}
