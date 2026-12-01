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
import { Badge, EmptyState, ErrorState, LoadingState, StatusBadge } from '../../components/Feedback';
import { Modal } from '../../components/Modal';
import { ProblemAlert } from '../../components/ProblemAlert';
import { Table, TableRow, TableWrap, Td, Th } from '../../components/Table';
import { useToast } from '../../components/Toast';
import { applyServerFieldErrors } from '../../lib/formErrors';
import { isApiError } from '../../lib/problem';
import type { Category } from '../../types/api';

const createSchema = z.object({
  code: z
    .string()
    .regex(/^[A-Z][A-Z0-9_]{1,29}$/, 'Kode 2–30 karakter, diawali huruf kapital'),
  name: z.string().min(2, 'Nama minimal 2 karakter').max(100, 'Nama maksimal 100 karakter'),
});
type CreateValues = z.infer<typeof createSchema>;

const editSchema = z.object({
  name: z.string().min(2, 'Nama minimal 2 karakter').max(100, 'Nama maksimal 100 karakter'),
  status: z.enum(['ACTIVE', 'INACTIVE']),
});
type EditValues = z.infer<typeof editSchema>;

export function CategoriesPage() {
  const toast = useToast();
  const canManage = useCan('categories.manage');
  const [statusFilter, setStatusFilter] = useState('');
  const [createOpen, setCreateOpen] = useState(false);
  const [editTarget, setEditTarget] = useState<Category | null>(null);

  const query = useQuery({
    queryKey: queryKeys.categories({ status: statusFilter }),
    queryFn: () => api.categories.list({ status: statusFilter || undefined }),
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
      api.categories.create({ code: values.code.trim(), name: values.name.trim() }),
    onSuccess: () => {
      setCreateOpen(false);
      createForm.reset({ code: '', name: '' });
      toast.push({ tone: 'success', title: 'Kategori dibuat' });
      void queryClient.invalidateQueries({ queryKey: ['categories'] });
    },
    onError: (error) => {
      if (isApiError(error) && error.problem.code === 'CATEGORY_CODE_ALREADY_EXISTS') {
        createForm.setError('code', { type: 'server', message: 'Kode kategori sudah dipakai.' });
        return;
      }
      applyServerFieldErrors(error, createForm.setError, ['code', 'name']);
    },
  });

  const editMutation = useMutation({
    mutationFn: (values: EditValues) =>
      editTarget
        ? api.categories.update(editTarget.id, { name: values.name.trim(), status: values.status })
        : Promise.reject(new Error('Kategori belum dipilih')),
    onSuccess: () => {
      setEditTarget(null);
      toast.push({ tone: 'success', title: 'Kategori diperbarui' });
      void queryClient.invalidateQueries({ queryKey: ['categories'] });
    },
    onError: (error) => {
      applyServerFieldErrors(error, editForm.setError, ['name', 'status']);
    },
  });

  const openEdit = (category: Category) => {
    setEditTarget(category);
    editMutation.reset();
    editForm.reset({ name: category.name, status: category.status });
  };

  return (
    <div className="space-y-4">
      <PageHeader
        title="Kategori Ujian"
        description="Kategori Phase 2 untuk mengklasifikasikan bagian ujian. Kategori nonaktif tidak dapat dipilih pada bagian baru."
        actions={
          canManage ? <Button onClick={() => setCreateOpen(true)}>Tambah Kategori</Button> : undefined
        }
      />

      <div className="flex flex-wrap items-end gap-3 rounded-xl border border-slate-200 bg-white p-4 shadow-sm">
        <Field label="Status" htmlFor="category-status-filter" className="w-full sm:w-48">
          <Select
            id="category-status-filter"
            value={statusFilter}
            onChange={(event) => setStatusFilter(event.target.value)}
          >
            <option value="">Semua status</option>
            <option value="ACTIVE">Aktif</option>
            <option value="INACTIVE">Nonaktif</option>
          </Select>
        </Field>
        {!canManage && <Badge tone="neutral">Hanya baca</Badge>}
      </div>

      {query.isLoading ? (
        <LoadingState label="Memuat kategori…" />
      ) : query.error ? (
        <ErrorState error={query.error} onRetry={() => void query.refetch()} />
      ) : query.data && query.data.data.length === 0 ? (
        <EmptyState
          title="Belum ada kategori"
          description="Kategori dipakai untuk memberi label bagian ujian (misalnya Psikotes atau Tech)."
          action={canManage ? <Button size="sm" onClick={() => setCreateOpen(true)}>Tambah Kategori</Button> : undefined}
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
              {query.data?.data.map((category) => (
                <TableRow key={category.id}>
                  <Td className="font-mono text-xs font-semibold text-slate-700">{category.code}</Td>
                  <Td className="font-medium text-slate-900">{category.name}</Td>
                  <Td>
                    <StatusBadge kind="entity" value={category.status} />
                  </Td>
                  <Td className="whitespace-nowrap text-xs text-slate-500">{formatDateTime(category.created_at)}</Td>
                  <Td className="text-right">
                    {canManage ? (
                      <Button size="sm" variant="secondary" onClick={() => openEdit(category)}>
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
        title="Tambah kategori"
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
            htmlFor="category-code"
            required
            error={createForm.formState.errors.code?.message}
            hint="Contoh: PSIKOTES, TECH"
          >
            <Input
              id="category-code"
              className="font-mono uppercase"
              invalid={!!createForm.formState.errors.code}
              {...createForm.register('code', {
                setValueAs: (value: string) => value.toUpperCase(),
              })}
            />
          </Field>
          <Field label="Nama" htmlFor="category-name" required error={createForm.formState.errors.name?.message}>
            <Input id="category-name" {...createForm.register('name')} />
          </Field>
        </form>
      </Modal>

      <Modal
        open={editTarget !== null}
        onClose={() => (editMutation.isPending ? undefined : setEditTarget(null))}
        title="Ubah kategori"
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
          <Field label="Kode" htmlFor="category-edit-code">
            <Input id="category-edit-code" value={editTarget?.code ?? ''} readOnly disabled className="font-mono" />
          </Field>
          <Field label="Nama" htmlFor="category-edit-name" required error={editForm.formState.errors.name?.message}>
            <Input id="category-edit-name" {...editForm.register('name')} />
          </Field>
          <Field label="Status" htmlFor="category-edit-status" error={editForm.formState.errors.status?.message}>
            <Select id="category-edit-status" {...editForm.register('status')}>
              <option value="ACTIVE">Aktif</option>
              <option value="INACTIVE">Nonaktif</option>
            </Select>
          </Field>
        </form>
      </Modal>
    </div>
  );
}
