import { useState } from 'react';
import { Link, useNavigate } from 'react-router-dom';
import { useMutation, useQuery } from '@tanstack/react-query';
import { api } from '../../lib/api';
import { queryKeys, queryClient } from '../../lib/query';
import { formatCountdown, formatDateTime } from '../../lib/format';
import { Badge, EmptyState, ErrorState, LoadingState, StatusBadge } from '../../components/Feedback';
import { ProblemAlert } from '../../components/ProblemAlert';
import { Button } from '../../components/Button';
import type { PortalExam, PortalSection, ProctoringLevel } from '../../types/api';

const PROCTORING_LABELS: Record<ProctoringLevel, string> = {
  BASIC: 'Basic',
  STANDARD: 'Standard',
  STRICT: 'Strict',
};

const BLOCKED_LABELS: Record<NonNullable<PortalSection['blocked_reason']>, string> = {
  EXAM_NOT_OPEN: 'Ujian belum dibuka',
  EXAM_CLOSED: 'Ujian sudah ditutup',
  EXAM_LATEST_START_PASSED: 'Batas mulai ujian sudah lewat',
  EXAM_SECTION_LOCKED: 'Selesaikan bagian sebelumnya terlebih dahulu',
  EXAM_AGREEMENT_REQUIRED: 'Setujui aturan grup terlebih dahulu',
  ATTEMPT_ALREADY_SUBMITTED: 'Bagian ini sudah dikumpulkan',
};

async function requestFullscreen(): Promise<void> {
  if (document.fullscreenElement) return;
  try {
    await document.documentElement.requestFullscreen();
  } catch {
    // Browser dapat menolak; sinyal layar penuh dicatat dan kandidat diberi tahu di ruang ujian.
  }
}

export function PortalExamsPage() {
  const navigate = useNavigate();
  const [startError, setStartError] = useState<unknown>(null);
  const [startingSection, setStartingSection] = useState<string | null>(null);

  const query = useQuery({
    queryKey: queryKeys.portalExams,
    queryFn: api.portal.exams,
    refetchInterval: 30_000,
  });

  const startMutation = useMutation({
    mutationFn: (sectionId: string) => api.portal.startAttempt(sectionId),
    onSuccess: (attempt) => {
      void queryClient.invalidateQueries({ queryKey: queryKeys.portalExams });
      navigate(`/portal/attempts/${attempt.id}`);
    },
    onError: (error) => {
      setStartError(error);
      void queryClient.invalidateQueries({ queryKey: queryKeys.portalExams });
    },
  });

  const startSection = async (exam: PortalExam, section: PortalSection) => {
    setStartError(null);
    setStartingSection(section.section_id);
    if (exam.proctoring_level === 'STANDARD' || exam.proctoring_level === 'STRICT') {
      await requestFullscreen();
    }
    startMutation.mutate(section.section_id, {
      onSettled: () => setStartingSection(null),
    });
  };

  if (query.isLoading) return <LoadingState label="Memuat daftar ujian…" />;
  if (query.error) return <ErrorState error={query.error} onRetry={() => void query.refetch()} />;

  const exams = query.data?.data ?? [];

  if (exams.length === 0) {
    return (
      <EmptyState
        title="Belum ada ujian untuk Anda"
        description="Ujian muncul setelah tim rekrutmen menambahkan Anda ke grup yang dipublikasikan. Hubungi tim rekrutmen bila menurut Anda ini keliru."
        action={
          <Button variant="secondary" onClick={() => void query.refetch()}>
            Muat ulang
          </Button>
        }
      />
    );
  }

  return (
    <div className="space-y-5">
      <div>
        <h1 className="text-xl font-semibold tracking-tight text-slate-900">Daftar Ujian</h1>
        <p className="mt-1 text-sm text-slate-600">
          Baca aturan setiap grup sebelum mulai. Waktu ujian dihitung dari jam server; tenggat
          attempt selalu berasal dari respons server.
        </p>
      </div>

      {startError ? <ProblemAlert error={startError} /> : null}

      {exams.map((exam) => (
        <section
          key={exam.group_id}
          className="rounded-2xl border border-slate-200 bg-white shadow-sm"
        >
          <div className="flex flex-wrap items-start justify-between gap-3 border-b border-slate-100 px-4 py-4 sm:px-5">
            <div className="min-w-0 space-y-1">
              <div className="flex flex-wrap items-center gap-2">
                <h2 className="text-base font-semibold text-slate-900">{exam.name}</h2>
                <StatusBadge kind="phase" value={exam.phase} />
                <Badge tone="neutral">Proctoring {PROCTORING_LABELS[exam.proctoring_level]}</Badge>
              </div>
              <p className="text-xs text-slate-500">
                {exam.division_name} · {formatDateTime(exam.start_at)} – {formatDateTime(exam.end_at)}
              </p>
              {exam.latest_start_at && (
                <p className="text-xs text-amber-800">
                  Mulai bagian pertama paling lambat {formatDateTime(exam.latest_start_at)}
                </p>
              )}
            </div>
            <div className="flex flex-wrap items-center gap-2">
              {exam.agreement.accepted_at ? (
                <Badge tone="success">
                  Aturan disetujui {formatDateTime(exam.agreement.accepted_at)}
                </Badge>
              ) : (
                <Badge tone="warning">Aturan belum disetujui</Badge>
              )}
              <Link
                to={`/portal/exams/${exam.group_id}/rules`}
                className="inline-flex h-9 items-center rounded-lg border border-slate-300 bg-white px-3 text-xs font-medium text-slate-700 hover:bg-slate-50"
              >
                {exam.agreement.accepted_at ? 'Lihat aturan' : 'Baca & setujui aturan'}
              </Link>
            </div>
          </div>

          {exam.result && (
            <div className="border-b border-slate-100 bg-emerald-50/40 px-4 py-3 sm:px-5">
              <div className="flex flex-wrap items-center gap-3 text-sm">
                <span className="font-semibold text-emerald-900">Hasil grup</span>
                <span className="font-mono text-emerald-950">
                  {exam.result.score_points} / {exam.result.max_points}
                </span>
                {exam.result.is_passed != null && (
                  <Badge tone={exam.result.is_passed ? 'success' : 'danger'}>
                    {exam.result.is_passed ? 'Lulus' : 'Belum lulus'}
                  </Badge>
                )}
                {exam.result.pass_threshold_percent != null && (
                  <span className="text-xs text-emerald-800">
                    Ambang lulus {exam.result.pass_threshold_percent}%
                  </span>
                )}
                {!exam.result.is_final && (
                  <Badge tone="warning">Nilai belum final</Badge>
                )}
                <span className="text-xs text-emerald-800">
                  Rincian per soal dan kunci jawaban tidak dibagikan.
                </span>
              </div>
            </div>
          )}

          <ul className="divide-y divide-slate-100">
            {exam.sections.map((section) => {
              const attempt = section.attempt;
              const inProgress = attempt?.status === 'IN_PROGRESS';
              const blockedLabel = section.blocked_reason
                ? BLOCKED_LABELS[section.blocked_reason]
                : null;
              return (
                <li
                  key={section.section_id}
                  className="flex flex-col gap-3 px-4 py-4 sm:flex-row sm:items-center sm:justify-between sm:px-5"
                >
                  <div className="min-w-0 space-y-1">
                    <div className="flex flex-wrap items-center gap-2">
                      <span className="inline-flex h-6 w-6 items-center justify-center rounded-full bg-slate-100 text-[11px] font-semibold text-slate-600">
                        {section.position}
                      </span>
                      <p className="font-medium text-slate-900">{section.title}</p>
                      {section.category_code && (
                        <Badge tone="neutral">{section.category_code}</Badge>
                      )}
                      {attempt && <StatusBadge kind="attempt" value={attempt.status} />}
                    </div>
                    <p className="text-xs text-slate-500">
                      {section.questions_count} soal ·{' '}
                      {section.effective_duration_seconds == null
                        ? 'durasi mengikuti grup'
                        : `durasi efektif ${formatCountdown(section.effective_duration_seconds)}`}
                      {attempt?.deadline_at && (
                        <> · tenggat {formatDateTime(attempt.deadline_at)}</>
                      )}
                    </p>
                    {section.category_name && (
                      <p className="text-xs text-slate-500">{section.category_name}</p>
                    )}
                  </div>

                  <div className="flex shrink-0 flex-wrap items-center gap-2">
                    {inProgress && attempt ? (
                      <Link
                        to={`/portal/attempts/${attempt.id}`}
                        className="inline-flex h-9 items-center rounded-lg bg-indigo-600 px-3 text-xs font-medium text-white hover:bg-indigo-700"
                      >
                        Lanjutkan ujian
                      </Link>
                    ) : attempt ? (
                      <span className="text-xs text-slate-500">
                        Dikumpulkan {formatDateTime(attempt.submitted_at)}
                      </span>
                    ) : section.can_start ? (
                      <Button
                        size="sm"
                        onClick={() => void startSection(exam, section)}
                        loading={startingSection === section.section_id}
                        disabled={startMutation.isPending}
                      >
                        Mulai bagian
                      </Button>
                    ) : (
                      <span className="text-xs text-amber-800">
                        {blockedLabel ?? 'Bagian ini belum dapat dimulai'}
                      </span>
                    )}
                  </div>
                </li>
              );
            })}
          </ul>
        </section>
      ))}

      <p className="text-xs leading-relaxed text-slate-500">
        Setiap bagian memiliki satu attempt; tidak ada ujian ulang. Jika koneksi terputus, login
        kembali dan lanjutkan attempt yang sama. Membuka attempt di perangkat lain dapat mengakhiri
        sesi ini. Tombol mulai tetap diperiksa server terhadap jadwal, batas mulai, persetujuan, dan
        urutan bagian.
      </p>
    </div>
  );
}
