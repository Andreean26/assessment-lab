import { useState } from 'react';
import { Link, useNavigate, useParams } from 'react-router-dom';
import { useMutation, useQuery } from '@tanstack/react-query';
import { api } from '../../lib/api';
import { queryKeys, queryClient } from '../../lib/query';
import { formatDateTime } from '../../lib/format';
import { useCan } from '../../lib/permissions';
import { PageHeader, DetailRow, SectionCard } from '../../components/PageHeader';
import { Badge, Banner, EmptyState, ErrorState, LoadingState, StatusBadge } from '../../components/Feedback';
import { ConfirmDialog } from '../../components/Modal';
import { ProblemAlert } from '../../components/ProblemAlert';
import { Button, buttonClasses } from '../../components/Button';
import { useToast } from '../../components/Toast';

const CODE_LANGUAGE_LABELS: Record<string, string> = {
  PYTHON: 'Python 3.14',
  JAVASCRIPT: 'JavaScript (Node 24)',
  GO: 'Go 1.26',
  JAVA: 'Java 21',
};

export function QuestionDetailPage() {
  const { id = '' } = useParams<{ id: string }>();
  const navigate = useNavigate();
  const toast = useToast();
  const canWrite = useCan('questions.write');
  const canReadKey = useCan('questions.read_answer_key');
  const [confirmDelete, setConfirmDelete] = useState(false);

  const query = useQuery({
    queryKey: queryKeys.question(id),
    queryFn: () => api.questions.get(id),
    enabled: Boolean(id),
    refetchInterval: 9 * 60 * 1000,
  });

  const testCaseQuery = useQuery({
    queryKey: queryKeys.questionTestCases(id),
    queryFn: () => api.questions.testCases(id),
    enabled: query.data?.type === 'CODING' && canReadKey,
    retry: false,
  });

  const statusMutation = useMutation({
    mutationFn: (action: 'activate' | 'deactivate') =>
      action === 'activate' ? api.questions.activate(id) : api.questions.deactivate(id),
    onSuccess: (question) => {
      queryClient.setQueryData(queryKeys.question(id), question);
      void queryClient.invalidateQueries({ queryKey: ['questions'] });
      toast.push({ tone: 'success', title: 'Status soal diperbarui' });
    },
  });

  const deleteMutation = useMutation({
    mutationFn: () => api.questions.remove(id),
    onSuccess: () => {
      toast.push({ tone: 'success', title: 'Soal dihapus (soft delete)' });
      void queryClient.invalidateQueries({ queryKey: ['questions'] });
      navigate('/questions');
    },
  });

  if (query.isLoading) return <LoadingState label="Memuat soal…" />;
  if (query.error) return <ErrorState error={query.error} onRetry={() => void query.refetch()} />;
  const question = query.data;
  if (!question) return null;

  const isOptionType = question.type === 'MULTIPLE_CHOICE' || question.type === 'WEIGHTED_CHOICE';
  const actionError = statusMutation.error ?? deleteMutation.error;

  return (
    <div className="space-y-4">
      <PageHeader
        eyebrow="Detail soal"
        title={
          <span className="flex flex-wrap items-center gap-2">
            Soal {question.type === 'ESSAY' ? 'Essay' : question.type === 'CODING' ? 'Coding' : 'Pilihan'}
            <StatusBadge kind="entity" value={question.status} />
            <StatusBadge kind="difficulty" value={question.difficulty} />
          </span>
        }
        description={`ID ${question.id} · versi ${question.version} · dipakai di ${question.used_in_groups_count} grup`}
        actions={
          <>
            <Link to="/questions" className={buttonClasses('secondary')}>
              Kembali
            </Link>
            {canWrite && (
              <Link to={`/questions/${question.id}/edit`} className={buttonClasses('primary')}>
                Edit soal
              </Link>
            )}
            {canWrite && (
              <Button
                variant={question.status === 'ACTIVE' ? 'danger' : 'success'}
                onClick={() =>
                  statusMutation.mutate(question.status === 'ACTIVE' ? 'deactivate' : 'activate')
                }
                loading={statusMutation.isPending}
              >
                {question.status === 'ACTIVE' ? 'Nonaktifkan' : 'Aktifkan'}
              </Button>
            )}
            {canWrite && (
              <Button variant="ghost" onClick={() => setConfirmDelete(true)}>
                Hapus
              </Button>
            )}
          </>
        }
      />

      <div className="flex flex-wrap items-center gap-2">
        <StatusBadge kind="questionType" value={question.type} />
        {question.code_language && (
          <Badge tone="indigo">{CODE_LANGUAGE_LABELS[question.code_language] ?? question.code_language}</Badge>
        )}
        {question.tags.map((tag) => (
          <Badge key={tag} tone="neutral">
            {tag}
          </Badge>
        ))}
      </div>

      {!canReadKey && (
        <Banner tone="warning" title="Kunci jawaban disembunyikan">
          Role Anda tidak memegang <span className="font-mono">questions.read_answer_key</span>.
          Jawaban benar, bobot, dan pedoman jawaban tidak dikirim oleh backend.
        </Banner>
      )}
      {actionError && <ProblemAlert error={actionError} />}
      {deleteMutation.error && <ProblemAlert error={deleteMutation.error} />}

      <div className="grid gap-4 lg:grid-cols-3">
        <SectionCard title="Teks soal" className="lg:col-span-2">
          <p className="whitespace-pre-wrap text-sm leading-relaxed text-slate-800">{question.body}</p>
          {question.attachments.length > 0 && (
            <div className="mt-4 grid gap-3 sm:grid-cols-2">
              {question.attachments.map((attachment) => (
                <figure key={attachment.media_id} className="overflow-hidden rounded-lg border border-slate-200">
                  <img
                    src={attachment.url}
                    alt={attachment.original_filename}
                    className="max-h-64 w-full object-contain bg-slate-50"
                    loading="lazy"
                  />
                  <figcaption className="truncate border-t border-slate-100 px-2 py-1 text-[11px] text-slate-500">
                    {attachment.original_filename} · presigned 10 menit
                  </figcaption>
                </figure>
              ))}
            </div>
          )}
        </SectionCard>

        <SectionCard title="Metadata">
          <dl className="divide-y divide-slate-100">
            <DetailRow label="Tipe">
              <StatusBadge kind="questionType" value={question.type} />
            </DetailRow>
            <DetailRow label="Kesulitan">
              <StatusBadge kind="difficulty" value={question.difficulty} />
            </DetailRow>
            <DetailRow label="Status">
              <StatusBadge kind="entity" value={question.status} />
            </DetailRow>
            <DetailRow label="Dibuat">{formatDateTime(question.created_at)}</DetailRow>
            <DetailRow label="Diperbarui">{formatDateTime(question.updated_at)}</DetailRow>
            <DetailRow label="Digunakan">{question.used_in_groups_count} grup</DetailRow>
          </dl>
        </SectionCard>
      </div>

      {isOptionType && (
        <SectionCard title="Opsi jawaban">
          {question.options.length === 0 ? (
            <p className="text-sm text-slate-500">Tidak ada opsi.</p>
          ) : (
            <ol className="space-y-2">
              {question.options.map((option) => (
                <li
                  key={option.id}
                  className={`flex flex-wrap items-start justify-between gap-2 rounded-lg border px-3 py-2 ${
                    option.is_correct ? 'border-emerald-300 bg-emerald-50/60' : 'border-slate-200'
                  }`}
                >
                  <div className="flex min-w-0 items-start gap-2">
                    <span className="mt-0.5 inline-flex h-5 w-5 shrink-0 items-center justify-center rounded-full bg-white text-[11px] font-semibold text-slate-600 ring-1 ring-slate-200">
                      {option.position}
                    </span>
                    <span className="text-sm text-slate-800">{option.body}</span>
                  </div>
                  <div className="flex items-center gap-2">
                    {option.weight != null && <Badge tone="info">Bobot {option.weight}</Badge>}
                    {option.is_correct === true && <Badge tone="success">Jawaban benar</Badge>}
                  </div>
                </li>
              ))}
            </ol>
          )}
        </SectionCard>
      )}

      {question.type === 'ESSAY' && (
        <SectionCard title="Pedoman jawaban">
          <p className="whitespace-pre-wrap text-sm text-slate-700">
            {question.answer_guideline ?? 'Tidak ada pedoman jawaban.'}
          </p>
        </SectionCard>
      )}

      {question.type === 'CODING' && (
        <>
          <SectionCard title="Starter code">
            <pre className="overflow-x-auto rounded-lg bg-slate-900 p-4 text-xs leading-relaxed text-slate-100">
              {question.starter_code || '// Tidak ada starter code'}
            </pre>
          </SectionCard>
          <SectionCard title="Test case" description="Hanya pemegang questions.read_answer_key.">
            {!canReadKey ? (
              <p className="text-sm text-slate-500">Test case disembunyikan untuk role Anda.</p>
            ) : testCaseQuery.isLoading ? (
              <p className="text-sm text-slate-500">Memuat test case…</p>
            ) : testCaseQuery.error ? (
              <ProblemAlert error={testCaseQuery.error} compact />
            ) : testCaseQuery.data && testCaseQuery.data.test_cases.length > 0 ? (
              <div className="space-y-3">
                {testCaseQuery.data.test_cases.map((testCase) => (
                  <div key={testCase.position} className="rounded-lg border border-slate-200">
                    <div className="flex items-center justify-between border-b border-slate-100 px-3 py-1.5">
                      <span className="text-xs font-semibold text-slate-700">Test #{testCase.position}</span>
                      <Badge tone={testCase.is_hidden ? 'neutral' : 'info'}>
                        {testCase.is_hidden ? 'Tersembunyi' : 'Terlihat'}
                      </Badge>
                    </div>
                    <div className="grid gap-3 px-3 py-2 md:grid-cols-2">
                      <div>
                        <p className="text-[11px] font-medium uppercase tracking-wide text-slate-500">Input</p>
                        <pre className="mt-1 overflow-x-auto rounded bg-slate-50 p-2 text-xs">{testCase.input || '(kosong)'}</pre>
                      </div>
                      <div>
                        <p className="text-[11px] font-medium uppercase tracking-wide text-slate-500">Output</p>
                        <pre className="mt-1 overflow-x-auto rounded bg-slate-50 p-2 text-xs">
                          {testCase.expected_output || '(kosong)'}
                        </pre>
                      </div>
                    </div>
                  </div>
                ))}
              </div>
            ) : (
              <EmptyState
                title="Belum ada test case"
                description="Soal coding memerlukan 1–20 test case dengan minimal satu terlihat dan satu tersembunyi sebelum dapat dipublikasikan."
                action={
                  canWrite ? (
                    <Link to={`/questions/${question.id}/edit`} className={buttonClasses('secondary', 'sm')}>
                      Atur test case
                    </Link>
                  ) : undefined
                }
              />
            )}
          </SectionCard>
        </>
      )}

      <ConfirmDialog
        open={confirmDelete}
        onClose={() => (deleteMutation.isPending ? undefined : setConfirmDelete(false))}
        onConfirm={() => deleteMutation.mutate()}
        title="Hapus soal?"
        description="Soal di-soft-delete dari bank soal. Snapshot grup yang sudah dipublikasikan tetap utuh."
        confirmLabel="Hapus soal"
        tone="danger"
        busy={deleteMutation.isPending}
      >
        {question.used_in_groups_count > 0 && (
          <p className="text-xs text-amber-800">
            Soal ini dipakai pada {question.used_in_groups_count} grup.
          </p>
        )}
        {deleteMutation.error && <ProblemAlert error={deleteMutation.error} compact />}
      </ConfirmDialog>
    </div>
  );
}
