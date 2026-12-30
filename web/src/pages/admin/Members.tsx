import { useCallback, useEffect, useState } from 'react'
import { PencilIcon, PlusIcon, Trash2Icon } from 'lucide-react'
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
import { Switch } from '@/components/ui/switch'
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from '@/components/ui/table'
import { PageHeader } from '@/components/common/PageHeader'
import { API_ENDPOINTS } from '@/config'
import { useAuth } from '@/context/auth'
import { useI18n } from '@/i18n'
import { apiFetch } from '@/lib/api'
import { formatDateTime } from '@/lib/format'
import type { UserProfile, UserRole } from '@/types'

interface MemberForm {
  username: string
  displayName: string
  email: string
  password: string
  role: UserRole
  department: string
  status: 'active' | 'disabled'
}

const DEFAULT_FORM: MemberForm = {
  username: '',
  displayName: '',
  email: '',
  password: '',
  role: 'user',
  department: '',
  status: 'active',
}

export function MembersPage() {
  const { user: currentUser, setAuthenticatedUser } = useAuth()
  const { locale, t } = useI18n()
  const [members, setMembers] = useState<UserProfile[]>([])
  const [open, setOpen] = useState(false)
  const [editing, setEditing] = useState<UserProfile | null>(null)
  const [saving, setSaving] = useState(false)
  const [deleteTarget, setDeleteTarget] = useState<UserProfile | null>(null)
  const [form, setForm] = useState<MemberForm>(DEFAULT_FORM)

  const load = useCallback(async () => {
    try {
      const list = await apiFetch<UserProfile[]>(API_ENDPOINTS.members)
      setMembers(list)
    } catch (err) {
      toast.error(err instanceof Error ? err.message : t('common.loadFailed'))
    }
  }, [t])

  useEffect(() => {
    void load()
  }, [load])

  const openCreate = () => {
    setEditing(null)
    setForm(DEFAULT_FORM)
    setOpen(true)
  }

  const openEdit = (m: UserProfile) => {
    setEditing(m)
    setForm({
      username: m.username,
      displayName: m.displayName || m.username,
      email: m.email || '',
      password: '',
      role: m.role,
      department: m.department || '',
      status: m.status,
    })
    setOpen(true)
  }

  const roleLocked = Boolean(
    editing && (editing.role === 'root' || editing.id === currentUser?.id),
  )

  const roleLabel = (role: UserRole) => {
    if (role === 'root') return t('role.root')
    if (role === 'admin') return t('role.admin')
    return t('role.user')
  }

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault()
    setSaving(true)
    try {
      if (editing) {
        const patch: Record<string, unknown> = {
          displayName: form.displayName.trim() || editing.username,
          email: form.email.trim(),
          department: form.department.trim() || t('common.defaultTeam'),
        }
        if (!roleLocked) {
          patch.role = form.role
          patch.status = form.status
        }
        if (form.password) {
          patch.password = form.password
        }
        const updated = await apiFetch<UserProfile>(
          `${API_ENDPOINTS.members}/${encodeURIComponent(editing.id)}`,
          {
            method: 'PATCH',
            body: JSON.stringify(patch),
          },
        )
        if (updated.id === currentUser?.id) {
          setAuthenticatedUser(updated)
        }
        toast.success(t('members.updatedToast'))
      } else {
        await apiFetch(API_ENDPOINTS.members, {
          method: 'POST',
          body: JSON.stringify({
            username: form.username.trim(),
            displayName: form.displayName.trim() || form.username.trim(),
            email: form.email.trim() || null,
            password: form.password,
            role: form.role,
            department: form.department.trim() || t('common.defaultTeam'),
          }),
        })
        toast.success(t('members.createdToast'))
      }
      setOpen(false)
      setEditing(null)
      setForm(DEFAULT_FORM)
      await load()
    } catch (err) {
      toast.error(err instanceof Error ? err.message : t('common.saveFailed'))
    } finally {
      setSaving(false)
    }
  }

  const toggleStatus = async (u: UserProfile) => {
    const next = u.status === 'active' ? 'disabled' : 'active'
    try {
      await apiFetch(`${API_ENDPOINTS.members}/${encodeURIComponent(u.id)}`, {
        method: 'PATCH',
        body: JSON.stringify({ status: next }),
      })
      await load()
    } catch (err) {
      toast.error(err instanceof Error ? err.message : t('common.saveFailed'))
    }
  }

  const confirmDelete = async () => {
    if (!deleteTarget) return
    try {
      await apiFetch(`${API_ENDPOINTS.members}/${encodeURIComponent(deleteTarget.id)}`, {
        method: 'DELETE',
      })
      toast.success(t('members.deletedToast'))
      setDeleteTarget(null)
      await load()
    } catch (err) {
      toast.error(err instanceof Error ? err.message : t('common.deleteFailed'))
    }
  }

  return (
    <div className="flex flex-col gap-6">
      <PageHeader
        title={t('nav.members')}
        actions={
          <Button onClick={openCreate}>
            <PlusIcon data-icon="inline-start" />
            {t('members.newMember')}
          </Button>
        }
      />

      <Card>
        <CardHeader>
          <CardTitle className="text-base tabular-nums">
            {t('members.cardTitle', { count: members.length })}
          </CardTitle>
          <CardDescription>{t('members.cardDesc')}</CardDescription>
        </CardHeader>
        <CardContent className="overflow-x-auto">
          <Table>
            <TableHeader>
              <TableRow>
                <TableHead>{t('auth.username')}</TableHead>
                <TableHead>{t('members.colRole')}</TableHead>
                <TableHead>{t('members.colTeam')}</TableHead>
                <TableHead>{t('common.enabled')}</TableHead>
                <TableHead>{t('members.colLastActive')}</TableHead>
                <TableHead className="text-right">{t('common.actions')}</TableHead>
              </TableRow>
            </TableHeader>
            <TableBody>
              {members.map((m) => (
                <TableRow key={m.id}>
                  <TableCell>
                    <div className="flex flex-col">
                      <span className="font-medium">{m.displayName || m.username}</span>
                      <span className="text-xs text-muted-foreground">
                        {m.displayName && m.displayName !== m.username
                          ? `@${m.username} · ${m.email || '—'}`
                          : m.email || '—'}
                      </span>
                    </div>
                  </TableCell>
                  <TableCell>
                    <Badge
                      variant={
                        m.role === 'root'
                          ? 'default'
                          : m.role === 'admin'
                            ? 'secondary'
                            : 'outline'
                      }
                    >
                      {roleLabel(m.role)}
                    </Badge>
                  </TableCell>
                  <TableCell>{m.department}</TableCell>
                  <TableCell>
                    <Switch
                      checked={m.status === 'active'}
                      disabled={m.role === 'root' || m.id === currentUser?.id}
                      onCheckedChange={() => void toggleStatus(m)}
                      aria-label={m.username}
                    />
                  </TableCell>
                  <TableCell className="text-xs text-muted-foreground tabular-nums">
                    {formatDateTime(m.lastActiveAt, locale)}
                  </TableCell>
                  <TableCell className="text-right">
                    <div className="flex items-center justify-end gap-1">
                      <Button
                        variant="ghost"
                        size="icon-sm"
                        disabled={m.role === 'root' && currentUser?.role !== 'root'}
                        aria-label={t('common.edit')}
                        onClick={() => openEdit(m)}
                      >
                        <PencilIcon />
                      </Button>
                      <Button
                        variant="ghost"
                        size="icon-sm"
                        disabled={m.role === 'root' || m.id === currentUser?.id}
                        aria-label={t('common.delete')}
                        onClick={() => setDeleteTarget(m)}
                      >
                        <Trash2Icon />
                      </Button>
                    </div>
                  </TableCell>
                </TableRow>
              ))}
            </TableBody>
          </Table>
        </CardContent>
      </Card>

      <Sheet
        open={open}
        onOpenChange={(next) => {
          setOpen(next)
          if (!next) setEditing(null)
        }}
      >
        <SheetContent size="xl" className="flex flex-col">
          <SheetHeader>
            <SheetTitle>
              {editing ? t('members.editMember') : t('members.newMember')}
            </SheetTitle>
            <SheetDescription>
              {editing ? t('members.editFormDesc') : t('members.formDesc')}
            </SheetDescription>
          </SheetHeader>
          <form onSubmit={handleSubmit} className="flex min-h-0 flex-1 flex-col">
            <div className="min-h-0 flex-1 overflow-y-auto px-4 py-4">
              <FieldGroup>
                <div className="grid gap-4 sm:grid-cols-2">
                  <Field>
                    <FieldLabel htmlFor="mb-user">{t('auth.username')}</FieldLabel>
                    <Input
                      id="mb-user"
                      value={form.username}
                      disabled={Boolean(editing)}
                      onChange={(e) => setForm((p) => ({ ...p, username: e.target.value }))}
                      required={!editing}
                      minLength={2}
                    />
                  </Field>
                  <Field>
                    <FieldLabel htmlFor="mb-display">{t('members.fieldDisplayName')}</FieldLabel>
                    <Input
                      id="mb-display"
                      value={form.displayName}
                      onChange={(e) => setForm((p) => ({ ...p, displayName: e.target.value }))}
                      placeholder={form.username || t('routes.optional')}
                    />
                  </Field>
                </div>
                <Field>
                  <FieldLabel htmlFor="mb-email">Email</FieldLabel>
                  <Input
                    id="mb-email"
                    type="email"
                    value={form.email}
                    onChange={(e) => setForm((p) => ({ ...p, email: e.target.value }))}
                  />
                </Field>
                <div className="grid gap-4 sm:grid-cols-2">
                  <Field>
                    <FieldLabel htmlFor="mb-role">{t('members.colRole')}</FieldLabel>
                    <Combobox
                      id="mb-role"
                      searchable={false}
                      disabled={roleLocked}
                      value={form.role}
                      onValueChange={(v) => setForm((p) => ({ ...p, role: v as UserRole }))}
                      options={[
                        ...(editing?.role === 'root'
                          ? [{ value: 'root', label: t('role.root') }]
                          : []),
                        {
                          value: 'user',
                          label: t('role.user'),
                          description: t('members.roleUserDesc'),
                        },
                        {
                          value: 'admin',
                          label: t('role.admin'),
                          description: t('members.roleAdminDesc'),
                        },
                      ]}
                    />
                    <FieldDescription>
                      {roleLocked ? t('members.roleLockedDesc') : t('members.rolePermHint')}
                    </FieldDescription>
                  </Field>
                  <Field>
                    <FieldLabel htmlFor="mb-dept">{t('members.colTeam')}</FieldLabel>
                    <Input
                      id="mb-dept"
                      value={form.department}
                      onChange={(e) => setForm((p) => ({ ...p, department: e.target.value }))}
                    />
                  </Field>
                </div>
                {editing && (
                  <Field
                    orientation="horizontal"
                    className="items-center justify-between rounded-lg border p-3"
                  >
                    <FieldLabel htmlFor="mb-status">{t('common.enabled')}</FieldLabel>
                    <Switch
                      id="mb-status"
                      checked={form.status === 'active'}
                      disabled={roleLocked}
                      onCheckedChange={(checked) =>
                        setForm((p) => ({ ...p, status: checked ? 'active' : 'disabled' }))
                      }
                    />
                  </Field>
                )}
                <Field>
                  <FieldLabel htmlFor="mb-pwd">{t('auth.password')}</FieldLabel>
                  <Input
                    id="mb-pwd"
                    type="password"
                    value={form.password}
                    onChange={(e) => setForm((p) => ({ ...p, password: e.target.value }))}
                    placeholder={editing ? t('members.resetPwdHint') : ''}
                    required={!editing}
                    minLength={!editing || form.password ? 6 : undefined}
                  />
                  {editing && <FieldDescription>{t('members.resetPwdHint')}</FieldDescription>}
                </Field>
              </FieldGroup>
            </div>
            <SheetFooter className="flex-row justify-end gap-2 border-t pt-3">
              <Button type="button" variant="outline" onClick={() => setOpen(false)}>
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

      <AlertDialog open={Boolean(deleteTarget)} onOpenChange={(o) => !o && setDeleteTarget(null)}>
        <AlertDialogContent>
          <AlertDialogHeader>
            <AlertDialogTitle>{t('members.deleteTitle', { name: deleteTarget?.username ?? '' })}</AlertDialogTitle>
            <AlertDialogDescription>{t('members.deleteDesc')}</AlertDialogDescription>
          </AlertDialogHeader>
          <AlertDialogFooter>
            <AlertDialogCancel>{t('common.cancel')}</AlertDialogCancel>
            <AlertDialogAction onClick={() => void confirmDelete()}>
              {t('common.confirmDelete')}
            </AlertDialogAction>
          </AlertDialogFooter>
        </AlertDialogContent>
      </AlertDialog>
    </div>
  )
}
