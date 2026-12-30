import { useCallback, useEffect, useState } from 'react'
import { EyeIcon, PencilIcon, PlusIcon, Trash2Icon } from 'lucide-react'
import { toast } from 'sonner'
import {
  AlertDialog,
  AlertDialogAction,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogHeader,
  AlertDialogTitle,
} from '@/components/ui/alert-dialog'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card'
import { Combobox } from '@/components/ui/combobox'
import { Field, FieldDescription, FieldGroup, FieldLabel } from '@/components/ui/field'
import { Input } from '@/components/ui/input'
import {
  Sheet,
  SheetContent,
  SheetDescription,
  SheetFooter,
  SheetHeader,
  SheetTitle,
} from '@/components/ui/sheet'
import { Spinner } from '@/components/ui/spinner'
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from '@/components/ui/table'
import { Tabs, TabsContent, TabsList, TabsTrigger } from '@/components/ui/tabs'
import { Textarea } from '@/components/ui/textarea'
import { HighlightedCodeBlock } from '@/components/common/HighlightedCodeBlock'
import { PageHeader } from '@/components/common/PageHeader'
import { API_ENDPOINTS } from '@/config'
import { useHashTab } from '@/hooks/use-hash-tab'
import { useI18n } from '@/i18n'
import { apiFetch } from '@/lib/api'
import { formatDateTime } from '@/lib/format'
import type { BlackWordItem, FieldMapItem, MessageTemplate } from '@/types'

const TPL_TABS = ['templates', 'mapwords', 'blackwords'] as const

export function TemplatesPage() {
  const { locale, t } = useI18n()
  const [activeTab, setActiveTab] = useHashTab(TPL_TABS, 'templates')

  const [templates, setTemplates] = useState<MessageTemplate[]>([])
  const [mapwords, setMapwords] = useState<FieldMapItem[]>([])
  const [blackwords, setBlackwords] = useState<BlackWordItem[]>([])

  const [tplOpen, setTplOpen] = useState(false)
  const [editingTpl, setEditingTpl] = useState<MessageTemplate | null>(null)
  const [tplForm, setTplForm] = useState({ name: '', description: '', content: '' })
  const [previewSample, setPreviewSample] = useState(
    '{"title":"Build OK","repository":{"full_name":"org/app"},"commits":[{"message":"feat: durable queue"}]}',
  )
  const [previewOut, setPreviewOut] = useState('')
  const [saving, setSaving] = useState(false)
  const [deleteTpl, setDeleteTpl] = useState<MessageTemplate | null>(null)

  const [mwForm, setMwForm] = useState({ raw: '', mapped: '' })
  const [bwForm, setBwForm] = useState<{ word: string; mapped: string; match_type: '模糊' | '严格' }>({
    word: '',
    mapped: '',
    match_type: '模糊',
  })

  const loadAll = useCallback(async () => {
    try {
      const [tpls, mws, bws] = await Promise.all([
        apiFetch<MessageTemplate[]>(API_ENDPOINTS.templates),
        apiFetch<FieldMapItem[]>(API_ENDPOINTS.mapwords, { skipLoadingBar: true }),
        apiFetch<BlackWordItem[]>(API_ENDPOINTS.blackwords, { skipLoadingBar: true }),
      ])
      setTemplates(tpls)
      setMapwords(mws)
      setBlackwords(bws)
    } catch (err) {
      toast.error(err instanceof Error ? err.message : t('common.loadFailed'))
    }
  }, [t])

  useEffect(() => {
    void loadAll()
  }, [loadAll])

  const openCreateTpl = () => {
    setEditingTpl(null)
    setTplForm({ name: '', description: '', content: '[{_code}] #{_index}\n{title}\nTime: {_time}' })
    setPreviewOut('')
    setTplOpen(true)
  }

  const openEditTpl = (tpl: MessageTemplate) => {
    setEditingTpl(tpl)
    setTplForm({ name: tpl.name, description: tpl.description || '', content: tpl.content })
    setPreviewOut('')
    setTplOpen(true)
  }

  const handlePreview = async () => {
    try {
      const res = await apiFetch<{ rendered: string }>(`${API_ENDPOINTS.templates}/preview`, {
        method: 'POST',
        body: JSON.stringify({
          content: tplForm.content,
          payload: JSON.parse(previewSample),
          code: 'demo',
        }),
      })
      setPreviewOut(res.rendered)
    } catch (err) {
      toast.error(err instanceof Error ? err.message : t('tpl.previewFailed'))
    }
  }

  const handleSaveTpl = async (e: React.FormEvent) => {
    e.preventDefault()
    setSaving(true)
    try {
      if (editingTpl) {
        await apiFetch(`${API_ENDPOINTS.templates}/${encodeURIComponent(editingTpl.name)}`, {
          method: 'PATCH',
          body: JSON.stringify({
            name: tplForm.name.trim(),
            description: tplForm.description.trim() || null,
            content: tplForm.content,
          }),
        })
        toast.success(t('tpl.updatedToast'))
      } else {
        await apiFetch(API_ENDPOINTS.templates, {
          method: 'POST',
          body: JSON.stringify({
            name: tplForm.name.trim(),
            description: tplForm.description.trim() || null,
            content: tplForm.content,
          }),
        })
        toast.success(t('tpl.createdToast'))
      }
      setTplOpen(false)
      await loadAll()
    } catch (err) {
      toast.error(err instanceof Error ? err.message : t('common.saveFailed'))
    } finally {
      setSaving(false)
    }
  }

  const confirmDeleteTpl = async () => {
    if (!deleteTpl) return
    try {
      await apiFetch(`${API_ENDPOINTS.templates}/${encodeURIComponent(deleteTpl.name)}`, {
        method: 'DELETE',
      })
      toast.success(t('tpl.deletedToast'))
      setDeleteTpl(null)
      await loadAll()
    } catch (err) {
      toast.error(err instanceof Error ? err.message : t('common.deleteFailed'))
    }
  }

  const handleAddMapword = async (e: React.FormEvent) => {
    e.preventDefault()
    if (!mwForm.raw.trim()) return
    try {
      await apiFetch(API_ENDPOINTS.mapwords, {
        method: 'POST',
        body: JSON.stringify({ raw: mwForm.raw.trim(), mapped: mwForm.mapped }),
      })
      setMwForm({ raw: '', mapped: '' })
      toast.success(t('common.saved'))
      await loadAll()
    } catch (err) {
      toast.error(err instanceof Error ? err.message : t('common.saveFailed'))
    }
  }

  const handleAddBlackword = async (e: React.FormEvent) => {
    e.preventDefault()
    if (!bwForm.word.trim()) return
    try {
      await apiFetch(API_ENDPOINTS.blackwords, {
        method: 'POST',
        body: JSON.stringify({
          word: bwForm.word.trim(),
          mapped: bwForm.mapped,
          match_type: bwForm.match_type,
        }),
      })
      setBwForm({ word: '', mapped: '', match_type: '模糊' })
      toast.success(t('common.saved'))
      await loadAll()
    } catch (err) {
      toast.error(err instanceof Error ? err.message : t('common.saveFailed'))
    }
  }

  return (
    <div className="flex flex-col gap-6">
      <PageHeader
        title={t('nav.templates')}
        actions={
          activeTab === 'templates' ? (
            <Button onClick={openCreateTpl}>
              <PlusIcon data-icon="inline-start" />
              {t('tpl.newTpl')}
            </Button>
          ) : undefined
        }
      />

      <Tabs value={activeTab} onValueChange={setActiveTab} className="flex flex-col gap-4">
        <TabsList>
          <TabsTrigger value="templates">{t('tpl.tabTemplates')}</TabsTrigger>
          <TabsTrigger value="mapwords">{t('tpl.tabMapwords')}</TabsTrigger>
          <TabsTrigger value="blackwords">{t('tpl.tabBlackwords')}</TabsTrigger>
        </TabsList>

        <TabsContent value="templates">
          <Card>
            <CardHeader>
              <CardTitle className="text-base">{t('tpl.cardTitle')}</CardTitle>
              <CardDescription>{t('tpl.cardDesc')}</CardDescription>
            </CardHeader>
            <CardContent className="overflow-x-auto">
              <Table>
                <TableHeader>
                  <TableRow>
                    <TableHead>{t('tpl.colName')}</TableHead>
                    <TableHead>{t('tpl.colDesc')}</TableHead>
                    <TableHead>{t('tpl.colUpdated')}</TableHead>
                    <TableHead className="text-right">{t('common.actions')}</TableHead>
                  </TableRow>
                </TableHeader>
                <TableBody>
                  {templates.map((tpl) => (
                    <TableRow key={tpl.name}>
                      <TableCell className="font-mono font-medium">{tpl.name}</TableCell>
                      <TableCell className="text-muted-foreground">
                        {tpl.description || '—'}
                      </TableCell>
                      <TableCell className="text-xs text-muted-foreground tabular-nums">
                        {formatDateTime(tpl.updated_at, locale)}
                      </TableCell>
                      <TableCell className="text-right">
                        <div className="flex items-center justify-end gap-1">
                          <Button
                            variant="ghost"
                            size="icon-sm"
                            aria-label={t('common.edit')}
                            onClick={() => openEditTpl(tpl)}
                          >
                            <PencilIcon />
                          </Button>
                          <Button
                            variant="ghost"
                            size="icon-sm"
                            aria-label={t('common.delete')}
                            onClick={() => setDeleteTpl(tpl)}
                          >
                            <Trash2Icon />
                          </Button>
                        </div>
                      </TableCell>
                    </TableRow>
                  ))}
                  {templates.length === 0 && (
                    <TableRow>
                      <TableCell colSpan={4} className="text-center text-sm text-muted-foreground">
                        {t('tpl.empty')}
                      </TableCell>
                    </TableRow>
                  )}
                </TableBody>
              </Table>
            </CardContent>
          </Card>
        </TabsContent>

        <TabsContent value="mapwords" className="flex flex-col gap-4">
          <Card>
            <CardHeader>
              <CardTitle className="text-base">{t('tpl.tabMapwords')}</CardTitle>
              <CardDescription>{t('tpl.mapDesc')}</CardDescription>
            </CardHeader>
            <CardContent className="flex flex-col gap-4">
              <form onSubmit={handleAddMapword} className="flex flex-wrap items-end gap-2">
                <Field className="min-w-40 flex-1">
                  <FieldLabel htmlFor="mw-raw">{t('tpl.rawField')}</FieldLabel>
                  <Input
                    id="mw-raw"
                    value={mwForm.raw}
                    onChange={(e) => setMwForm((p) => ({ ...p, raw: e.target.value }))}
                    placeholder="title"
                    required
                  />
                </Field>
                <Field className="min-w-40 flex-1">
                  <FieldLabel htmlFor="mw-map">{t('tpl.mappedField')}</FieldLabel>
                  <Input
                    id="mw-map"
                    value={mwForm.mapped}
                    onChange={(e) => setMwForm((p) => ({ ...p, mapped: e.target.value }))}
                    placeholder="标题"
                    required
                  />
                </Field>
                <Button type="submit">
                  <PlusIcon data-icon="inline-start" />
                  {t('common.add')}
                </Button>
              </form>

              <Table>
                <TableHeader>
                  <TableRow>
                    <TableHead>{t('tpl.rawField')}</TableHead>
                    <TableHead>{t('tpl.mappedField')}</TableHead>
                    <TableHead className="text-right">{t('common.actions')}</TableHead>
                  </TableRow>
                </TableHeader>
                <TableBody>
                  {mapwords.map((item) => (
                    <TableRow key={item.raw_field}>
                      <TableCell className="font-mono">{item.raw_field}</TableCell>
                      <TableCell>{item.mapped_field}</TableCell>
                      <TableCell className="text-right">
                        <Button
                          variant="ghost"
                          size="icon-sm"
                          aria-label={t('common.delete')}
                          onClick={async () => {
                            await apiFetch(
                              `${API_ENDPOINTS.mapwords}/${encodeURIComponent(item.raw_field)}`,
                              { method: 'DELETE' },
                            )
                            toast.success(t('common.deleted'))
                            void loadAll()
                          }}
                        >
                          <Trash2Icon />
                        </Button>
                      </TableCell>
                    </TableRow>
                  ))}
                </TableBody>
              </Table>
            </CardContent>
          </Card>
        </TabsContent>

        <TabsContent value="blackwords" className="flex flex-col gap-4">
          <Card>
            <CardHeader>
              <CardTitle className="text-base">{t('tpl.tabBlackwords')}</CardTitle>
              <CardDescription>{t('tpl.blackDesc')}</CardDescription>
            </CardHeader>
            <CardContent className="flex flex-col gap-4">
              <form onSubmit={handleAddBlackword} className="flex flex-wrap items-end gap-2">
                <Field className="min-w-36 flex-1">
                  <FieldLabel htmlFor="bw-word">{t('tpl.blackWord')}</FieldLabel>
                  <Input
                    id="bw-word"
                    value={bwForm.word}
                    onChange={(e) => setBwForm((p) => ({ ...p, word: e.target.value }))}
                    required
                  />
                </Field>
                <Field className="min-w-36 flex-1">
                  <FieldLabel htmlFor="bw-mapped">{t('tpl.blackMapped')}</FieldLabel>
                  <Input
                    id="bw-mapped"
                    value={bwForm.mapped}
                    onChange={(e) => setBwForm((p) => ({ ...p, mapped: e.target.value }))}
                  />
                </Field>
                <Field className="w-32">
                  <FieldLabel htmlFor="bw-type">{t('tpl.matchType')}</FieldLabel>
                  <Combobox
                    id="bw-type"
                    searchable={false}
                    value={bwForm.match_type}
                    onValueChange={(v) =>
                      setBwForm((p) => ({ ...p, match_type: v as '模糊' | '严格' }))
                    }
                    options={[
                      { value: '模糊', label: t('tpl.matchFuzzy') },
                      { value: '严格', label: t('tpl.matchExact') },
                    ]}
                  />
                </Field>
                <Button type="submit">
                  <PlusIcon data-icon="inline-start" />
                  {t('common.add')}
                </Button>
              </form>

              <Table>
                <TableHeader>
                  <TableRow>
                    <TableHead>{t('tpl.blackWord')}</TableHead>
                    <TableHead>{t('tpl.blackMapped')}</TableHead>
                    <TableHead>{t('tpl.matchType')}</TableHead>
                    <TableHead className="text-right">{t('common.actions')}</TableHead>
                  </TableRow>
                </TableHeader>
                <TableBody>
                  {blackwords.map((item) => (
                    <TableRow key={item.word}>
                      <TableCell className="font-mono">{item.word}</TableCell>
                      <TableCell>{item.mapped || '""'}</TableCell>
                      <TableCell>
                        <Badge variant="outline">{item.match_type}</Badge>
                      </TableCell>
                      <TableCell className="text-right">
                        <Button
                          variant="ghost"
                          size="icon-sm"
                          aria-label={t('common.delete')}
                          onClick={async () => {
                            await apiFetch(
                              `${API_ENDPOINTS.blackwords}/${encodeURIComponent(item.word)}`,
                              { method: 'DELETE' },
                            )
                            toast.success(t('common.deleted'))
                            void loadAll()
                          }}
                        >
                          <Trash2Icon />
                        </Button>
                      </TableCell>
                    </TableRow>
                  ))}
                </TableBody>
              </Table>
            </CardContent>
          </Card>
        </TabsContent>
      </Tabs>

      <Sheet open={tplOpen} onOpenChange={setTplOpen}>
        <SheetContent size="xl" className="flex flex-col">
          <SheetHeader>
            <SheetTitle>{editingTpl ? t('tpl.editTitle') : t('tpl.newTpl')}</SheetTitle>
            <SheetDescription>{t('tpl.formDesc')}</SheetDescription>
          </SheetHeader>
          <form onSubmit={handleSaveTpl} className="flex min-h-0 flex-1 flex-col">
            <div className="flex min-h-0 flex-1 flex-col gap-4 overflow-y-auto px-4 py-4">
              <FieldGroup>
                <div className="grid gap-4 sm:grid-cols-2">
                  <Field>
                    <FieldLabel htmlFor="tpl-name">{t('tpl.colName')}</FieldLabel>
                    <Input
                      id="tpl-name"
                      value={tplForm.name}
                      onChange={(e) => setTplForm((p) => ({ ...p, name: e.target.value }))}
                      required
                    />
                  </Field>
                  <Field>
                    <FieldLabel htmlFor="tpl-desc">{t('tpl.colDesc')}</FieldLabel>
                    <Input
                      id="tpl-desc"
                      value={tplForm.description}
                      onChange={(e) => setTplForm((p) => ({ ...p, description: e.target.value }))}
                    />
                  </Field>
                </div>
                <Field>
                  <FieldLabel htmlFor="tpl-content">{t('tpl.colContent')}</FieldLabel>
                  <Textarea
                    id="tpl-content"
                    rows={6}
                    className="font-mono text-xs"
                    value={tplForm.content}
                    onChange={(e) => setTplForm((p) => ({ ...p, content: e.target.value }))}
                    required
                  />
                  <FieldDescription>{t('tpl.builtinHint')}</FieldDescription>
                </Field>
                <Field>
                  <FieldLabel htmlFor="tpl-sample">{t('tpl.sampleJson')}</FieldLabel>
                  <Textarea
                    id="tpl-sample"
                    rows={3}
                    className="font-mono text-xs"
                    value={previewSample}
                    onChange={(e) => setPreviewSample(e.target.value)}
                  />
                </Field>
              </FieldGroup>
              <div>
                <Button type="button" variant="outline" size="sm" onClick={() => void handlePreview()}>
                  <EyeIcon data-icon="inline-start" />
                  {t('tpl.previewBtn')}
                </Button>
              </div>
              {previewOut && (
                <HighlightedCodeBlock title={t('tpl.previewOutput')} language="text" code={previewOut} size="sm" wrap />
              )}
            </div>
            <SheetFooter className="flex-row justify-end gap-2 border-t pt-3">
              <Button type="button" variant="outline" onClick={() => setTplOpen(false)}>
                {t('common.cancel')}
              </Button>
              <Button type="submit" disabled={saving}>
                {saving && <Spinner data-icon="inline-start" />}
                {t('common.save')}
              </Button>
            </SheetFooter>
          </form>
        </SheetContent>
      </Sheet>

      <AlertDialog open={Boolean(deleteTpl)} onOpenChange={(o) => !o && setDeleteTpl(null)}>
        <AlertDialogContent>
          <AlertDialogHeader>
            <AlertDialogTitle>
              {t('tpl.deleteTitle', { name: deleteTpl?.name ?? '' })}
            </AlertDialogTitle>
            <AlertDialogDescription>{t('tpl.deleteDesc')}</AlertDialogDescription>
          </AlertDialogHeader>
          <AlertDialogFooter>
            <AlertDialogCancel>{t('common.cancel')}</AlertDialogCancel>
            <AlertDialogAction onClick={() => void confirmDeleteTpl()}>
              {t('common.confirmDelete')}
            </AlertDialogAction>
          </AlertDialogFooter>
        </AlertDialogContent>
      </AlertDialog>
    </div>
  )
}
