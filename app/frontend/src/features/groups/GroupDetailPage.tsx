import { Link, useParams } from 'react-router-dom';
import { useQuery } from '@tanstack/react-query';
import { api } from '../../lib/api';
import { queryKeys } from '../../lib/query';
import { formatDateTime, formatDurationMinutes } from '../../lib/format';
import { PageHeader } from '../../components/PageHeader';
import { Badge, ErrorState, LoadingState, StatusBadge } from '../../components/Feedback';
import { Button, buttonClasses } from '../../components/Button';
import { GroupLifecycleActions } from './GroupLifecycleActions';
import { GroupOverviewTab } from './GroupOverviewTab';
import { GroupCandidatesTab } from './GroupCandidatesTab';
import { GroupQuestionsTab } from './GroupQuestionsTab';
import { GroupSectionsTab } from './GroupSectionsTab';
import { GroupAttemptsTab } from './GroupAttemptsTab';
import { SCORE_VISIBILITY_LABELS, PROCTORING_LEVEL_LABELS } from '../../lib/groupOps';

const TABS = [
  { key: 'ringkasan', label: 'Ringkasan & Pengaturan' },
  { key: 'kandidat', label: 'Kandidat' },
  { key: 'soal', label: 'Soal' },
  { key: 'bagian', label: 'Bagian' },
  { key: 'pengawasan', label: 'Attempt & Pengawasan' },
] as const;

export function GroupDetailPage() {
  const { id = '', tab } = useParams<{ id: string; tab?: string }>();
  const activeTab = tab ?? 'ringkasan';
  const tabAliases: Record<string, string> = {
    grading: 'pengawasan',
    monitor: 'pengawasan',
    attempts: 'pengawasan',
    sections: 'bagian',
    candidates: 'kandidat',
    questions: 'soal',
  };
  const normalizedTab = tabAliases[activeTab] ?? activeTab;

  const query = useQuery({
    queryKey: queryKeys.group(id),
    queryFn: () => api.groups.get(id),
    enabled: Boolean(id),
  });

  if (query.isLoading) return <LoadingState label="Memuat grup…" />;
  if (query.error) return <ErrorState error={query.error} onRetry={() => void query.refetch()} />;
  const group = query.data;
  if (!group) return null;

  return (
    <div className="space-y-4">
      <PageHeader
        eyebrow={
          <span className="flex flex-wrap items-center gap-2">
            Grup Asesmen
            <span className="text-slate-300">/</span>
            <span className="font-mono text-xs normal-case text-slate-500">{group.division_code}</span>
          </span>
        }
        title={
          <span className="flex flex-wrap items-center gap-2">
            {group.name}
            <StatusBadge kind="group" value={group.status} />
            {group.phase && <StatusBadge kind="phase" value={group.phase} />}
          </span>
        }
        description={
          <span className="space-y-1">
            <span className="block">{group.description || 'Tanpa deskripsi.'}</span>
            <span className="block text-xs text-slate-500">
              {formatDateTime(group.start_at)} – {formatDateTime(group.end_at)} ·{' '}
              {formatDurationMinutes(group.duration_minutes)} · {group.candidates_count} kandidat ·{' '}
              {group.questions_count} soal · {group.total_points} poin · v{group.version}
            </span>
          </span>
        }
        actions={
          <>
            <Link to="/groups" className={buttonClasses('secondary')}>
              Kembali
            </Link>
            <GroupLifecycleActions group={group} />
          </>
        }
      />

      <div className="flex flex-wrap items-center gap-2">
        <Badge tone="neutral">Proctoring: {PROCTORING_LEVEL_LABELS[group.proctoring_level]}</Badge>
        <Badge tone="neutral">Skor: {SCORE_VISIBILITY_LABELS[group.score_visibility]}</Badge>
        <Badge tone="neutral">
          Ambang pelanggaran:{' '}
          {group.violation_threshold == null ? 'tidak ada' : group.violation_threshold}
        </Badge>
        {group.published_at && <Badge tone="success">Dipublikasikan {formatDateTime(group.published_at)}</Badge>}
        {group.closed_reason && <Badge tone="warning">Ditutup: {group.closed_reason}</Badge>}
        <Link to={`/groups/${group.id}/pengawasan`} className="ml-auto">
          <Button size="sm" variant="ghost">
            Live Monitor
          </Button>
        </Link>
      </div>

      <div className="border-b border-slate-200">
        <nav className="-mb-px flex gap-1 overflow-x-auto">
          {TABS.map((item) => {
            const target = item.key === 'ringkasan' ? `/groups/${group.id}` : `/groups/${group.id}/${item.key}`;
            const isActive = normalizedTab === item.key;
            return (
              <Link
                key={item.key}
                to={target}
                className={`whitespace-nowrap border-b-2 px-3 py-2 text-sm font-medium transition-colors ${
                  isActive
                    ? 'border-indigo-600 text-indigo-700'
                    : 'border-transparent text-slate-500 hover:border-slate-300 hover:text-slate-800'
                }`}
              >
                {item.label}
              </Link>
            );
          })}
        </nav>
      </div>

      {normalizedTab === 'kandidat' && <GroupCandidatesTab group={group} />}
      {normalizedTab === 'soal' && <GroupQuestionsTab group={group} />}
      {normalizedTab === 'bagian' && <GroupSectionsTab group={group} />}
      {normalizedTab === 'pengawasan' && <GroupAttemptsTab group={group} />}
      {normalizedTab !== 'kandidat' &&
        normalizedTab !== 'soal' &&
        normalizedTab !== 'bagian' &&
        normalizedTab !== 'pengawasan' && <GroupOverviewTab group={group} />}
    </div>
  );
}
