import { useState } from 'react';
import { Link, useParams } from 'react-router-dom';
import { useMutation, useQuery } from '@tanstack/react-query';
import { api } from '../../lib/api';
import { queryKeys, queryClient } from '../../lib/query';
import { formatDateTime, formatDurationMinutes } from '../../lib/format';
import { useCan } from '../../lib/permissions';
import { PageHeader, DetailRow, SectionCard } from '../../components/PageHeader';
import { Badge, ErrorState, LoadingState, MaskedPiiBadge, StatusBadge } from '../../components/Feedback';
import { Button, buttonClasses } from '../../components/Button';
import { Field, Input, Textarea } from '../../components/Form';
import { Modal } from '../../components/Modal';
import { ProblemAlert } from '../../components/ProblemAlert';
import { Pagination, Table, TableWrap, Td, Th } from '../../components/Table';
import { useToast } from '../../components/Toast';
import type { AttemptAnswerItem, ProctoringEventType } from '../../types/api';

const EVENT_LABELS: Record<ProctoringEventType, string> = {
  TAB_HIDDEN: 'Tab disembunyikan',
  WINDOW_BLUR: 'Jendela kehilangan fokus',
  FULLSCREEN_EXIT: 'Keluar layar penuh',
  COPY: 'Menyalin teks',
  PASTE: 'Menempel teks',
  SESSION_REPLACED: 'Sesi digantikan perangkat lain',
};

const TYPE_LABELS: Record<string, string> = {
  MULTIPLE_CHOICE: 'Pilihan ganda',
  ESSAY: 'Essay',
  WEIGHTED_CHOICE: 'Pilihan berbobot',
  CODING: 'Coding',
};

export function AttemptDetailPage() {
  const { attemptId = '', questionId } = useParams<{ attemptId: string; questionId?: string }>();
  const toast = useToast();
  const canGrade = useCan('attempts.grade');
  const canManage = useCan('attempts.manage');
  const [flagOpen, setFlagOpen] = useState(false);
  const [flagReason, setFlagReason] = useState('');
  const [extendOpen, setExtendOpen] = useState(false);
  const [minutes, setMinutes] = useState('10');
  const [extendReason, setExtendReason] = useState('');
  const [eventPage, setEventPage] = useState(1);

  const query = useQuery({
    queryKey: queryKeys.attempt(attemptId),
    queryFn: () => api.attempts.get(attemptId),
    enabled: Boolean(attemptId),
  });

  const eventsQuery = useQuery({
    queryKey: queryKeys.attemptEvents(attemptId, { page: eventPage }),
    queryFn: () => api.attempts.proctoringEvents(attemptId, { page: eventPage, page_size: 50 }),
    enabled: Boolean(attemptId),
  });

  const flagMutation = useMutation({
    mutationFn: () => api.attempts.addFlag(attemptId, flagReason.trim()),
    onSuccess: () => {
      setFlagOpen(false);
      setFlagReason('');
      toast.push({ tone: 'success', title: 'Flag ditambahkan' });
      void queryClient.invalidateQueries({ queryKey: ['attempt', attemptId] });
    },
  });

  const extendMutation = useMutation({
    mutationFn: () =>
      api.attempts.extend(attemptId, { minutes: Number(minutes), reason: extendReason.trim() }),
    onSuccess: (result) => {
      setExtendOpen(false);
      setExtendReason('');
      toast.push({
        tone: 'success',
        title: `Tambahan ${result.extension_minutes} menit`,
        description: `Tenggat baru: ${formatDateTime(result.deadline_at)}`,
      });
      void queryClient.invalidateQueries({ queryKey: ['attempt', attemptId] });
    },
  });

  if (query.isLoading) return <LoadingState label="Memuat attempt…" />;
  if (query.error) return <ErrorState error={query.error} onRetry={() => void query.refetch()} />;
  const detail = query.data;
  if (!detail) return null;
  const { attempt } = detail;
  const focusQuestionId = questionId;
  const answers = detail.answers;
  const flags = detail.flags;
  const extensions = detail.time_extensions;
  const signalCounts = detail.proctoring_counts;
  const scoringBlocked =
    attempt.status === 'IN_PROGRESS' &&
    Date.now() <= Date.parse(attempt.deadline_at) + 10_000;

  return (
    <div className="space-y-4">
      <PageHeader
        eyebrow="Detail attempt"
        title={
          <span className="flex flex-wrap items-center gap-2">
            {attempt.candidate_full_name}
            <StatusBadge kind="attempt" value={attempt.status} />
            {attempt.is_auto_submitted && <Badge tone="warning">Auto-submit</Badge>}
          </span>
        }
        description={
          <span className="flex flex-wrap items-center gap-2 text-xs text-slate-600">
            <span>{attempt.candidate_email}</span>
            {attempt.pii_masked && <MaskedPiiBadge />}
            <span>· {attempt.section_title}</span>
            <span>· v{attempt.version}</span>
            <span>· {attempt.group_id.slice(0, 8)}…</span>
          </span>
        }
        actions={
          <>
            <Link
              to={`/groups/${attempt.group_id}/pengawasan`}
              className={buttonClasses('secondary')}
            >
              Kembali ke grup
            </Link>
            {canManage && (
              <Button variant="secondary" onClick={() => setExtendOpen(true)}>
                Tambah Waktu
              </Button>
            )}
            {canManage && <Button onClick={() => setFlagOpen(true)}>Tandai Attempt</Button>}
          </>
        }
      />

      <div className="grid gap-4 lg:grid-cols-3">
        <SectionCard title="Ringkasan attempt" className="lg:col-span-2">
          <div className="grid gap-x-8 sm:grid-cols-2">
            <dl className="divide-y divide-slate-100">
              <DetailRow label="Mulai">{formatDateTime(attempt.started_at)}</DetailRow>
              <DetailRow label="Tenggat">{formatDateTime(attempt.deadline_at)}</DetailRow>
              <DetailRow label="Dikumpulkan">{formatDateTime(attempt.submitted_at)}</DetailRow>
              <DetailRow label="Dinilai">{formatDateTime(attempt.graded_at)}</DetailRow>
            </dl>
            <dl className="divide-y divide-slate-100">
              <DetailRow label="Skor">
                {attempt.score_points == null
                  ? 'Belum dinilai'
                  : `${attempt.score_points} / ${attempt.max_points}`}
              </DetailRow>
              <DetailRow label="Tambahan waktu">
                {formatDurationMinutes(attempt.extension_minutes)}
              </DetailRow>
              <DetailRow label="Sinyal / flag">
                {attempt.proctoring_event_count} sinyal · {attempt.flags_count} flag
              </DetailRow>
              <DetailRow label="Heartbeat terakhir">
                {formatDateTime(attempt.last_heartbeat_at)}
              </DetailRow>
            </dl>
          </div>
        </SectionCard>

        <SectionCard title="Sebaran sinyal">
          {Object.keys(signalCounts).length === 0 ? (
            <p className="text-sm text-slate-500">Tidak ada sinyal proctoring.</p>
          ) : (
            <ul className="space-y-1.5">
              {Object.entries(signalCounts).map(([type, count]) => (
                <li key={type} className="flex items-center justify-between text-sm">
                  <span className="text-slate-600">
                    {EVENT_LABELS[type as ProctoringEventType] ?? type}
                  </span>
                  <Badge tone={count > 0 ? 'warning' : 'neutral'}>{count}</Badge>
                </li>
              ))}
            </ul>
          )}
          <p className="mt-3 text-[11px] leading-relaxed text-slate-500">
            Sinyal proctoring tidak pernah mengubah skor. Flag sistem ditambahkan hanya saat ambang
            grup tercapai.
          </p>
        </SectionCard>
      </div>

      <SectionCard
        title="Jawaban"
        description="Kunci jawaban hanya untuk pemegang questions.read_answer_key."
      >
        {answers.length === 0 ? (
          <p className="text-sm text-slate-500">Belum ada jawaban tersimpan.</p>
        ) : (
          <ol className="space-y-4">
            {answers.map((answer) => (
              <li
                key={answer.question_id}
                className={`rounded-xl border px-3 py-3 ${
                  focusQuestionId === answer.question_id
                    ? 'border-indigo-300 ring-2 ring-indigo-100'
                    : 'border-slate-200'
                }`}
              >
                <div className="flex flex-wrap items-start justify-between gap-2">
                  <div className="min-w-0">
                    <p className="text-xs text-slate-500">
                      Soal #{answer.position} · {TYPE_LABELS[answer.type] ?? answer.type} ·{' '}
                      {answer.points} poin
                    </p>
                    <p className="mt-1 whitespace-pre-wrap text-sm text-slate-800">{answer.body}</p>
                  </div>
                  <div className="flex items-center gap-2">
                    {answer.points_awarded != null && (
                      <Badge tone={answer.points_awarded > 0 ? 'success' : 'neutral'}>
                        {answer.points_awarded} / {answer.points}
                      </Badge>
                    )}
                  </div>
                </div>

                {answer.attachments.length > 0 && (
                  <div className="mt-2 grid gap-2 sm:grid-cols-2">
                    {answer.attachments
                      .filter((attachment) => attachment.url)
                      .map((attachment) => (
                        <figure
                          key={attachment.media_id}
                          className="overflow-hidden rounded-lg border border-slate-200 bg-slate-50"
                        >
                          <img
                            src={attachment.url}
                            alt={attachment.original_filename}
                            className="max-h-64 w-full object-contain"
                            loading="lazy"
                          />
                        </figure>
                      ))}
                  </div>
                )}

                {(answer.type === 'MULTIPLE_CHOICE' || answer.type === 'WEIGHTED_CHOICE') && (
                  <ul className="mt-2 space-y-1">
                    {answer.options.map((option) => {
                      const selected = answer.selected_option_id === option.id;
                      return (
                        <li
                          key={option.id}
                          className={`flex items-start justify-between gap-2 rounded-lg px-2 py-1 text-sm ${
                            option.is_correct === true
                              ? 'bg-emerald-50 text-emerald-900'
                              : selected
                                ? 'bg-indigo-50'
                                : ''
                          }`}
                        >
                          <span className="flex min-w-0 items-start gap-2">
                            <span className="mt-0.5 font-mono text-[11px] text-slate-500">
                              {option.position}
                            </span>
                            <span className="min-w-0">{option.body}</span>
                          </span>
                          <span className="flex shrink-0 gap-1">
                            {option.weight != null && <Badge tone="info">Bobot {option.weight}</Badge>}
                            {selected && <Badge tone="indigo">Dipilih</Badge>}
                            {option.is_correct === true && <Badge tone="success">Benar</Badge>}
                            {option.is_correct == null && <Badge tone="neutral">Kunci disembunyikan</Badge>}
                          </span>
                        </li>
                      );
                    })}
                  </ul>
                )}

                {answer.type === 'ESSAY' && (
                  <div className="mt-2 space-y-2">
                    <div className="rounded-lg bg-slate-50 px-3 py-2">
                      <p className="text-[11px] font-medium uppercase tracking-wide text-slate-500">
                        Jawaban kandidat
                      </p>
                      <p className="mt-1 whitespace-pre-wrap text-sm text-slate-800">
                        {answer.answer_text || <span className="text-slate-400">Tidak dijawab.</span>}
                      </p>
                    </div>
                    <div className="rounded-lg border border-amber-200 bg-amber-50 px-3 py-2">
                      <p className="text-[11px] font-medium uppercase tracking-wide text-amber-700">
                        Pedoman jawaban
                      </p>
                      <p className="mt-1 whitespace-pre-wrap text-sm text-amber-900">
                        {answer.answer_guideline ?? 'Tidak tersedia untuk role Anda.'}
                      </p>
                    </div>
                  </div>
                )}

                {answer.type === 'CODING' && (
                  <div className="mt-2 space-y-2">
                    <pre className="max-h-72 overflow-auto rounded-lg bg-slate-900 p-3 text-xs text-slate-100">
                      {answer.source_code || '// Tidak ada kode'}
                    </pre>
                    {answer.code_score ? (
                      <div className="rounded-lg border border-slate-200 bg-slate-50 px-3 py-2 text-xs text-slate-700">
                        <p className="font-semibold text-slate-600">Run penilaian terakhir</p>
                        <p className="mt-1">
                          Status {answer.code_score.status} · {answer.code_score.passed_count}/
                          {answer.code_score.total_count} test lulus
                        </p>
                      </div>
                    ) : (
                      <p className="text-xs text-slate-500">
                        Belum ada run SCORE untuk jawaban coding ini.
                      </p>
                    )}
                    {canGrade && (
                      <p className="text-[11px] text-amber-800">
                        Penilaian manual coding hanya diterima server bila run SCORE terakhir
                        berstatus ERROR.
                      </p>
                    )}
                  </div>
                )}

                {canGrade &&
                  (answer.type === 'ESSAY' ||
                    (answer.type === 'CODING' && answer.code_score?.status === 'ERROR')) && (
                    <ScoreAnswerForm
                      attemptId={attemptId}
                      answer={answer}
                      version={attempt.version}
                      disabled={scoringBlocked}
                      onSaved={() => {
                        void queryClient.invalidateQueries({ queryKey: ['attempt', attemptId] });
                        void queryClient.invalidateQueries({ queryKey: ['group', attempt.group_id] });
                      }}
                    />
                  )}

                {answer.feedback && (
                  <p className="mt-2 rounded-lg bg-slate-50 px-3 py-2 text-xs text-slate-600">
                    <span className="font-medium">Feedback: </span>
                    {answer.feedback}
                  </p>
                )}
                {answer.scored_at && (
                  <p className="mt-1 text-[11px] text-slate-400">
                    Dinilai {formatDateTime(answer.scored_at)}
                  </p>
                )}
              </li>
            ))}
          </ol>
        )}
      </SectionCard>

      <div className="grid gap-4 lg:grid-cols-2">
        <SectionCard
          title="Flag attempt"
          description="Flag admin dan sistem; tidak mengubah poin."
          actions={
            canManage ? (
              <Button size="sm" variant="secondary" onClick={() => setFlagOpen(true)}>
                Tambah flag
              </Button>
            ) : undefined
          }
        >
          {flags.length === 0 ? (
            <p className="text-sm text-slate-500">Belum ada flag.</p>
          ) : (
            <ul className="space-y-2">
              {flags.map((flag) => (
                <li key={flag.id} className="rounded-lg border border-slate-200 px-3 py-2 text-sm">
                  <div className="flex flex-wrap items-center justify-between gap-2">
                    <Badge tone={flag.source === 'SYSTEM' ? 'warning' : 'indigo'}>
                      {flag.source === 'SYSTEM' ? 'Sistem' : 'Admin'}
                    </Badge>
                    <span className="text-[11px] text-slate-500">
                      {formatDateTime(flag.created_at)}
                    </span>
                  </div>
                  <p className="mt-1 text-slate-700">{flag.reason}</p>
                </li>
              ))}
            </ul>
          )}
        </SectionCard>

        <SectionCard
          title="Tambahan waktu"
          description="Setiap tambahan diaudit. Total maksimal 600 menit."
        >
          {extensions.length === 0 ? (
            <p className="text-sm text-slate-500">Belum ada tambahan waktu.</p>
          ) : (
            <ul className="space-y-2">
              {extensions.map((extension) => (
                <li key={extension.id} className="rounded-lg border border-slate-200 px-3 py-2 text-sm">
                  <div className="flex flex-wrap items-center justify-between gap-2">
                    <span className="font-medium text-slate-800">+{extension.minutes} menit</span>
                    <span className="text-[11px] text-slate-500">
                      {formatDateTime(extension.created_at)}
                    </span>
                  </div>
                  <p className="mt-1 text-xs text-slate-600">{extension.reason}</p>
                </li>
              ))}
            </ul>
          )}
        </SectionCard>
      </div>

      <SectionCard
        title="Linimasa proctoring"
        description="Sinyal deduplikasi dari server, terbaru lebih dulu."
      >
        {eventsQuery.isLoading ? (
          <LoadingState label="Memuat linimasa…" />
        ) : eventsQuery.error ? (
          <ErrorState error={eventsQuery.error} onRetry={() => void eventsQuery.refetch()} />
        ) : eventsQuery.data && eventsQuery.data.data.length === 0 ? (
          <p className="text-sm text-slate-500">Belum ada sinyal tercatat.</p>
        ) : (
          <TableWrap>
            <Table>
              <thead className="bg-slate-50">
                <tr>
                  <Th>Waktu</Th>
                  <Th>Sinyal</Th>
                  <Th>Detail</Th>
                </tr>
              </thead>
              <tbody className="divide-y divide-slate-100">
                {eventsQuery.data?.data.map((event) => (
                  <tr key={event.id}>
                    <Td className="whitespace-nowrap text-xs text-slate-600">
                      {formatDateTime(event.occurred_at)}
                    </Td>
                    <Td>
                      <Badge tone="neutral">
                        {EVENT_LABELS[event.event_type] ?? event.event_type}
                      </Badge>
                    </Td>
                    <Td className="text-[11px] text-slate-500">
                      {event.details && Object.keys(event.details).length > 0
                        ? JSON.stringify(event.details)
                        : '—'}
                    </Td>
                  </tr>
                ))}
              </tbody>
            </Table>
          </TableWrap>
        )}
        {eventsQuery.data && eventsQuery.data.meta.total_pages > 1 && (
          <Pagination
            page={eventsQuery.data.meta.page}
            totalPages={eventsQuery.data.meta.total_pages}
            totalItems={eventsQuery.data.meta.total_items}
            onPageChange={setEventPage}
          />
        )}
      </SectionCard>

      <Modal
        open={flagOpen}
        onClose={() => (flagMutation.isPending ? undefined : setFlagOpen(false))}
        title="Tandai attempt"
        description="Flag tidak mengubah poin dan tercatat di audit log."
        footer={
          <>
            <Button
              variant="secondary"
              disabled={flagMutation.isPending}
              onClick={() => setFlagOpen(false)}
            >
              Batal
            </Button>
            <Button
              loading={flagMutation.isPending}
              disabled={flagReason.trim().length < 5}
              onClick={() => flagMutation.mutate()}
            >
              Simpan flag
            </Button>
          </>
        }
      >
        <Field label="Alasan" htmlFor="flag-reason" required hint="5–500 karakter.">
          <Textarea
            id="flag-reason"
            rows={3}
            maxLength={500}
            value={flagReason}
            onChange={(event) => setFlagReason(event.target.value)}
          />
        </Field>
        {flagMutation.error && <ProblemAlert error={flagMutation.error} className="mt-2" />}
      </Modal>

      <Modal
        open={extendOpen}
        onClose={() => (extendMutation.isPending ? undefined : setExtendOpen(false))}
        title="Tambah waktu attempt"
        description="Tambahan waktu hanya untuk attempt IN_PROGRESS; boleh melewati end_at grup."
        footer={
          <>
            <Button
              variant="secondary"
              disabled={extendMutation.isPending}
              onClick={() => setExtendOpen(false)}
            >
              Batal
            </Button>
            <Button
              loading={extendMutation.isPending}
              disabled={
                !Number.isInteger(Number(minutes)) ||
                Number(minutes) < 1 ||
                Number(minutes) > 120 ||
                extendReason.trim().length < 5
              }
              onClick={() => extendMutation.mutate()}
            >
              Tambah waktu
            </Button>
          </>
        }
      >
        <div className="space-y-3">
          <Field
            label="Tambahan menit"
            htmlFor="attempt-extend-minutes"
            required
            hint="1–120 menit."
          >
            <Input
              id="attempt-extend-minutes"
              type="number"
              min={1}
              max={120}
              value={minutes}
              onChange={(event) => setMinutes(event.target.value)}
            />
          </Field>
          <Field label="Alasan" htmlFor="attempt-extend-reason" required hint="5–500 karakter.">
            <Textarea
              id="attempt-extend-reason"
              rows={3}
              maxLength={500}
              value={extendReason}
              onChange={(event) => setExtendReason(event.target.value)}
            />
          </Field>
          {extendMutation.error && <ProblemAlert error={extendMutation.error} />}
        </div>
      </Modal>
    </div>
  );
}

function ScoreAnswerForm({
  attemptId,
  answer,
  version,
  disabled,
  onSaved,
}: {
  attemptId: string;
  answer: AttemptAnswerItem;
  version: number;
  disabled: boolean;
  onSaved: () => void;
}) {
  const toast = useToast();
  const [points, setPoints] = useState(
    answer.points_awarded == null ? '' : String(answer.points_awarded),
  );
  const [feedback, setFeedback] = useState(answer.feedback ?? '');

  const mutation = useMutation({
    mutationFn: () =>
      api.attempts.score(attemptId, answer.question_id, {
        version,
        points_awarded: Number(points),
        feedback: feedback.trim() || null,
      }),
    onSuccess: (result) => {
      toast.push({
        tone: 'success',
        title: 'Nilai tersimpan',
        description:
          result.attempt.status === 'GRADED'
            ? 'Attempt menjadi GRADED. Muat ulang detail untuk versi terbaru.'
            : 'Attempt belum sepenuhnya dinilai. Muat ulang detail untuk versi terbaru.',
      });
      onSaved();
    },
  });

  const pointsNumber = Number(points);
  const valid =
    points !== '' &&
    Number.isInteger(pointsNumber) &&
    pointsNumber >= 0 &&
    pointsNumber <= answer.points;

  return (
    <div className="mt-3 rounded-lg border border-slate-200 bg-slate-50/60 px-3 py-3">
      <p className="text-xs font-semibold uppercase tracking-wide text-slate-500">Penilaian</p>
      {disabled ? (
        <p className="mt-1 text-xs text-amber-800">
          Attempt masih berjalan. Penilaian dapat dilakukan setelah attempt selesai.
        </p>
      ) : (
        <div className="mt-2 space-y-2">
          <div className="grid gap-2 sm:grid-cols-3">
            <Field
              label={`Poin (0–${answer.points})`}
              htmlFor={`score-${answer.question_id}`}
              error={points !== '' && !valid ? `Poin harus 0–${answer.points}.` : undefined}
            >
              <Input
                id={`score-${answer.question_id}`}
                type="number"
                min={0}
                max={answer.points}
                value={points}
                onChange={(event) => setPoints(event.target.value)}
                invalid={points !== '' && !valid}
              />
            </Field>
            <Field
              label="Feedback (opsional)"
              htmlFor={`feedback-${answer.question_id}`}
              className="sm:col-span-2"
            >
              <Input
                id={`feedback-${answer.question_id}`}
                value={feedback}
                maxLength={2000}
                onChange={(event) => setFeedback(event.target.value)}
                placeholder="Catatan untuk kandidat"
              />
            </Field>
          </div>
          {mutation.error && <ProblemAlert error={mutation.error} compact />}
          <div className="flex items-center gap-2">
            <Button
              size="sm"
              loading={mutation.isPending}
              disabled={!valid}
              onClick={() => mutation.mutate()}
            >
              Simpan nilai
            </Button>
            <span className="text-[11px] text-slate-500">Versi attempt: {version}</span>
          </div>
        </div>
      )}
      {answer.scored_at && (
        <p className="mt-1 text-[11px] text-slate-500">
          Terakhir dinilai {formatDateTime(answer.scored_at)}
        </p>
      )}
    </div>
  );
}
