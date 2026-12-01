import { useState } from 'react';
import { useMutation, useQuery } from '@tanstack/react-query';
import { useForm } from 'react-hook-form';
import { zodResolver } from '@hookform/resolvers/zod';
import { z } from 'zod';
import { api } from '../../lib/api';
import { queryKeys, queryClient } from '../../lib/query';
import { formatDateTime } from '../../lib/format';
import { useCan } from '../../lib/permissions';
import { PageHeader } from '../../components/PageHeader';
import { Button } from '../../components/Button';
import { Field, Input, Select } from '../../components/Form';
import { EmptyState, ErrorState, LoadingState, StatusBadge } from '../../components/Feedback';
import { Modal } from '../../components/Modal';
import { ProblemAlert } from '../../components/ProblemAlert';
import { Table, TableRow, TableWrap, Td, Th } from '../../components/Table';
import { useToast } from '../../components/Toast';
import { applyServerFieldErrors } from '../../lib/formErrors';
import { isApiError } from '../../lib/problem';
import type { Division } from '../../types/api';

const createSchema = z.object({
  code: z
    .string()
    .regex(/^[A-Z0-9_]{2,32}$/, 'Kode 2–32 karakter: huruf kapital, angka, atau garis bawah'),
  name: z.string().min(2, 'Nama minimal 2 karakter').max(100, 'Nama maksimal 100 karakter'),
});
type CreateValues = z.infer<typeof createSchema>;

const editSchema = z.object({
  name: z.string().min(2, 'Nama minimal 2 karakter').max(100, 'Nama maksimal 100 karakter'),
  status: z.enum(['ACTIVE', 'INACTIVE']),
});
type EditValues = z.infer<typeof editSchema>;

export function DivisionsPage() {
  const toast = useToast();
  const canManage = useCan('divisions.manage');
  const [statusFilter, setStatusFilter] = useState('');
  const [createOpen, setCreateOpen] = useState(false);
  const [editTarget, setEditTarget] = useState<Division | null>(null);

  const query = useQuery({
    queryKey: queryKeys.divisions({ status: statusFilter }),
    queryFn: () => api.divisions.list({ status: statusFilter || undefined }),
  });

  const createForm = useForm<CreateValues>({
    resolver: zodResolver(createSchema),
    defaultValues: { code: '', name: '' },
  });
  const editForm = useForm<EditValues>({
    resolver: zodResolver(editSchema),
    defaultValues: { name: '', status: 'ACTIVE' },
  });

  const createMutation = useMutation({
    mutationFn: (values: CreateValues) =>
      api.divisions.create({ code: values.code.trim(), name: values.name.trim() }),
    onSuccess: () => {
      setCreateOpen(false);
      createForm.reset({ code: '', name: '' });
      toast.push({ tone: 'success', title: 'Divisi dibuat' });
      void queryClient.invalidateQueries({ queryKey: ['divisions'] });
    },
    onError: (error) => {
      if (isApiError(error) && error.problem.code === 'DIVISION_CODE_ALREADY_EXISTS') {
        createForm.setError('code', { type: 'server', message: 'Kode divisi sudah dipakai.' });
        return;
      }
      applyServerFieldErrors(error, createForm.setError, ['code', 'name']);
    },
  });

  const editMutation = useMutation({
    mutationFn: (values: EditValues) =>
      editTarget
        ? api.divisions.update(editTarget.id, { name: values.name.trim(), status: values.status })
        : Promise.reject(new Error('Divisi belum dipilih')),
    onSuccess: () => {
      setEditTarget(null);
      toast.push({ tone: 'success', title: 'Divisi diperbarui' });
      void queryClient.invalidateQueries({ queryKey: ['divisions'] });
    },
    onError: (error) => {
      applyServerFieldErrors(error, editForm.setError, ['name', 'status']);
    },
  });

  const openEdit = (division: Division) => {
    setEditTarget(division);
    editMutation.reset();
    editForm.reset({ name: division.name, status: division.status });
  };

  return (
    <div className="space-y-4">
      <PageHeader
        title="Divisi"
        description="Divisi pemilik grup asesmen. Divisi nonaktif tidak dapat dipilih untuk grup baru."
        actions={canManage ? <Button onClick={() => setCreateOpen(true)}>Tambah Divisi</Button> : undefined}
      />

      <div className="flex flex-wrap items-end gap-3 rounded-xl border border-slate-200 bg-white p-4 shadow-sm">
        <Field label="Status" htmlFor="division-status-filter" className="w-full sm:w-48">
          <Select
            id="division-status-filter"
            value={statusFilter}
            onChange={(event) => setStatusFilter(event.target.value)}
          >
            <option value="">Semua status</option>
            <option value="ACTIVE">Aktif</option>
            <option value="INACTIVE">Nonaktif</option>
          </Select>
        </Field>
      </div>

      {query.isLoading ? (
        <LoadingState label="Memuat divisi…" />
      ) : query.error ? (
        <ErrorState error={query.error} onRetry={() => void query.refetch()} />
      ) : query.data && query.data.data.length === 0 ? (
        <EmptyState
          title="Belum ada divisi"
          description="Tambahkan divisi sebelum membuat grup asesmen."
          action={canManage ? <Button size="sm" onClick={() => setCreateOpen(true)}>Tambah Divisi</Button> : undefined}
        />
      ) : (
        <TableWrap>
          <Table>
            <thead className="bg-slate-50">
              <tr>
                <Th>Kode</Th>
                <Th>Nama</Th>
                <Th>Status</Th>
                <Th>Dibuat</Th>
                <Th className="text-right">Aksi</Th>
              </tr>
            </thead>
            <tbody className="divide-y divide-slate-100">
              {query.data?.data.map((division) => (
                <TableRow key={division.id}>
                  <Td className="font-mono text-xs font-semibold text-slate-700">{division.code}</Td>
                  <Td className="font-medium text-slate-900">{division.name}</Td>
                  <Td>
                    <StatusBadge kind="entity" value={division.status} />
                  </Td>
                  <Td className="whitespace-nowrap text-xs text-slate-500">{formatDateTime(division.created_at)}</Td>
                  <Td className="text-right">
                    {canManage ? (
                      <Button size="sm" variant="secondary" onClick={() => openEdit(division)}>
                        Ubah
                      </Button>
                    ) : (
                      <span className="text-xs text-slate-400">Hanya baca</span>
                    )}
                  </Td>
                </TableRow>
              ))}
            </tbody>
          </Table>
        </TableWrap>
      )}

      <Modal
        open={createOpen}
        onClose={() => (createMutation.isPending ? undefined : setCreateOpen(false))}
        title="Tambah divisi"
        dismissable={!createMutation.isPending}
        footer={
          <>
            <Button variant="secondary" disabled={createMutation.isPending} onClick={() => setCreateOpen(false)}>
              Batal
            </Button>
            <Button
              loading={createMutation.isPending}
              onClick={createForm.handleSubmit((values) => createMutation.mutate(values))}
            >
              Simpan
            </Button>
          </>
        }
      >
        <form
          onSubmit={createForm.handleSubmit((values) => createMutation.mutate(values))}
          noValidate
          className="space-y-3"
        >
          {createMutation.error && <ProblemAlert error={createMutation.error} />}
          <Field
            label="Kode"
            htmlFor="division-code"
            required
            error={createForm.formState.errors.code?.message}
            hint="Contoh: BACKEND, MOBILE_APPS"
          >
            <Input
              id="division-code"
              className="font-mono uppercase"
              invalid={!!createForm.formState.errors.code}
              {...createForm.register('code', {
                setValueAs: (value: string) => value.toUpperCase(),
              })}
            />
          </Field>
          <Field label="Nama" htmlFor="division-name" required error={createForm.formState.errors.name?.message}>
            <Input id="division-name" {...createForm.register('name')} />
          </Field>
        </form>
      </Modal>

      <Modal
        open={editTarget !== null}
        onClose={() => (editMutation.isPending ? undefined : setEditTarget(null))}
        title="Ubah divisi"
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
          {editMutation.error && <ProblemAlert error={editMutation.error} />}
          <Field label="Kode" htmlFor="division-edit-code">
            <Input id="division-edit-code" value={editTarget?.code ?? ''} readOnly disabled className="font-mono" />
          </Field>
          <Field label="Nama" htmlFor="division-edit-name" required error={editForm.formState.errors.name?.message}>
            <Input id="division-edit-name" {...editForm.register('name')} />
          </Field>
          <Field label="Status" htmlFor="division-edit-status" error={editForm.formState.errors.status?.message}>
            <Select id="division-edit-status" {...editForm.register('status')}>
              <option value="ACTIVE">Aktif</option>
              <option value="INACTIVE">Nonaktif</option>
            </Select>
          </Field>
        </form>
      </Modal>
    </div>
  );
}
