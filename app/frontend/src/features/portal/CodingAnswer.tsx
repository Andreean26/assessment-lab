import { useEffect, useState } from 'react';
import { useMutation, useQuery } from '@tanstack/react-query';
import { api } from '../../lib/api';
import { queryKeys, queryClient } from '../../lib/query';
import { formatDateTime } from '../../lib/format';
import { Badge, LoadingState } from '../../components/Feedback';
import { Button } from '../../components/Button';
import { ProblemAlert } from '../../components/ProblemAlert';
import type { CodeRun, CodeVerdict, ExamQuestion } from '../../types/api';

const LANGUAGE_LABELS: Record<string, string> = {
  PYTHON: 'Python 3.14',
  JAVASCRIPT: 'JavaScript (Node 24)',
  GO: 'Go 1.26',
  JAVA: 'Java 21',
};

const VERDICT_LABELS: Record<CodeVerdict, string> = {
  PASSED: 'Lulus',
  WRONG_ANSWER: 'Jawaban salah',
  COMPILATION_ERROR: 'Gagal kompilasi',
  RUNTIME_ERROR: 'Runtime error',
  TIME_LIMIT_EXCEEDED: 'Melebihi batas waktu',
  MEMORY_LIMIT_EXCEEDED: 'Melebihi batas memori',
};

const STATUS_LABELS: Record<CodeRun['status'], string> = {
  QUEUED: 'Dalam antrean',
  RUNNING: 'Menjalankan…',
  COMPLETED: 'Selesai',
  ERROR: 'Error runner',
};

function verdictTone(verdict: CodeVerdict): 'success' | 'danger' | 'warning' | 'neutral' {
  if (verdict === 'PASSED') return 'success';
  if (verdict === 'COMPILATION_ERROR' || verdict === 'RUNTIME_ERROR') return 'danger';
  return 'warning';
}

export function CodingAnswer({
  attemptId,
  question,
  value,
  onChange,
  disabled,
}: {
  attemptId: string;
  question: ExamQuestion;
  value: string;
  onChange: (value: string) => void;
  disabled: boolean;
}) {
  const [polling, setPolling] = useState(false);
  const [activeRunId, setActiveRunId] = useState<string | null>(null);

  const runsQuery = useQuery({
    queryKey: queryKeys.portalCodeRuns(attemptId, question.question_id),
    queryFn: () => api.portal.codeRuns(attemptId, question.question_id),
    refetchInterval: polling ? 1000 : false,
    staleTime: 0,
  });

  const runs = runsQuery.data?.data ?? [];
  const latest = runs[0];

  useEffect(() => {
    if (!polling) return;
    if (
      latest &&
      latest.id === activeRunId &&
      (latest.status === 'COMPLETED' || latest.status === 'ERROR')
    ) {
      setPolling(false);
    }
  }, [polling, latest, activeRunId]);

  const runMutation = useMutation({
    mutationFn: () => api.portal.queueCodeRun(attemptId, question.question_id, value),
    onSuccess: (run) => {
      setActiveRunId(run.id);
      setPolling(true);
      void queryClient.invalidateQueries({
        queryKey: queryKeys.portalCodeRuns(attemptId, question.question_id),
      });
    },
  });

  const language = question.code_language ?? null;

  return (
    <div className="space-y-3">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <div className="flex flex-wrap items-center gap-2 text-xs text-slate-600">
          <Badge tone="indigo">{language ? LANGUAGE_LABELS[language] ?? language : 'Coding'}</Badge>
          <span>{question.points} poin</span>
          <span>· hanya standard library</span>
        </div>
        <div className="flex flex-wrap gap-2">
          {question.starter_code && !value && (
            <Button
              size="sm"
              variant="secondary"
              disabled={disabled}
              onClick={() => onChange(question.starter_code ?? '')}
            >
              Gunakan starter code
            </Button>
          )}
          <Button
            size="sm"
            variant="secondary"
            disabled={disabled || value.trim().length === 0 || polling || runMutation.isPending}
            loading={runMutation.isPending}
            onClick={() => runMutation.mutate()}
          >
            Jalankan kode
          </Button>
        </div>
      </div>

      <textarea
        className="min-h-64 w-full rounded-lg border border-slate-300 bg-slate-950 p-3 font-mono text-xs leading-relaxed text-slate-100 placeholder:text-slate-500 focus:border-indigo-500 focus:ring-2 focus:ring-indigo-200 disabled:opacity-70"
        spellCheck={false}
        value={value}
        disabled={disabled}
        maxLength={65536}
        onChange={(event) => onChange(event.target.value)}
        placeholder="// Tulis kode Anda di sini"
        aria-label="Kode jawaban"
      />

      {runMutation.error && <ProblemAlert error={runMutation.error} compact />}

      {(question.visible_test_cases ?? []).length > 0 && (
        <details className="rounded-lg border border-slate-200 bg-slate-50 px-3 py-2 text-xs" open>
          <summary className="cursor-pointer font-medium text-slate-700">
            Test case terlihat ({(question.visible_test_cases ?? []).length})
          </summary>
          <ul className="mt-2 space-y-2">
            {(question.visible_test_cases ?? []).map((testCase) => (
              <li key={testCase.position} className="rounded border border-slate-200 bg-white p-2">
                <p className="font-semibold text-slate-600">Test #{testCase.position}</p>
                <div className="mt-1 grid gap-2 sm:grid-cols-2">
                  <div>
                    <p className="text-[10px] uppercase tracking-wide text-slate-400">Input</p>
                    <pre className="overflow-x-auto rounded bg-slate-50 p-1.5 font-mono">{testCase.input || '(kosong)'}</pre>
                  </div>
                  <div>
                    <p className="text-[10px] uppercase tracking-wide text-slate-400">Output</p>
                    <pre className="overflow-x-auto rounded bg-slate-50 p-1.5 font-mono">
                      {testCase.expected_output || '(kosong)'}
                    </pre>
                  </div>
                </div>
              </li>
            ))}
          </ul>
        </details>
      )}

      <div className="rounded-lg border border-slate-200 bg-white px-3 py-3">
        <div className="flex flex-wrap items-center justify-between gap-2">
          <p className="text-xs font-semibold uppercase tracking-wide text-slate-500">Hasil eksekusi terakhir</p>
          {polling && (
            <span className="flex items-center gap-1.5 text-xs text-indigo-600">
              <span className="h-2 w-2 animate-pulse rounded-full bg-indigo-500" /> Memantau hasil…
            </span>
          )}
        </div>

        {runsQuery.isLoading ? (
          <LoadingState label="Memuat hasil…" />
        ) : runsQuery.error ? (
          <ProblemAlert error={runsQuery.error} compact />
        ) : !latest ? (
          <p className="mt-2 text-xs text-slate-500">
            Belum ada eksekusi. Tekan “Jalankan kode” untuk menguji terhadap test case terlihat.
          </p>
        ) : (
          <div className="mt-2 space-y-2">
            <div className="flex flex-wrap items-center gap-2 text-xs">
              <Badge
                tone={
                  latest.status === 'COMPLETED' ? 'success' : latest.status === 'ERROR' ? 'danger' : 'info'
                }
              >
                {STATUS_LABELS[latest.status]}
              </Badge>
              <span className="text-slate-600">
                {latest.passed_count}/{latest.total_count} test lulus
              </span>
              <span className="text-slate-400">{formatDateTime(latest.created_at)}</span>
            </div>

            {(latest.results ?? []).length > 0 && (
              <ul className="space-y-1.5">
                {(latest.results ?? []).map((result) => (
                  <li key={result.position} className="rounded border border-slate-200 px-2 py-1.5 text-xs">
                    <div className="flex flex-wrap items-center justify-between gap-2">
                      <span className="font-medium text-slate-700">Test #{result.position}</span>
                      <Badge tone={verdictTone(result.verdict)}>{VERDICT_LABELS[result.verdict]}</Badge>
                    </div>
                    {result.stderr_preview && (
                      <pre className="mt-1 max-h-32 overflow-auto rounded bg-red-950/90 p-2 font-mono text-[11px] text-red-100">
                        {result.stderr_preview}
                      </pre>
                    )}
                    {result.stdout_preview && (
                      <pre className="mt-1 max-h-32 overflow-auto rounded bg-slate-950 p-2 font-mono text-[11px] text-slate-100">
                        {result.stdout_preview}
                      </pre>
                    )}
                  </li>
                ))}
              </ul>
            )}
          </div>
        )}
      </div>

      {runs.length > 1 && (
        <div className="rounded-lg border border-slate-200 bg-white px-3 py-3">
          <p className="text-xs font-semibold uppercase tracking-wide text-slate-500">
            Riwayat eksekusi terakhir
          </p>
          <ul className="mt-2 space-y-1 text-xs">
            {runs.slice(0, 5).map((run) => (
              <li key={run.id} className="flex flex-wrap items-center justify-between gap-2 border-b border-slate-100 pb-1 last:border-0">
                <span className="flex items-center gap-2">
                  <Badge
                    tone={run.status === 'COMPLETED' ? 'success' : run.status === 'ERROR' ? 'danger' : 'info'}
                  >
                    {STATUS_LABELS[run.status]}
                  </Badge>
                  <span className="text-slate-600">
                    {run.passed_count}/{run.total_count} lulus
                  </span>
                </span>
                <span className="text-slate-400">{formatDateTime(run.created_at)}</span>
              </li>
            ))}
          </ul>
        </div>
      )}

      <p className="text-[11px] leading-relaxed text-slate-500">
        Menjalankan kode tidak mengirim jawaban final; jawaban tersimpan otomatis saat Anda
        mengetik. Tes tersembunyi hanya dinilai saat attempt dikumpulkan. Maksimal 6 eksekusi per
        menit.
      </p>
    </div>
  );
}
