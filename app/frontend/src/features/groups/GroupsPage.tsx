import { useState } from 'react';
import { Link, useSearchParams } from 'react-router-dom';
import { keepPreviousData, useQuery } from '@tanstack/react-query';
import { api } from '../../lib/api';
import { queryKeys } from '../../lib/query';
import { formatDateTime } from '../../lib/format';
import { useCan } from '../../lib/permissions';
import { useDebouncedValue } from '../../lib/useDebouncedValue';
import { PageHeader } from '../../components/PageHeader';
import { EmptyState, ErrorState, LoadingState, StatusBadge } from '../../components/Feedback';
import { Pagination, Table, TableRow, TableWrap, Td, Th } from '../../components/Table';
import { Button, buttonClasses } from '../../components/Button';
import { Field, Input, Select } from '../../components/Form';

export function GroupsPage() {
  const [params, setParams] = useSearchParams();
  const [search, setSearch] = useState('');
  const debouncedSearch = useDebouncedValue(search, 300);
  const canWrite = useCan('groups.write');
  const page = Number(params.get('page') ?? '1') || 1;
  const status = params.get('status') ?? '';
  const phase = params.get('phase') ?? '';
  const divisionId = params.get('division_id') ?? '';
  const effectiveQuery = debouncedSearch.trim().length >= 2 ? debouncedSearch.trim() : '';

  const divisionsQuery = useQuery({
    queryKey: queryKeys.divisions(),
    queryFn: () => api.divisions.list(),
  });

  const query = useQuery({
    queryKey: queryKeys.groups({ page, status, phase, divisionId, q: effectiveQuery }),
    queryFn: () =>
      api.groups.list({
        page,
        page_size: 20,
        status: status || undefined,
        phase: phase || undefined,
        division_id: divisionId || undefined,
        q: effectiveQuery || undefined,
      }),
    placeholderData: keepPreviousData,
  });

  const setFilter = (key: string, value: string) => {
    const next = new URLSearchParams(params);
    if (!value) next.delete(key);
    else next.set(key, value);
    next.delete('page');
    setParams(next, { replace: true });
  };

  const changeSearch = (value: string) => {
    setSearch(value);
    if (params.has('page')) {
      const next = new URLSearchParams(params);
      next.delete('page');
      setParams(next, { replace: true });
    }
  };

  return (
    <div className="space-y-4">
      <PageHeader
        title="Grup Asesmen"
        description="Siklus hidup grup, anggota, soal, bagian ujian, dan pengawasan attempt."
        actions={
          canWrite ? (
            <Link to="/groups/new" className={buttonClasses('primary')}>
              Buat Grup
            </Link>
          ) : undefined
        }
      />

      <div className="grid gap-3 rounded-xl border border-slate-200 bg-white p-4 shadow-sm sm:grid-cols-2 lg:grid-cols-5">
        <Field label="Cari" htmlFor="group-search" className="lg:col-span-2">
          <Input
            id="group-search"
            value={search}
            onChange={(event) => changeSearch(event.target.value)}
            placeholder="Nama grup, minimal 2 karakter…"
          />
        </Field>
        <Field label="Divisi" htmlFor="group-division">
          <Select id="group-division" value={divisionId} onChange={(event) => setFilter('division_id', event.target.value)}>
            <option value="">Semua divisi</option>
            {divisionsQuery.data?.data.map((division) => (
              <option key={division.id} value={division.id}>
                {division.code} — {division.name}
              </option>
            ))}
          </Select>
        </Field>
        <Field label="Status" htmlFor="group-status">
          <Select id="group-status" value={status} onChange={(event) => setFilter('status', event.target.value)}>
            <option value="">Semua status</option>
            <option value="DRAFT">Draf</option>
            <option value="PUBLISHED">Dipublikasikan</option>
            <option value="ARCHIVED">Diarsipkan</option>
          </Select>
        </Field>
        <Field label="Fase" htmlFor="group-phase">
          <Select id="group-phase" value={phase} onChange={(event) => setFilter('phase', event.target.value)}>
            <option value="">Semua fase</option>
            <option value="UPCOMING">Akan datang</option>
            <option value="ONGOING">Berlangsung</option>
            <option value="ENDED">Selesai</option>
          </Select>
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

      {query.isLoading ? (
        <LoadingState label="Memuat grup asesmen…" />
      ) : query.error ? (
        <ErrorState error={query.error} onRetry={() => void query.refetch()} />
      ) : query.data && query.data.data.length === 0 ? (
        <EmptyState
          title="Belum ada grup asesmen"
          description="Buat grup untuk mulai mendaftarkan kandidat dan merakit soal."
          action={
            canWrite ? (
              <Link to="/groups/new" className={buttonClasses('primary', 'sm')}>
                Buat Grup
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
                  <Th>Grup</Th>
                  <Th>Divisi</Th>
                  <Th>Status</Th>
                  <Th>Fase</Th>
                  <Th>Jadwal</Th>
                  <Th>Kandidat / Soal</Th>
                  <Th>Poin</Th>
                  <Th className="text-right">Aksi</Th>
                </tr>
              </thead>
              <tbody className="divide-y divide-slate-100">
                {query.data?.data.map((group) => (
                  <TableRow key={group.id}>
                    <Td>
                      <Link to={`/groups/${group.id}`} className="font-medium text-slate-900 hover:text-indigo-700">
                        {group.name}
                      </Link>
                      <p className="mt-0.5 text-[11px] text-slate-500">v{group.version}</p>
                    </Td>
                    <Td>
                      <span className="font-mono text-xs text-slate-500">{group.division_code}</span>
                      <span className="block text-xs text-slate-500">{group.division_name}</span>
                    </Td>
                    <Td>
                      <StatusBadge kind="group" value={group.status} />
                    </Td>
                    <Td>{group.phase ? <StatusBadge kind="phase" value={group.phase} /> : '—'}</Td>
                    <Td className="whitespace-nowrap text-xs text-slate-500">
                      {formatDateTime(group.start_at)}
                      <br />
                      {formatDateTime(group.end_at)}
                    </Td>
                    <Td className="whitespace-nowrap text-xs text-slate-600">
                      {group.candidates_count} / {group.questions_count}
                    </Td>
                    <Td className="text-xs text-slate-600">{group.total_points}</Td>
                    <Td className="text-right">
                      <Link to={`/groups/${group.id}`} className={buttonClasses('secondary', 'sm')}>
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
              onPageChange={(next) => {
                const search = new URLSearchParams(params);
                if (next <= 1) search.delete('page');
                else search.set('page', String(next));
                setParams(search, { replace: true });
              }}
            />
          )}
        </>
      )}
    </div>
  );
}
