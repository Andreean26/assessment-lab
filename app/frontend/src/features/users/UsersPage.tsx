import { useState } from 'react';
import { keepPreviousData, useMutation, useQuery } from '@tanstack/react-query';
import { useForm } from 'react-hook-form';
import { zodResolver } from '@hookform/resolvers/zod';
import { z } from 'zod';
import { api } from '../../lib/api';
import { queryKeys, queryClient } from '../../lib/query';
import { formatDateTime } from '../../lib/format';
import { ROLE_LABELS } from '../../lib/permissions';
import { useDebouncedValue } from '../../lib/useDebouncedValue';
import { PageHeader } from '../../components/PageHeader';
import { Button } from '../../components/Button';
import { Field, Input, Select } from '../../components/Form';
import { Badge, EmptyState, ErrorState, LoadingState, StatusBadge } from '../../components/Feedback';
import { Modal } from '../../components/Modal';
import { Pagination, Table, TableRow, TableWrap, Td, Th } from '../../components/Table';
import { ProblemAlert } from '../../components/ProblemAlert';
import { useToast } from '../../components/Toast';
import { applyServerFieldErrors } from '../../lib/formErrors';
import { isApiError } from '../../lib/problem';
import type { User } from '../../types/api';

const inviteSchema = z.object({
  email: z
    .string()
    .min(3, 'Email wajib diisi')
    .max(254, 'Email maksimal 254 karakter')
    .regex(/^[^\s@]+@[^\s@]+\.[^\s@]+$/, 'Format email tidak valid'),
  full_name: z.string().min(1, 'Nama wajib diisi').max(150, 'Nama maksimal 150 karakter'),
  role: z.enum(['SUPER_ADMIN', 'ADMIN', 'VIEWER']),
});
type InviteValues = z.infer<typeof inviteSchema>;

const editSchema = z.object({
  full_name: z.string().min(1, 'Nama wajib diisi').max(150, 'Nama maksimal 150 karakter'),
  role: z.enum(['SUPER_ADMIN', 'ADMIN', 'VIEWER']),
  status: z.enum(['', 'ACTIVE', 'DISABLED']),
});
type EditValues = z.infer<typeof editSchema>;

export function UsersPage() {
  const toast = useToast();
  const [page, setPage] = useState(1);
  const [search, setSearch] = useState('');
  const debouncedSearch = useDebouncedValue(search, 300);
  const [role, setRole] = useState('');
  const [status, setStatus] = useState('');
  const [inviteOpen, setInviteOpen] = useState(false);
  const [editTarget, setEditTarget] = useState<User | null>(null);
  const effectiveQuery = debouncedSearch.trim().length >= 2 ? debouncedSearch.trim() : '';

  const query = useQuery({
    queryKey: queryKeys.users({ page, role, status, q: effectiveQuery }),
    queryFn: () =>
      api.users.list({
        page,
        page_size: 20,
        role: role || undefined,
        status: status || undefined,
        q: effectiveQuery || undefined,
      }),
    placeholderData: keepPreviousData,
  });

  const inviteForm = useForm<InviteValues>({
    resolver: zodResolver(inviteSchema),
    defaultValues: { email: '', full_name: '', role: 'ADMIN' },
  });

  const editForm = useForm<EditValues>({
    resolver: zodResolver(editSchema),
    defaultValues: { full_name: '', role: 'ADMIN', status: '' },
  });

  const inviteMutation = useMutation({
    mutationFn: (values: InviteValues) =>
      api.users.invite({ email: values.email.trim(), full_name: values.full_name.trim(), role: values.role }),
    onSuccess: () => {
      setInviteOpen(false);
      inviteForm.reset({ email: '', full_name: '', role: 'ADMIN' });
      toast.push({ tone: 'success', title: 'Undangan dibuat', description: 'Pengguna ditambahkan sebagai INVITED.' });
      void queryClient.invalidateQueries({ queryKey: ['users'] });
    },
    onError: (error) => {
      if (isApiError(error) && error.problem.code === 'USER_ALREADY_EXISTS') {
        inviteForm.setError('email', { type: 'server', message: 'Email pengguna sudah terdaftar.' });
        return;
      }
      applyServerFieldErrors(error, inviteForm.setError, ['email', 'full_name', 'role']);
    },
  });

  const editMutation = useMutation({
    mutationFn: (values: EditValues) => {
      if (!editTarget) throw new Error('Pengguna belum dipilih');
      return api.users.update(editTarget.id, {
        full_name: values.full_name.trim(),
        role: values.role,
        ...(values.status ? { status: values.status as 'ACTIVE' | 'DISABLED' } : {}),
      });
    },
    onSuccess: () => {
      setEditTarget(null);
      toast.push({ tone: 'success', title: 'Pengguna diperbarui' });
      void queryClient.invalidateQueries({ queryKey: ['users'] });
      void queryClient.invalidateQueries({ queryKey: ['me'] });
    },
    onError: (error) => {
      applyServerFieldErrors(error, editForm.setError, ['full_name', 'role', 'status']);
    },
  });

  const openEdit = (user: User) => {
    setEditTarget(user);
    editMutation.reset();
    editForm.reset({
      full_name: user.full_name,
      role: user.role,
      status: user.status === 'DISABLED' ? 'DISABLED' : user.status === 'ACTIVE' ? 'ACTIVE' : '',
    });
  };

  const inviteError = inviteMutation.error;
  const editError = editMutation.error;

  return (
    <div className="space-y-4">
      <PageHeader
        title="Pengguna internal"
        description="Whitelist pengguna Back Office. Undangan baru berstatus INVITED hingga pemilik email login pertama kali dengan Google."
        actions={<Button onClick={() => setInviteOpen(true)}>Undang Pengguna</Button>}
      />

      <div className="grid gap-3 rounded-xl border border-slate-200 bg-white p-4 shadow-sm sm:grid-cols-2 lg:grid-cols-4">
        <Field label="Cari" htmlFor="user-search">
          <Input
            id="user-search"
            value={search}
            onChange={(event) => {
              setSearch(event.target.value);
              setPage(1);
            }}
            placeholder="Nama atau email…"
          />
        </Field>
        <Field label="Role" htmlFor="user-role">
          <Select id="user-role" value={role} onChange={(event) => { setRole(event.target.value); setPage(1); }}>
            <option value="">Semua role</option>
            <option value="SUPER_ADMIN">Super Admin</option>
            <option value="ADMIN">Admin</option>
            <option value="VIEWER">Viewer</option>
          </Select>
        </Field>
        <Field label="Status" htmlFor="user-status">
          <Select id="user-status" value={status} onChange={(event) => { setStatus(event.target.value); setPage(1); }}>
            <option value="">Semua status</option>
            <option value="INVITED">Diundang</option>
            <option value="ACTIVE">Aktif</option>
            <option value="DISABLED">Dinonaktifkan</option>
          </Select>
        </Field>
        <div className="flex items-end">
          <Button
            variant="secondary"
            onClick={() => {
              setSearch('');
              setRole('');
              setStatus('');
              setPage(1);
            }}
          >
            Reset filter
          </Button>
        </div>
      </div>

      {query.isLoading ? (
        <LoadingState label="Memuat pengguna…" />
      ) : query.error ? (
        <ErrorState error={query.error} onRetry={() => void query.refetch()} />
      ) : query.data && query.data.data.length === 0 ? (
        <EmptyState title="Tidak ada pengguna" description="Ubah filter atau undang pengguna baru." />
      ) : (
        <>
          <TableWrap>
            <Table>
              <thead className="bg-slate-50">
                <tr>
                  <Th>Nama</Th>
                  <Th>Email</Th>
                  <Th>Role</Th>
                  <Th>Status</Th>
                  <Th>Terakhir masuk</Th>
                  <Th className="text-right">Aksi</Th>
                </tr>
              </thead>
              <tbody className="divide-y divide-slate-100">
                {query.data?.data.map((user) => (
                  <TableRow key={user.id}>
                    <Td className="font-medium text-slate-900">{user.full_name}</Td>
                    <Td>{user.email}</Td>
                    <Td>
                      <Badge tone={user.role === 'SUPER_ADMIN' ? 'indigo' : user.role === 'ADMIN' ? 'info' : 'neutral'}>
                        {ROLE_LABELS[user.role]}
                      </Badge>
                    </Td>
                    <Td>
                      <StatusBadge kind="user" value={user.status} />
                    </Td>
                    <Td className="whitespace-nowrap text-xs text-slate-500">{formatDateTime(user.last_login_at)}</Td>
                    <Td className="text-right">
                      <Button size="sm" variant="secondary" onClick={() => openEdit(user)}>
                        Ubah
                      </Button>
                    </Td>
                  </TableRow>
                ))}
              </tbody>
            </Table>
          </TableWrap>
          {query.data && (
            <Pagination
              page={query.data.meta.page}
              totalPages={query.data.meta.total_pages}
              totalItems={query.data.meta.total_items}
              onPageChange={setPage}
            />
          )}
        </>
      )}

      <Modal
        open={inviteOpen}
        onClose={() => (inviteMutation.isPending ? undefined : setInviteOpen(false))}
        title="Undang pengguna internal"
        description="Pengguna harus login dengan email Google yang sama untuk mengaktifkan akun."
        dismissable={!inviteMutation.isPending}
        footer={
          <>
            <Button variant="secondary" disabled={inviteMutation.isPending} onClick={() => setInviteOpen(false)}>
              Batal
            </Button>
            <Button
              loading={inviteMutation.isPending}
              onClick={inviteForm.handleSubmit((values) => inviteMutation.mutate(values))}
            >
              Kirim undangan
            </Button>
          </>
        }
      >
        <form
          onSubmit={inviteForm.handleSubmit((values) => inviteMutation.mutate(values))}
          noValidate
          className="space-y-3"
        >
          {inviteError && <ProblemAlert error={inviteError} />}
          <Field
            label="Email Google"
            htmlFor="invite-email"
            required
            error={inviteForm.formState.errors.email?.message}
          >
            <Input
              id="invite-email"
              type="email"
              invalid={!!inviteForm.formState.errors.email}
              {...inviteForm.register('email')}
            />
          </Field>
          <Field
            label="Nama lengkap"
            htmlFor="invite-name"
            required
            error={inviteForm.formState.errors.full_name?.message}
          >
            <Input
              id="invite-name"
              invalid={!!inviteForm.formState.errors.full_name}
              {...inviteForm.register('full_name')}
            />
          </Field>
          <Field label="Role" htmlFor="invite-role" required error={inviteForm.formState.errors.role?.message}>
            <Select id="invite-role" {...inviteForm.register('role')}>
              <option value="ADMIN">Admin</option>
              <option value="VIEWER">Viewer</option>
              <option value="SUPER_ADMIN">Super Admin</option>
            </Select>
          </Field>
        </form>
      </Modal>

      <Modal
        open={editTarget !== null}
        onClose={() => (editMutation.isPending ? undefined : setEditTarget(null))}
        title={`Ubah pengguna${editTarget ? ` — ${editTarget.full_name}` : ''}`}
        description="Perubahan role dan status berlaku setelah status cache 30 detik."
        dismissable={!editMutation.isPending}
        footer={
          <>
            <Button variant="secondary" disabled={editMutation.isPending} onClick={() => setEditTarget(null)}>
              Batal
            </Button>
            <Button
              loading={editMutation.isPending}
              onClick={editForm.handleSubmit((values) => editMutation.mutate(values))}
            >
              Simpan
            </Button>
          </>
        }
      >
        <form
          onSubmit={editForm.handleSubmit((values) => editMutation.mutate(values))}
          noValidate
          className="space-y-3"
        >
          {editError && <ProblemAlert error={editError} />}
          <Field label="Email" htmlFor="edit-email">
            <Input id="edit-email" value={editTarget?.email ?? ''} readOnly disabled />
          </Field>
          <Field
            label="Nama lengkap"
            htmlFor="edit-name"
            required
            error={editForm.formState.errors.full_name?.message}
          >
            <Input id="edit-name" {...editForm.register('full_name')} />
          </Field>
          <Field label="Role" htmlFor="edit-role" required error={editForm.formState.errors.role?.message}>
            <Select id="edit-role" {...editForm.register('role')}>
              <option value="SUPER_ADMIN">Super Admin</option>
              <option value="ADMIN">Admin</option>
              <option value="VIEWER">Viewer</option>
            </Select>
          </Field>
          <Field
            label="Status akses"
            htmlFor="edit-status"
            error={editForm.formState.errors.status?.message}
            hint="Pilih “Tidak berubah” untuk mempertahankan status saat ini."
          >
            <Select id="edit-status" {...editForm.register('status')}>
              <option value="">Tidak berubah</option>
              <option value="ACTIVE">Aktif</option>
              <option value="DISABLED">Dinonaktifkan</option>
            </Select>
          </Field>
          {editTarget && editTarget.status === 'INVITED' && (
            <p className="rounded-lg bg-sky-50 px-3 py-2 text-xs text-sky-800">
              Pengguna masih INVITED. Status akan menjadi ACTIVE otomatis saat login Google pertama.
            </p>
          )}
        </form>
      </Modal>
    </div>
  );
}
