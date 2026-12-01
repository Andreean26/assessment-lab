import { useQuery } from '@tanstack/react-query';
import { api } from '../../lib/api';
import { queryKeys } from '../../lib/query';
import { formatDateTime, formatNumber, formatPercent } from '../../lib/format';
import { SectionCard } from '../../components/PageHeader';
import { EmptyState, ErrorState, LoadingState } from '../../components/Feedback';
import { Table, TableWrap, Td, Th } from '../../components/Table';
import type { QuestionType } from '../../types/api';

const TYPE_LABELS: Record<QuestionType, string> = {
  MULTIPLE_CHOICE: 'Pilihan ganda',
  ESSAY: 'Essay',
  WEIGHTED_CHOICE: 'Pilihan berbobot',
  CODING: 'Coding',
};

export function GroupAnalyticsCard({ groupId }: { groupId: string }) {
  const query = useQuery({
    queryKey: queryKeys.groupAnalytics(groupId),
    queryFn: () => api.groups.analytics(groupId),
  });

  return (
    <SectionCard
      title="Analitik hasil"
      description="Agregat attempt GRADED tanpa PII, dihitung pada read replica analytics."
      actions={
        query.data?.as_of ? (
          <span className="text-xs text-slate-500">
            per {formatDateTime(query.data.as_of)}
          </span>
        ) : undefined
      }
    >
      {query.isLoading ? (
        <LoadingState label="Memuat analitik…" />
      ) : query.error ? (
        <ErrorState error={query.error} onRetry={() => void query.refetch()} />
      ) : !query.data ? null : query.data.graded_attempts === 0 ? (
        <EmptyState
          title="Belum ada attempt dinilai"
          description="Analitik muncul setelah minimal satu attempt berstatus GRADED."
        />
      ) : (
        <div className="space-y-5">
          <div className="grid gap-3 sm:grid-cols-2 lg:grid-cols-4">
            <Metric label="Attempt dinilai" value={`${query.data.graded_attempts}`} />
            <Metric label="Poin maksimum grup" value={`${query.data.max_points}`} />
            <Metric
              label="Rata-rata poin"
              value={
                query.data.score.mean == null
                  ? '—'
                  : `${formatNumber(query.data.score.mean, 2)} / ${query.data.max_points}`
              }
              hint={
                query.data.score.mean == null
                  ? 'Tidak ada nilai'
                  : `${formatPercent(
                      query.data.max_points > 0
                        ? query.data.score.mean / query.data.max_points
                        : null,
                    )} dari maksimum`
              }
            />
            <Metric
              label="Tingkat lulus"
              value={formatPercent(query.data.pass_rate)}
              hint={`Ambang ${query.data.pass_threshold_percent ?? '—'}%`}
            />
          </div>

          <div className="grid gap-2 sm:grid-cols-4">
            <Metric label="Median" value={formatNumber(query.data.score.median, 2)} compact />
            <Metric label="Std. dev" value={formatNumber(query.data.score.stddev, 2)} compact />
            <Metric label="Minimum" value={formatNumber(query.data.score.min, 0)} compact />
            <Metric label="Maksimum" value={formatNumber(query.data.score.max, 0)} compact />
          </div>

          <div>
            <p className="mb-2 text-xs font-semibold uppercase tracking-wide text-slate-500">
              Sebaran nilai (10 bucket)
            </p>
            <ul className="space-y-1.5">
              {query.data.distribution.map((bucket) => {
                const max = Math.max(...query.data.distribution.map((item) => item.count), 1);
                return (
                  <li
                    key={`${bucket.bucket_start_percent}-${bucket.bucket_end_percent}`}
                    className="flex items-center gap-2 text-xs"
                  >
                    <span className="w-16 shrink-0 text-right text-slate-500">
                      {bucket.bucket_start_percent}–{bucket.bucket_end_percent}%
                    </span>
                    <span className="h-3 flex-1 overflow-hidden rounded bg-slate-100">
                      <span
                        className="block h-full rounded bg-indigo-500"
                        style={{ width: `${(bucket.count / max) * 100}%` }}
                      />
                    </span>
                    <span className="w-8 shrink-0 text-slate-600">{bucket.count}</span>
                  </li>
                );
              })}
            </ul>
          </div>

          <div>
            <p className="mb-2 text-xs font-semibold uppercase tracking-wide text-slate-500">
              Indikator butir soal
            </p>
            {query.data.graded_attempts < 10 ? (
              <p className="text-xs text-slate-500">
                Statistik butir soal baru bermakna setelah minimal 10 attempt dinilai; nilai tetap
                ditampilkan bila tersedia.
              </p>
            ) : null}
            {query.data.items.length === 0 ? (
              <p className="mt-1 text-xs text-slate-500">
                Belum ada jawaban yang dinilai pada butir soal.
              </p>
            ) : (
              <TableWrap>
                <Table>
                  <thead className="bg-slate-50">
                    <tr>
                      <Th>Posisi</Th>
                      <Th>Tipe</Th>
                      <Th>Poin</Th>
                      <Th>P-value</Th>
                      <Th>Indeks diskriminasi</Th>
                    </tr>
                  </thead>
                  <tbody className="divide-y divide-slate-100">
                    {query.data.items.map((item) => (
                      <tr key={item.question_id}>
                        <Td className="font-mono text-[11px] text-slate-600">
                          {item.position}
                          <span className="mt-0.5 block break-all text-[10px] text-slate-400">
                            {item.question_id}
                          </span>
                        </Td>
                        <Td className="text-xs">{TYPE_LABELS[item.type] ?? item.type}</Td>
                        <Td className="text-xs">{item.points}</Td>
                        <Td className="text-xs">{formatNumber(item.p_value, 3)}</Td>
                        <Td className="text-xs">
                          {formatNumber(item.discrimination_index, 3)}
                        </Td>
                      </tr>
                    ))}
                  </tbody>
                </Table>
              </TableWrap>
            )}
          </div>
        </div>
      )}
    </SectionCard>
  );
}

function Metric({
  label,
  value,
  hint,
  compact,
}: {
  label: string;
  value: string;
  hint?: string;
  compact?: boolean;
}) {
  return (
    <div className="rounded-lg border border-slate-200 bg-slate-50/60 px-3 py-2">
      <p className="text-[11px] font-medium uppercase tracking-wide text-slate-500">{label}</p>
      <p className={`mt-0.5 font-semibold text-slate-900 ${compact ? 'text-sm' : 'text-lg'}`}>
        {value}
      </p>
      {hint && <p className="text-[11px] text-slate-500">{hint}</p>}
    </div>
  );
}
