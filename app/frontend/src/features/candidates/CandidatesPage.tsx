import { useState } from 'react';
import { Link, useSearchParams } from 'react-router-dom';
import { keepPreviousData, useQuery } from '@tanstack/react-query';
import { api } from '../../lib/api';
import { queryKeys } from '../../lib/query';
import { formatDateTime } from '../../lib/format';
import { useCan } from '../../lib/permissions';
import { useDebouncedValue } from '../../lib/useDebouncedValue';
import { PageHeader } from '../../components/PageHeader';
import { EmptyState, ErrorState, LoadingState, MaskedPiiBadge, StatusBadge, ViewerMaskBanner } from '../../components/Feedback';
import { Pagination, Table, TableWrap, Td, Th, TableRow } from '../../components/Table';
import { Button, buttonClasses } from '../../components/Button';
import { Field, Input, Select } from '../../components/Form';

export function CandidatesPage() {
  const [params, setParams] = useSearchParams();
  const [search, setSearch] = useState('');
  const debouncedSearch = useDebouncedValue(search, 300);
  const status = params.get('status') ?? '';
  const page = Number(params.get('page') ?? '1') || 1;
  const canWrite = useCan('candidates.write');
  const canReadPii = useCan('candidates.read_pii');
  const effectiveQuery = debouncedSearch.trim().length >= 2 ? debouncedSearch.trim() : '';

  const query = useQuery({
    queryKey: queryKeys.candidates({ page, status, q: effectiveQuery }),
    queryFn: () =>
      api.candidates.list({
        page,
        page_size: 20,
        status: status || undefined,
        q: effectiveQuery || undefined,
      }),
    placeholderData: keepPreviousData,
  });

  const updateParams = (next: { page?: number; status?: string; q?: string }) => {
    const search = new URLSearchParams(params);
    if (next.page !== undefined) {
      if (next.page <= 1) search.delete('page');
      else search.set('page', String(next.page));
    }
    if (next.status !== undefined) {
      if (!next.status) search.delete('status');
      else search.set('status', next.status);
      search.delete('page');
    }
    setParams(search, { replace: true });
  };

  const changeSearch = (value: string) => {
    setSearch(value);
    if (params.has('page')) updateParams({ page: 1 });
  };

  return (
    <div className="space-y-4">
      <PageHeader
        title="Kandidat"
        description="Data kandidat beserta status keanggotaan grup asesmen. Pencarian memakai trigram dengan minimal 2 karakter."
        actions={
          canWrite ? (
            <Link to="/candidates/new" className={buttonClasses('primary')}>
              Tambah Kandidat
            </Link>
          ) : undefined
        }
      />

      {!canReadPii && <ViewerMaskBanner />}

      <div className="flex flex-wrap items-end gap-3 rounded-xl border border-slate-200 bg-white p-4 shadow-sm">
        <Field label="Cari" htmlFor="candidate-search" className="w-full sm:w-72" hint={canReadPii ? 'Nama atau email, minimal 2 karakter.' : 'Viewer hanya dapat mencari nama.'}>
          <Input
            id="candidate-search"
            value={search}
            onChange={(event) => changeSearch(event.target.value)}
            placeholder="Nama kandidat…"
          />
        </Field>
        <Field label="Status" htmlFor="candidate-status" className="w-full sm:w-44">
          <Select
            id="candidate-status"
            value={status}
            onChange={(event) => updateParams({ status: event.target.value })}
          >
            <option value="">Semua status</option>
            <option value="ACTIVE">Aktif</option>
            <option value="INACTIVE">Nonaktif</option>
          </Select>
        </Field>
        <Button
          variant="secondary"
          onClick={() => {
            setSearch('');
            updateParams({ status: '' });
          }}
        >
          Reset filter
        </Button>
      </div>

      {query.isLoading ? (
        <LoadingState label="Memuat kandidat…" />
      ) : query.error ? (
        <ErrorState error={query.error} onRetry={() => void query.refetch()} />
      ) : query.data && query.data.data.length === 0 ? (
        <EmptyState
          title="Belum ada kandidat"
          description="Tambahkan kandidat baru atau ubah filter pencarian Anda."
          action={
            canWrite ? (
              <Link to="/candidates/new" className={buttonClasses('primary', 'sm')}>
                Tambah Kandidat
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
                  <Th>Nama</Th>
                  <Th>Email</Th>
                  <Th>Telepon</Th>
                  <Th>Status</Th>
                  <Th>Diperbarui</Th>
                  <Th className="text-right">Aksi</Th>
                </tr>
              </thead>
              <tbody className="divide-y divide-slate-100">
                {query.data?.data.map((candidate) => (
                  <TableRow key={candidate.id}>
                    <Td>
                      <div className="flex items-center gap-2">
                        <Link
                          to={`/candidates/${candidate.id}`}
                          className="font-medium text-slate-900 hover:text-indigo-700"
                        >
                          {candidate.full_name}
                        </Link>
                        {candidate.anonymized_at && (
                          <span className="rounded bg-slate-100 px-1.5 py-0.5 text-[10px] font-medium text-slate-500">
                            anonim
                          </span>
                        )}
                      </div>
                      <p className="mt-0.5 font-mono text-[11px] text-slate-400">{candidate.id}</p>
                    </Td>
                    <Td>
                      <span className={candidate.pii_masked ? 'italic text-slate-500' : ''}>{candidate.email}</span>
                      {candidate.pii_masked && (
                        <span className="ml-2 inline-block align-middle">
                          <MaskedPiiBadge />
                        </span>
                      )}
                    </Td>
                    <Td className="whitespace-nowrap">{candidate.phone ?? '—'}</Td>
                    <Td>
                      <StatusBadge kind="entity" value={candidate.status} />
                    </Td>
                    <Td className="whitespace-nowrap text-xs text-slate-500">{formatDateTime(candidate.updated_at)}</Td>
                    <Td className="text-right">
                      <Link to={`/candidates/${candidate.id}`} className={buttonClasses('secondary', 'sm')}>
                        Detail
                      </Link>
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
    </div>
  );
}
