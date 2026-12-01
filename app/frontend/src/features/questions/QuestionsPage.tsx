import { useState } from 'react';
import { Link, useSearchParams } from 'react-router-dom';
import { keepPreviousData, useMutation, useQuery } from '@tanstack/react-query';
import { api } from '../../lib/api';
import { queryKeys, queryClient } from '../../lib/query';
import { formatDateTime, truncate } from '../../lib/format';
import { useCan } from '../../lib/permissions';
import { useDebouncedValue } from '../../lib/useDebouncedValue';
import { PageHeader } from '../../components/PageHeader';
import { EmptyState, ErrorState, LoadingState, StatusBadge, ViewerMaskBanner } from '../../components/Feedback';
import { Pagination, Table, TableRow, TableWrap, Td, Th } from '../../components/Table';
import { Button, buttonClasses } from '../../components/Button';
import { Field, Input, Select } from '../../components/Form';
import { ConfirmDialog } from '../../components/Modal';
import { ProblemAlert } from '../../components/ProblemAlert';
import { useToast } from '../../components/Toast';
import type { Question } from '../../types/api';

export function QuestionsPage() {
  const [params, setParams] = useSearchParams();
  const [search, setSearch] = useState('');
  const [deleteTarget, setDeleteTarget] = useState<Question | null>(null);
  const debouncedSearch = useDebouncedValue(search, 300);
  const toast = useToast();
  const canWrite = useCan('questions.write');
  const canReadKey = useCan('questions.read_answer_key');
  const page = Number(params.get('page') ?? '1') || 1;
  const type = params.get('type') ?? '';
  const difficulty = params.get('difficulty') ?? '';
  const status = params.get('status') ?? '';
  const tag = params.get('tag') ?? '';
  const effectiveQuery = debouncedSearch.trim().length >= 2 ? debouncedSearch.trim() : '';

  const query = useQuery({
    queryKey: queryKeys.questions({ page, type, difficulty, status, tag, q: effectiveQuery }),
    queryFn: () =>
      api.questions.list({
        page,
        page_size: 20,
        type: type || undefined,
        difficulty: difficulty || undefined,
        status: status || undefined,
        tag: tag || undefined,
        q: effectiveQuery || undefined,
      }),
    placeholderData: keepPreviousData,
  });

  const updateParams = (next: Record<string, string | number | undefined>) => {
    const searchParams = new URLSearchParams(params);
    for (const [key, value] of Object.entries(next)) {
      if (value === undefined || value === '' || value === 1) searchParams.delete(key);
      else searchParams.set(key, String(value));
    }
    if (!('page' in next)) searchParams.delete('page');
    setParams(searchParams, { replace: true });
  };

  const changeSearch = (value: string) => {
    setSearch(value);
    if (params.has('page')) updateParams({ page: 1 });
  };

  const deleteMutation = useMutation({
    mutationFn: (id: string) => api.questions.remove(id),
    onSuccess: () => {
      setDeleteTarget(null);
      toast.push({ tone: 'success', title: 'Soal dihapus (soft delete)' });
      void queryClient.invalidateQueries({ queryKey: ['questions'] });
    },
  });

  return (
    <div className="space-y-4">
      <PageHeader
        title="Bank Soal"
        description="Soal aktif beserta tipe, tingkat kesulitan, dan jumlah grup yang memakai. Soal yang dihapus mempertahankan riwayat grup."
        actions={
          canWrite ? (
            <Link to="/questions/new" className={buttonClasses('primary')}>
              Buat Soal
            </Link>
          ) : undefined
        }
      />

      {!canReadKey && <ViewerMaskBanner />}

      <div className="grid gap-3 rounded-xl border border-slate-200 bg-white p-4 shadow-sm sm:grid-cols-2 lg:grid-cols-5">
        <Field label="Cari" htmlFor="question-search" className="lg:col-span-2">
          <Input
            id="question-search"
            value={search}
            onChange={(event) => changeSearch(event.target.value)}
            placeholder="Teks soal, minimal 2 karakter…"
          />
        </Field>
        <Field label="Tipe" htmlFor="question-type">
          <Select id="question-type" value={type} onChange={(event) => updateParams({ type: event.target.value })}>
            <option value="">Semua tipe</option>
            <option value="MULTIPLE_CHOICE">Pilihan ganda</option>
            <option value="ESSAY">Essay</option>
            <option value="WEIGHTED_CHOICE">Pilihan berbobot</option>
            <option value="CODING">Coding</option>
          </Select>
        </Field>
        <Field label="Kesulitan" htmlFor="question-difficulty">
          <Select
            id="question-difficulty"
            value={difficulty}
            onChange={(event) => updateParams({ difficulty: event.target.value })}
          >
            <option value="">Semua</option>
            <option value="EASY">Mudah</option>
            <option value="MEDIUM">Sedang</option>
            <option value="HARD">Sulit</option>
          </Select>
        </Field>
        <Field label="Status" htmlFor="question-status">
          <Select id="question-status" value={status} onChange={(event) => updateParams({ status: event.target.value })}>
            <option value="">Semua status</option>
            <option value="ACTIVE">Aktif</option>
            <option value="INACTIVE">Nonaktif</option>
          </Select>
        </Field>
        <Field label="Tag" htmlFor="question-tag">
          <Input
            id="question-tag"
            value={tag}
            onChange={(event) => updateParams({ tag: event.target.value })}
            placeholder="postgresql"
          />
        </Field>
        <div className="flex items-end">
          <Button
            variant="secondary"
            onClick={() => {
              setSearch('');
              setParams(new URLSearchParams(), { replace: true });
            }}
          >
            Reset filter
          </Button>
        </div>
      </div>

      {deleteMutation.error && <ProblemAlert error={deleteMutation.error} />}

      {query.isLoading ? (
        <LoadingState label="Memuat bank soal…" />
      ) : query.error ? (
        <ErrorState error={query.error} onRetry={() => void query.refetch()} />
      ) : query.data && query.data.data.length === 0 ? (
        <EmptyState
          title="Tidak ada soal"
          description="Ubah filter atau buat soal baru untuk mengisi bank soal."
          action={
            canWrite ? (
              <Link to="/questions/new" className={buttonClasses('primary', 'sm')}>
                Buat Soal
              </Link>
            ) : undefined
          }
        />
      ) : (
        <>
          <TableWrap>
            <Table>
              <thead className="bg-slate-50">
                <tr>
                  <Th>Soal</Th>
                  <Th>Tipe</Th>
                  <Th>Kesulitan</Th>
                  <Th>Status</Th>
                  <Th>Dipakai</Th>
                  <Th>Diperbarui</Th>
                  <Th className="text-right">Aksi</Th>
                </tr>
              </thead>
              <tbody className="divide-y divide-slate-100">
                {query.data?.data.map((question) => (
                  <TableRow key={question.id}>
                    <Td className="max-w-md">
                      <Link
                        to={`/questions/${question.id}`}
                        className="font-medium text-slate-900 hover:text-indigo-700"
                      >
                        {truncate(question.body, 110)}
                      </Link>
                      <div className="mt-1 flex flex-wrap gap-1">
                        {question.tags.map((item) => (
                          <span key={item} className="rounded bg-slate-100 px-1.5 py-0.5 text-[10px] text-slate-600">
                            {item}
                          </span>
                        ))}
                        {question.attachments.length > 0 && (
                          <span className="rounded bg-sky-50 px-1.5 py-0.5 text-[10px] text-sky-700">
                            {question.attachments.length} gambar
                          </span>
                        )}
                      </div>
                    </Td>
                    <Td>
                      <StatusBadge kind="questionType" value={question.type} />
                    </Td>
                    <Td>
                      <StatusBadge kind="difficulty" value={question.difficulty} />
                    </Td>
                    <Td>
                      <StatusBadge kind="entity" value={question.status} />
                    </Td>
                    <Td className="whitespace-nowrap text-xs text-slate-600">{question.used_in_groups_count} grup</Td>
                    <Td className="whitespace-nowrap text-xs text-slate-500">{formatDateTime(question.updated_at)}</Td>
                    <Td className="text-right">
                      <div className="flex flex-wrap justify-end gap-1">
                        <Link to={`/questions/${question.id}`} className={buttonClasses('secondary', 'sm')}>
                          Detail
                        </Link>
                        {canWrite && (
                          <Link to={`/questions/${question.id}/edit`} className={buttonClasses('secondary', 'sm')}>
                            Edit
                          </Link>
                        )}
                        {canWrite && (
                          <Button size="sm" variant="ghost" onClick={() => setDeleteTarget(question)}>
                            Hapus
                          </Button>
                        )}
                      </div>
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
              onPageChange={(next) => updateParams({ page: next })}
            />
          )}
        </>
      )}

      <ConfirmDialog
        open={deleteTarget !== null}
        onClose={() => (deleteMutation.isPending ? undefined : setDeleteTarget(null))}
        onConfirm={() => deleteTarget && deleteMutation.mutate(deleteTarget.id)}
        title="Hapus soal ini?"
        description="Soal akan di-soft-delete dan tidak muncul di bank soal. Riwayat pemakaian pada grup yang sudah ada tetap dipertahankan."
        confirmLabel="Hapus soal"
        tone="danger"
        busy={deleteMutation.isPending}
      >
        {deleteTarget && (
          <div className="space-y-2 text-sm text-slate-700">
            <p className="rounded-lg bg-slate-50 px-3 py-2">{truncate(deleteTarget.body, 220)}</p>
            {deleteTarget.used_in_groups_count > 0 && (
              <p className="text-xs text-amber-800">
                Soal ini dipakai pada {deleteTarget.used_in_groups_count} grup. Snapshot grup yang
                sudah dipublikasikan tidak berubah.
              </p>
            )}
            {deleteMutation.error && <ProblemAlert error={deleteMutation.error} compact />}
          </div>
        )}
      </ConfirmDialog>
    </div>
  );
}
