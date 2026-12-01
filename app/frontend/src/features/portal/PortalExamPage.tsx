import { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import { Link, useNavigate, useParams } from 'react-router-dom';
import { useQuery } from '@tanstack/react-query';
import { api, PORTAL_LOGIN_URL } from '../../lib/api';
import { queryKeys, queryClient } from '../../lib/query';
import { formatCountdown, formatDateTime } from '../../lib/format';
import { ApiError } from '../../lib/problem';
import { Badge, Banner, ErrorState, LoadingState } from '../../components/Feedback';
import { Button } from '../../components/Button';
import { ProblemAlert } from '../../components/ProblemAlert';
import { Modal } from '../../components/Modal';
import { CodingAnswer } from './CodingAnswer';
import { useProctoring } from './useProctoring';
import type { AttemptStatus, ExamQuestion, ExamAttempt } from '../../types/api';

type SaveState = 'idle' | 'dirty' | 'saving' | 'saved' | 'error';

interface LocalAnswer {
  selected_option_id: string | null;
  answer_text: string;
  source_code: string;
  is_marked_for_review: boolean;
  status: SaveState;
  error?: unknown;
}

type FatalKind = 'replaced' | 'session' | 'closed';

const FATAL_COPY: Record<FatalKind, { title: string; body: string }> = {
  replaced: {
    title: 'Ujian dilanjutkan di perangkat lain',
    body: 'Sesi ini diambil alih oleh sesi yang lebih baru. Semua pengiriman jawaban dari perangkat ini dihentikan. Jika Anda tidak membuka perangkat lain, hubungi tim rekrutmen.',
  },
  session: {
    title: 'Sesi portal berakhir',
    body: 'Cookie sesi portal tidak valid atau sudah kedaluwarsa. Masuk kembali untuk melanjutkan attempt yang sama.',
  },
  closed: {
    title: 'Ujian telah ditutup',
    body: 'Grup ujian ditutup oleh penyelenggara. Attempt tidak dapat dilanjutkan.',
  },
};

const TYPE_LABELS: Record<string, string> = {
  MULTIPLE_CHOICE: 'Pilihan ganda',
  ESSAY: 'Essay',
  WEIGHTED_CHOICE: 'Pilihan berbobot',
  CODING: 'Coding',
};

function classifyError(error: unknown): 'auto' | 'replaced' | 'session' | 'closed' | null {
  if (!(error instanceof ApiError)) return null;
  switch (error.problem.code) {
    case 'ATTEMPT_SESSION_REPLACED':
    case 'ATTEMPT_SESSION_ACTIVE_ELSEWHERE':
      return 'replaced';
    case 'EXAM_SESSION_INVALID':
      return 'session';
    case 'EXAM_DEADLINE_PASSED':
    case 'ATTEMPT_ALREADY_SUBMITTED':
      return 'auto';
    case 'EXAM_CLOSED':
      return 'closed';
    default:
      return null;
  }
}

function emptyAnswer(answer: ExamQuestion['answer']): LocalAnswer {
  return {
    selected_option_id: answer?.selected_option_id ?? null,
    answer_text: answer?.answer_text ?? '',
    source_code: answer?.source_code ?? '',
    is_marked_for_review: answer?.is_marked_for_review ?? false,
    status: 'idle',
  };
}

function answerHasContent(question: ExamQuestion, answer: LocalAnswer): boolean {
  if (question.type === 'ESSAY') return answer.answer_text.trim().length > 0;
  if (question.type === 'CODING') return answer.source_code.trim().length > 0;
  return Boolean(answer.selected_option_id);
}

export function PortalExamPage() {
  const { attemptId = '' } = useParams<{ attemptId: string }>();
  const navigate = useNavigate();

  const query = useQuery({
    queryKey: queryKeys.portalAttempt(attemptId),
    queryFn: () => api.portal.attemptQuestions(attemptId),
    retry: false,
    staleTime: Infinity,
    refetchOnWindowFocus: false,
    enabled: Boolean(attemptId),
  });

  const examsQuery = useQuery({
    queryKey: queryKeys.portalExams,
    queryFn: api.portal.exams,
    staleTime: 30_000,
  });

  const [attempt, setAttempt] = useState<ExamAttempt | null>(null);
  const [questions, setQuestions] = useState<ExamQuestion[]>([]);
  const [answers, setAnswers] = useState<Record<string, LocalAnswer>>({});
  const [currentIndex, setCurrentIndex] = useState(0);
  const [remaining, setRemaining] = useState(0);
  const [fatal, setFatal] = useState<FatalKind | null>(null);
  const [submitOpen, setSubmitOpen] = useState(false);
  const [submitting, setSubmitting] = useState(false);
  const [submitError, setSubmitError] = useState<unknown>(null);
  const [proctoringError, setProctoringError] = useState<unknown>(null);
  const [fullscreenActive, setFullscreenActive] = useState<boolean>(() => Boolean(document.fullscreenElement));

  const answersRef = useRef<Record<string, LocalAnswer>>({});
  const timersRef = useRef<Map<string, number>>(new Map());
  const dirtyRef = useRef<Set<string>>(new Set());
  const revisionsRef = useRef<Map<string, number>>(new Map());
  const seqRef = useRef(0);
  const deadlineRef = useRef(0);
  const offsetRef = useRef(0);
  const autoSubmitRef = useRef(false);
  const submittingRef = useRef(false);
  const initializedRef = useRef<string | null>(null);
  const finishRef = useRef<(status: AttemptStatus) => void>(() => undefined);
  const fatalRef = useRef<FatalKind | null>(null);
  const proctorFlushRef = useRef<() => Promise<void>>(async () => undefined);

  const applyAnswers = useCallback((next: Record<string, LocalAnswer>) => {
    answersRef.current = next;
    setAnswers(next);
  }, []);

  const patchAnswer = useCallback(
    (questionId: string, patch: Partial<LocalAnswer>) => {
      const current = answersRef.current[questionId];
      if (!current) return;
      applyAnswers({
        ...answersRef.current,
        [questionId]: { ...current, ...patch },
      });
    },
    [applyAnswers],
  );

  const finish = useCallback(
    (status: AttemptStatus) => {
      finishRef.current(status);
    },
    [],
  );

  const handleFatal = useCallback((kind: FatalKind) => {
    fatalRef.current = kind;
    setFatal(kind);
    timersRef.current.forEach((timer) => window.clearTimeout(timer));
    timersRef.current.clear();
  }, []);

  const persistAnswer = useCallback(
    async (questionId: string): Promise<boolean> => {
      const timer = timersRef.current.get(questionId);
      if (timer) {
        window.clearTimeout(timer);
        timersRef.current.delete(questionId);
      }
      const current = answersRef.current[questionId];
      if (!current) return true;
      if (fatalRef.current) return false;

      const revision = revisionsRef.current.get(questionId) ?? 0;
      const seq = seqRef.current + 1;
      seqRef.current = seq;
      patchAnswer(questionId, { status: 'saving', error: undefined });
      try {
        await api.portal.saveAnswer(attemptId, questionId, {
          client_seq: seq,
          selected_option_id: current.selected_option_id,
          answer_text: current.answer_text.trim().length > 0 ? current.answer_text : null,
          source_code: current.source_code.trim().length > 0 ? current.source_code : null,
          is_marked_for_review: current.is_marked_for_review,
        });
        if ((revisionsRef.current.get(questionId) ?? 0) === revision) {
          dirtyRef.current.delete(questionId);
          patchAnswer(questionId, { status: 'saved', error: undefined });
        }
        return true;
      } catch (error) {
        const kind = classifyError(error);
        if (kind === 'auto') {
          finish('AUTO_SUBMITTED');
          return false;
        }
        if (kind === 'replaced' || kind === 'session' || kind === 'closed') {
          handleFatal(kind);
          return false;
        }
        if (error instanceof ApiError && error.status === 429) {
          patchAnswer(questionId, { status: 'error', error });
          const retry = window.setTimeout(() => {
            timersRef.current.delete(questionId);
            void persistAnswer(questionId);
          }, 2000);
          timersRef.current.set(questionId, retry);
          return false;
        }
        dirtyRef.current.add(questionId);
        patchAnswer(questionId, { status: 'error', error });
        return false;
      }
    },
    [attemptId, finish, handleFatal, patchAnswer],
  );

  const updateAnswer = useCallback(
    (question: ExamQuestion, patch: Partial<LocalAnswer>, immediate = false) => {
      const current = answersRef.current[question.question_id];
      if (!current) return;
      applyAnswers({
        ...answersRef.current,
        [question.question_id]: { ...current, ...patch, status: 'dirty' },
      });
      revisionsRef.current.set(
        question.question_id,
        (revisionsRef.current.get(question.question_id) ?? 0) + 1,
      );
      dirtyRef.current.add(question.question_id);
      const existing = timersRef.current.get(question.question_id);
      if (existing) window.clearTimeout(existing);
      if (immediate) {
        void persistAnswer(question.question_id);
        return;
      }
      const timer = window.setTimeout(() => {
        timersRef.current.delete(question.question_id);
        void persistAnswer(question.question_id);
      }, 800);
      timersRef.current.set(question.question_id, timer);
    },
    [applyAnswers, persistAnswer],
  );

  // Inisialisasi attempt, jawaban, dan counter client_seq.
  useEffect(() => {
    const data = query.data;
    if (!data || initializedRef.current === data.attempt.id) return;
    initializedRef.current = data.attempt.id;

    if (data.attempt.status !== 'IN_PROGRESS') {
      navigate(`/portal/submitted?status=${data.attempt.status}`, { replace: true });
      return;
    }

    setAttempt(data.attempt);
    setQuestions(data.questions);
    const initial: Record<string, LocalAnswer> = {};
    let maxSeq = data.attempt.last_client_seq ?? 0;
    for (const question of data.questions) {
      initial[question.question_id] = emptyAnswer(question.answer);
      if (question.answer?.client_seq && question.answer.client_seq > maxSeq) {
        maxSeq = question.answer.client_seq;
      }
    }
    applyAnswers(initial);
    seqRef.current = maxSeq;
    deadlineRef.current = Date.parse(data.attempt.deadline_at);
    offsetRef.current = Date.parse(data.attempt.server_now) - Date.now();
    setRemaining(Math.max(0, Math.floor((deadlineRef.current - Date.now() - offsetRef.current) / 1000)));
  }, [applyAnswers, navigate, query.data]);

  finishRef.current = (status: AttemptStatus) => {
    void queryClient.invalidateQueries({ queryKey: queryKeys.portalExams });
    navigate(`/portal/submitted?status=${status}`, { replace: true });
  };

  const autoSubmit = useCallback(async () => {
    if (submittingRef.current) return;
    submittingRef.current = true;
    setSubmitting(true);
    try {
      for (const questionId of Array.from(dirtyRef.current)) {
        await persistAnswer(questionId);
        if (fatalRef.current) return;
      }
      await proctorFlushRef.current();
      const result = await api.portal.submit(attemptId);
      finish(result.status);
    } catch (error) {
      const kind = classifyError(error);
      if (kind === 'auto') {
        finish('AUTO_SUBMITTED');
        return;
      }
      if (kind === 'replaced' || kind === 'session' || kind === 'closed') {
        handleFatal(kind);
        return;
      }
      setSubmitError(error);
    } finally {
      submittingRef.current = false;
      setSubmitting(false);
    }
  }, [attemptId, finish, handleFatal, persistAnswer]);

  const submitRef = useRef(autoSubmit);
  useEffect(() => {
    submitRef.current = autoSubmit;
  }, [autoSubmit]);

  // Hitung mundur dari jam server; auto-submit sekali saat tenggat tercapai.
  useEffect(() => {
    if (!attempt || attempt.status !== 'IN_PROGRESS' || fatal) return;
    const tick = () => {
      const remainingMs = deadlineRef.current - (Date.now() + offsetRef.current);
      setRemaining(Math.max(0, Math.floor(remainingMs / 1000)));
      if (remainingMs <= 0 && !autoSubmitRef.current) {
        autoSubmitRef.current = true;
        void submitRef.current();
      }
    };
    tick();
    const interval = window.setInterval(tick, 1000);
    return () => window.clearInterval(interval);
  }, [attempt, fatal]);

  // Heartbeat 15 detik: memperbarui tenggat dan status dari server.
  useEffect(() => {
    if (!attempt || attempt.status !== 'IN_PROGRESS' || fatal) return;
    let disposed = false;
    const beat = async () => {
      try {
        const heartbeat = await api.portal.heartbeat(attemptId);
        if (disposed) return;
        offsetRef.current = Date.parse(heartbeat.server_now) - Date.now();
        deadlineRef.current = Date.parse(heartbeat.deadline_at);
        setAttempt((previous) =>
          previous
            ? {
                ...previous,
                status: heartbeat.status,
                deadline_at: heartbeat.deadline_at,
                extension_minutes: heartbeat.extension_minutes,
                server_now: heartbeat.server_now,
              }
            : previous,
        );
        if (heartbeat.status !== 'IN_PROGRESS') finish(heartbeat.status);
      } catch (error) {
        if (disposed) return;
        const kind = classifyError(error);
        if (kind === 'auto') finish('AUTO_SUBMITTED');
        else if (kind === 'replaced' || kind === 'session' || kind === 'closed') handleFatal(kind);
      }
    };
    const interval = window.setInterval(() => void beat(), 15_000);
    return () => {
      disposed = true;
      window.clearInterval(interval);
    };
  }, [attempt, attemptId, fatal, finish, handleFatal]);

  // Peringatan sebelum meninggalkan halaman saat attempt masih berjalan.
  useEffect(() => {
    if (!attempt || attempt.status !== 'IN_PROGRESS' || fatal) return;
    const handler = (event: BeforeUnloadEvent) => {
      event.preventDefault();
      event.returnValue = '';
    };
    window.addEventListener('beforeunload', handler);
    return () => window.removeEventListener('beforeunload', handler);
  }, [attempt, fatal]);

  useEffect(() => {
    const handler = () => setFullscreenActive(Boolean(document.fullscreenElement));
    document.addEventListener('fullscreenchange', handler);
    return () => document.removeEventListener('fullscreenchange', handler);
  }, []);

  const proctoringLevel = examsQuery.data?.data
    .flatMap((exam) => exam.sections.map((section) => ({ exam, section })))
    .find((entry) => entry.section.section_id === attempt?.section_id)?.exam.proctoring_level;

  useEffect(() => {
    if (!attempt || attempt.status !== 'IN_PROGRESS') return;
    if (!proctoringLevel || proctoringLevel === 'BASIC') return;
    const block = (event: Event) => event.preventDefault();
    document.addEventListener('copy', block);
    document.addEventListener('cut', block);
    document.addEventListener('paste', block);
    return () => {
      document.removeEventListener('copy', block);
      document.removeEventListener('cut', block);
      document.removeEventListener('paste', block);
    };
  }, [attempt, proctoringLevel]);

  const proctoringEnabled = Boolean(attempt && attempt.status === 'IN_PROGRESS' && !fatal);
  const flushProctoring = useProctoring({
    attemptId,
    enabled: proctoringEnabled,
    onAutoSubmitted: () => finish('AUTO_SUBMITTED'),
    onSessionReplaced: () => handleFatal('replaced'),
    onError: setProctoringError,
  });
  proctorFlushRef.current = flushProctoring;

  useEffect(
    () => () => {
      timersRef.current.forEach((timer) => window.clearTimeout(timer));
      timersRef.current.clear();
    },
    [],
  );

  const currentQuestion = questions[currentIndex];
  const currentAnswer = currentQuestion ? answers[currentQuestion.question_id] : undefined;

  const answeredCount = useMemo(
    () =>
      questions.filter((question) => {
        const answer = answers[question.question_id];
        return answer ? answerHasContent(question, answer) : false;
      }).length,
    [answers, questions],
  );
  const markedCount = useMemo(
    () => questions.filter((question) => answers[question.question_id]?.is_marked_for_review).length,
    [answers, questions],
  );

  const flushDirty = async (): Promise<boolean> => {
    const ids = Array.from(dirtyRef.current);
    if (ids.length === 0) return true;
    for (const id of ids) {
      const ok = await persistAnswer(id);
      if (!ok) return false;
    }
    return true;
  };

  const handleManualSubmit = async () => {
    if (submittingRef.current) return;
    submittingRef.current = true;
    setSubmitting(true);
    setSubmitError(null);
    try {
      const flushed = await flushDirty();
      if (!flushed) {
        setSubmitError(new Error('Sebagian jawaban belum tersimpan. Periksa koneksi lalu coba lagi.'));
        return;
      }
      await proctorFlushRef.current();
      const result = await api.portal.submit(attemptId);
      finish(result.status);
    } catch (error) {
      const kind = classifyError(error);
      if (kind === 'auto') {
        finish('AUTO_SUBMITTED');
        return;
      }
      if (kind === 'replaced' || kind === 'session' || kind === 'closed') {
        handleFatal(kind);
        return;
      }
      setSubmitError(error);
    } finally {
      submittingRef.current = false;
      setSubmitting(false);
    }
  };

  const goNext = async () => {
    if (currentQuestion) {
      const ok = await persistAnswer(currentQuestion.question_id);
      if (!ok && fatalRef.current) return;
    }
    setCurrentIndex((index) => Math.min(index + 1, questions.length - 1));
  };

  if (query.isLoading) return <LoadingState label="Menyiapkan ruang ujian…" />;
  if (query.error) {
    const kind = classifyError(query.error);
    if (kind === 'auto') {
      return (
        <div className="mx-auto max-w-xl space-y-3 py-10">
          <Banner tone="warning" title="Waktu ujian telah berakhir">
            Attempt bagian ini sudah dikumpulkan otomatis.
          </Banner>
          <Link
            to="/portal"
            className="inline-flex h-10 items-center rounded-lg bg-indigo-600 px-4 text-sm font-medium text-white hover:bg-indigo-700"
          >
            Kembali ke daftar ujian
          </Link>
        </div>
      );
    }
    if (kind === 'replaced' || kind === 'session' || kind === 'closed') {
      return <FatalPanel kind={kind} />;
    }
    if (query.error instanceof ApiError && query.error.status === 404) {
      return (
        <div className="mx-auto max-w-xl py-10">
          <Banner tone="danger" title="Attempt tidak ditemukan">
            Attempt ini bukan milik Anda atau sudah tidak tersedia.
          </Banner>
        </div>
      );
    }
    return <ErrorState error={query.error} onRetry={() => void query.refetch()} />;
  }

  if (fatal) return <FatalPanel kind={fatal} />;
  if (!attempt || !currentQuestion || !currentAnswer) {
    return <LoadingState label="Menyiapkan ruang ujian…" />;
  }

  const sectionContext = examsQuery.data?.data
    .flatMap((exam) => exam.sections.map((section) => ({ exam, section })))
    .find((entry) => entry.section.section_id === attempt.section_id);

  const locked = attempt.status !== 'IN_PROGRESS' || remaining <= 0 || submitting;
  const needsFullscreen = sectionContext ? sectionContext.exam.proctoring_level !== 'BASIC' : false;

  return (
    <div className="space-y-4">
      <div className="sticky top-0 z-10 -mx-4 border-b border-slate-200 bg-white/95 px-4 py-3 backdrop-blur sm:-mx-6 sm:px-6">
        <div className="flex flex-wrap items-center justify-between gap-3">
          <div className="min-w-0">
            <p className="text-sm font-semibold text-slate-900">
              {sectionContext?.exam.name ?? 'Ruang Ujian'}
              {sectionContext?.section.title && (
                <span className="font-normal text-slate-500"> · {sectionContext.section.title}</span>
              )}
            </p>
            <p className="text-xs text-slate-500">
              {answeredCount}/{questions.length} terjawab · {markedCount} ditandai · tenggat{' '}
              {formatDateTime(attempt.deadline_at)}
              {attempt.extension_minutes > 0 && ` (+${attempt.extension_minutes} menit)`}
            </p>
          </div>
          <div className="flex items-center gap-3">
            <div
              className={`rounded-lg px-3 py-1.5 text-center font-mono text-lg font-semibold tabular-nums ${
                remaining <= 300 ? 'bg-red-50 text-red-700' : 'bg-slate-100 text-slate-800'
              }`}
              aria-live="polite"
            >
              {formatCountdown(remaining)}
              <span className="block text-[10px] font-sans font-medium uppercase tracking-wide text-slate-500">
                sisa waktu (jam server)
              </span>
            </div>
            <Button onClick={() => setSubmitOpen(true)} disabled={locked}>
              Kumpulkan
            </Button>
          </div>
        </div>
      </div>

      {submitError ? (
        <div className="space-y-2">
          <ProblemAlert error={submitError} />
          {remaining <= 0 && attempt.status === 'IN_PROGRESS' && (
            <Button size="sm" variant="secondary" loading={submitting} onClick={() => void autoSubmit()}>
              Coba kumpulkan lagi
            </Button>
          )}
        </div>
      ) : null}
      {proctoringError ? (
        <div className="space-y-1">
          <ProblemAlert error={proctoringError} compact />
          <p className="text-[11px] text-slate-500">
            Sinyal proctoring pada batch tersebut ditolak server dan tidak dikirim ulang. Lanjutkan
            ujian; hubungi pengawas bila ini terus terjadi.
          </p>
        </div>
      ) : null}
      {needsFullscreen && !fullscreenActive && attempt.status === 'IN_PROGRESS' && (
        <Banner
          tone="warning"
          title="Layar penuh tidak aktif"
          actions={
            <Button
              size="sm"
              variant="secondary"
              onClick={() => {
                void document.documentElement.requestFullscreen().catch(() => undefined);
              }}
            >
              Kembali ke layar penuh
            </Button>
          }
        >
          Ujian ini mewajibkan mode layar penuh. Keluar dari layar penuh dicatat sebagai sinyal
          proctoring.
        </Banner>
      )}

      <div className="grid gap-4 lg:grid-cols-12">
        <aside className="lg:col-span-3">
          <div className="rounded-xl border border-slate-200 bg-white p-3 shadow-sm lg:sticky lg:top-28">
            <p className="mb-2 text-xs font-semibold uppercase tracking-wide text-slate-500">Navigasi soal</p>
            <div className="grid grid-cols-6 gap-1.5 sm:grid-cols-8 lg:grid-cols-5">
              {questions.map((question, index) => {
                const answer = answers[question.question_id];
                const answered = answer ? answerHasContent(question, answer) : false;
                const marked = answer?.is_marked_for_review;
                const active = index === currentIndex;
                return (
                  <button
                    key={question.question_id}
                    type="button"
                    onClick={() => setCurrentIndex(index)}
                    className={`relative flex h-9 items-center justify-center rounded-lg border text-xs font-semibold transition-colors ${
                      active
                        ? 'border-indigo-600 bg-indigo-600 text-white'
                        : marked
                          ? 'border-amber-300 bg-amber-50 text-amber-800'
                          : answered
                            ? 'border-emerald-300 bg-emerald-50 text-emerald-800'
                            : 'border-slate-200 bg-white text-slate-600 hover:bg-slate-50'
                    }`}
                    aria-label={`Soal ${index + 1}${answered ? ', terjawab' : ''}${marked ? ', ditandai' : ''}`}
                    aria-current={active ? 'true' : undefined}
                  >
                    {index + 1}
                    {marked && <span className="absolute -right-1 -top-1 h-2 w-2 rounded-full bg-amber-500" />}
                  </button>
                );
              })}
            </div>
            <ul className="mt-3 space-y-1 text-[11px] text-slate-500">
              <li className="flex items-center gap-1.5"><span className="h-2.5 w-2.5 rounded bg-indigo-600" /> Soal aktif</li>
              <li className="flex items-center gap-1.5"><span className="h-2.5 w-2.5 rounded bg-emerald-200" /> Sudah dijawab</li>
              <li className="flex items-center gap-1.5"><span className="h-2.5 w-2.5 rounded bg-amber-300" /> Ditandai</li>
            </ul>
            <p className="mt-3 border-t border-slate-100 pt-2 text-[11px] leading-relaxed text-slate-500">
              Urutan soal mengikuti server. Jawaban disimpan otomatis setelah 0,8 detik.
            </p>
          </div>
        </aside>

        <section className="lg:col-span-9">
          <div className="rounded-xl border border-slate-200 bg-white shadow-sm">
            <div className="flex flex-wrap items-start justify-between gap-2 border-b border-slate-100 px-4 py-3">
              <div>
                <p className="text-xs font-medium uppercase tracking-wide text-slate-500">
                  Soal {currentIndex + 1} dari {questions.length}
                </p>
                <div className="mt-1 flex flex-wrap items-center gap-1.5">
                  <Badge tone="indigo">{TYPE_LABELS[currentQuestion.type] ?? currentQuestion.type}</Badge>
                  <Badge tone="neutral">{currentQuestion.points} poin</Badge>
                  {currentAnswer.is_marked_for_review && <Badge tone="warning">Ditandai untuk ditinjau</Badge>}
                </div>
              </div>
              <div className="flex items-center gap-2 text-xs text-slate-500">
                {currentAnswer.status === 'saving' && 'Menyimpan…'}
                {currentAnswer.status === 'dirty' && 'Belum tersimpan'}
                {currentAnswer.status === 'saved' && 'Tersimpan'}
                {currentAnswer.status === 'error' && (
                  <span className="font-medium text-red-600">Gagal menyimpan</span>
                )}
              </div>
            </div>

            <div className="px-4 py-4">
              <p className="whitespace-pre-wrap text-sm leading-relaxed text-slate-800">{currentQuestion.body}</p>

              <div className="mt-4">
                {(currentQuestion.type === 'MULTIPLE_CHOICE' || currentQuestion.type === 'WEIGHTED_CHOICE') && (
                  <ul className="space-y-2">
                    {currentQuestion.options.map((option) => {
                      const selected = currentAnswer.selected_option_id === option.id;
                      return (
                        <li key={option.id}>
                          <label
                            className={`flex cursor-pointer items-start gap-3 rounded-lg border px-3 py-2 text-sm ${
                              selected ? 'border-indigo-400 bg-indigo-50/60' : 'border-slate-200 hover:bg-slate-50'
                            } ${locked ? 'cursor-not-allowed opacity-70' : ''}`}
                          >
                            <input
                              type="radio"
                              name={`question-${currentQuestion.question_id}`}
                              className="mt-0.5 h-4 w-4 border-slate-300 text-indigo-600 focus:ring-indigo-500"
                              checked={selected}
                              disabled={locked}
                              onChange={() =>
                                updateAnswer(currentQuestion, {
                                  selected_option_id: option.id,
                                })
                              }
                            />
                            <span className="min-w-0">{option.body}</span>
                          </label>
                        </li>
                      );
                    })}
                  </ul>
                )}

                {currentQuestion.type === 'ESSAY' && (
                  <div className="space-y-1">
                    <textarea
                      className="min-h-56 w-full rounded-lg border border-slate-300 px-3 py-2 text-sm leading-relaxed focus:border-indigo-500 focus:ring-2 focus:ring-indigo-100 disabled:bg-slate-100"
                      value={currentAnswer.answer_text}
                      disabled={locked}
                      maxLength={20000}
                      onChange={(event) =>
                        updateAnswer(currentQuestion, { answer_text: event.target.value })
                      }
                      placeholder="Tulis jawaban Anda…"
                    />
                    <p className="text-right text-[11px] text-slate-400">
                      {currentAnswer.answer_text.length}/20000 karakter
                    </p>
                  </div>
                )}

                {currentQuestion.type === 'CODING' && (
                  <CodingAnswer
                    attemptId={attemptId}
                    question={currentQuestion}
                    value={currentAnswer.source_code}
                    disabled={locked}
                    onChange={(value) => updateAnswer(currentQuestion, { source_code: value })}
                  />
                )}
              </div>

              {currentAnswer.error ? (
                <ProblemAlert error={currentAnswer.error} className="mt-3" compact />
              ) : null}
            </div>

            <div className="flex flex-wrap items-center justify-between gap-3 border-t border-slate-100 px-4 py-3">
              <label className="inline-flex items-center gap-2 text-sm text-slate-700">
                <input
                  type="checkbox"
                  className="h-4 w-4 rounded border-slate-300 text-amber-600 focus:ring-amber-500"
                  checked={currentAnswer.is_marked_for_review}
                  disabled={locked}
                  onChange={(event) =>
                    updateAnswer(
                      currentQuestion,
                      { is_marked_for_review: event.target.checked },
                      true,
                    )
                  }
                />
                Tandai untuk ditinjau
              </label>
              <div className="flex flex-wrap gap-2">
                <Button
                  variant="secondary"
                  disabled={currentIndex === 0}
                  onClick={() => setCurrentIndex((index) => Math.max(0, index - 1))}
                >
                  Sebelumnya
                </Button>
                {currentIndex < questions.length - 1 ? (
                  <Button variant="secondary" disabled={locked} onClick={() => void goNext()}>
                    Simpan & lanjut
                  </Button>
                ) : (
                  <Button disabled={locked} onClick={() => setSubmitOpen(true)}>
                    Selesai & kumpulkan
                  </Button>
                )}
              </div>
            </div>
          </div>

          <p className="mt-2 text-[11px] leading-relaxed text-slate-500">
            Jangan menutup tab atau memuat ulang halaman. Jika waktu habis, jawaban dikumpulkan
            otomatis. Sinyal proctoring (tab, fokus, layar penuh, clipboard) dicatat dalam batch
            setiap 10 detik.
          </p>
        </section>
      </div>

      <Modal
        open={submitOpen}
        onClose={() => (submitting ? undefined : setSubmitOpen(false))}
        title="Kumpulkan attempt bagian ini?"
        description="Setelah dikumpulkan, jawaban tidak dapat diubah lagi."
        dismissable={!submitting}
        footer={
          <>
            <Button variant="secondary" disabled={submitting} onClick={() => setSubmitOpen(false)}>
              Batal
            </Button>
            <Button loading={submitting} onClick={() => void handleManualSubmit()}>
              Kumpulkan ujian
            </Button>
          </>
        }
      >
        <div className="space-y-3 text-sm text-slate-700">
          <ul className="grid grid-cols-2 gap-2 rounded-lg bg-slate-50 px-3 py-2 text-xs">
            <li>Terjawab: {answeredCount}</li>
            <li>Belum dijawab: {questions.length - answeredCount}</li>
            <li>Ditandai: {markedCount}</li>
            <li>Total soal: {questions.length}</li>
          </ul>
          {questions.length - answeredCount > 0 && (
            <p className="rounded-lg bg-amber-50 px-3 py-2 text-xs text-amber-900">
              Masih ada {questions.length - answeredCount} soal tanpa jawaban. Soal kosong dinilai 0.
            </p>
          )}
          {submitError ? <ProblemAlert error={submitError} /> : null}
          <p className="text-xs text-slate-500">
            Jawaban yang belum tersimpan akan dikirim terlebih dahulu sebelum attempt dikumpulkan.
          </p>
        </div>
      </Modal>
    </div>
  );
}

function FatalPanel({ kind }: { kind: FatalKind }) {
  const copy = FATAL_COPY[kind];
  return (
    <div className="mx-auto max-w-xl space-y-3 py-10">
      <Banner tone={kind === 'replaced' ? 'warning' : 'danger'} title={copy.title}>
        {copy.body}
      </Banner>
      <div className="flex flex-wrap gap-2">
        <Link
          to="/portal"
          className="inline-flex h-10 items-center rounded-lg bg-indigo-600 px-4 text-sm font-medium text-white hover:bg-indigo-700"
        >
          Kembali ke daftar ujian
        </Link>
        {kind === 'session' && (
          <a
            href={PORTAL_LOGIN_URL}
            className="inline-flex h-10 items-center rounded-lg border border-slate-300 bg-white px-4 text-sm font-medium text-slate-700 hover:bg-slate-50"
          >
            Masuk kembali
          </a>
        )}
      </div>
      <p className="text-xs text-slate-500">
        Anda dapat menutup halaman ini. Attempt tetap tercatat di server; hubungi tim rekrutmen bila
        membutuhkan bantuan.
      </p>
    </div>
  );
}
