import { useState } from 'react';
import { useQuery } from '@tanstack/react-query';
import { Link } from 'react-router-dom';
import { api } from '../../lib/api';
import { queryKeys } from '../../lib/query';
import { formatCountdown, formatDateTime, formatRemaining } from '../../lib/format';
import { SectionCard } from '../../components/PageHeader';
import { Badge, ErrorState, LoadingState, MaskedPiiBadge, StatusBadge } from '../../components/Feedback';
import { Pagination, Table, TableWrap, Td, Th } from '../../components/Table';

export function GroupMonitorCard({ groupId }: { groupId: string }) {
  const [page, setPage] = useState(1);
  const query = useQuery({
    queryKey: [...queryKeys.groupMonitor(groupId), page],
    queryFn: () => api.groups.monitor(groupId, { page, page_size: 20 }),
    refetchInterval: 10_000,
    refetchIntervalInBackground: false,
  });

  return (
    <SectionCard
      title="Live monitor"
      description="Status, sisa waktu, heartbeat, sinyal, dan flag per attempt. Diperbarui otomatis setiap 10 detik."
      actions={
        <span className="flex items-center gap-1.5 text-xs text-slate-500">
          <span className="h-2 w-2 animate-pulse rounded-full bg-emerald-500" />
          Polling 10 detik
          {query.data?.server_now && (
            <span className="text-slate-400">· jam server {formatDateTime(query.data.server_now)}</span>
          )}
        </span>
      }
    >
      {query.isLoading ? (
        <LoadingState label="Memuat monitor…" />
      ) : query.error ? (
        <ErrorState error={query.error} onRetry={() => void query.refetch()} />
      ) : query.data && query.data.data.length === 0 ? (
        <p className="py-4 text-sm text-slate-500">
          Belum ada kandidat pada grup ini. Monitor menampilkan semua kandidat grup, termasuk yang
          belum memulai ujian.
        </p>
      ) : (
        <>
          <TableWrap>
            <Table>
              <thead className="bg-slate-50">
                <tr>
                  <Th>Kandidat</Th>
                  <Th>Bagian</Th>
                  <Th>Status</Th>
                  <Th>Sisa waktu</Th>
                  <Th>Heartbeat</Th>
                  <Th>Sinyal / Flag</Th>
                  <Th className="text-right">Aksi</Th>
                </tr>
              </thead>
              <tbody className="divide-y divide-slate-100">
                {query.data?.data.map((row) => (
                  <tr key={`${row.candidate_id}-${row.section_id ?? 'none'}`} className="hover:bg-slate-50/70">
                    <Td>
                      <span className="font-medium text-slate-900">{row.candidate_full_name}</span>
                      <span className="mt-0.5 flex items-center gap-1.5 text-xs text-slate-500">
                        {row.candidate_email}
                        {row.pii_masked && <MaskedPiiBadge />}
                      </span>
                    </Td>
                    <Td className="text-xs text-slate-600">
                      {row.section_title || '—'}
                      {row.extension_minutes > 0 && (
                        <span className="mt-0.5 block text-[11px] text-amber-700">
                          +{row.extension_minutes} menit
                        </span>
                      )}
                    </Td>
                    <Td>
                      <StatusBadge kind="monitor" value={row.status} />
                    </Td>
                    <Td>
                      <div>
                        <span className="font-mono text-xs text-slate-800">
                          {row.remaining_seconds == null
                            ? '—'
                            : formatCountdown(row.remaining_seconds)}
                        </span>
                        <span className="block text-[11px] text-slate-500">
                          {row.remaining_seconds == null
                            ? 'belum mulai'
                            : formatRemaining(row.remaining_seconds)}
                        </span>
                      </div>
                      {row.deadline_at && (
                        <span className="mt-0.5 block text-[10px] text-slate-400">
                          batas {formatDateTime(row.deadline_at)}
                        </span>
                      )}
                    </Td>
                    <Td>
                      <Badge tone={row.is_online ? 'success' : 'neutral'}>
                        {row.is_online ? 'Online' : 'Offline'}
                      </Badge>
                      {row.last_heartbeat_at && (
                        <span className="mt-0.5 block text-[10px] text-slate-400">
                          {formatDateTime(row.last_heartbeat_at)}
                        </span>
                      )}
                    </Td>
                    <Td>
                      <span
                        className={
                          row.violation_count > 0 ? 'font-semibold text-red-700' : 'text-slate-600'
                        }
                      >
                        {row.violation_count} sinyal
                      </span>
                      <span className="block text-[11px] text-slate-500">{row.flags_count} flag</span>
                    </Td>
                    <Td className="text-right">
                      {row.attempt_id ? (
                        <Link
                          to={`/attempts/${row.attempt_id}`}
                          className="text-xs font-medium text-indigo-600 hover:text-indigo-800"
                        >
                          Buka attempt
                        </Link>
                      ) : (
                        <span className="text-xs text-slate-400">Belum mulai</span>
                      )}
                    </Td>
                  </tr>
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
          <p className="mt-2 text-[11px] text-slate-500">
            Data ini tidak memuat jawaban atau skor. Sinyal proctoring adalah indikasi, bukan bukti.
          </p>
        </>
      )}
    </SectionCard>
  );
}
