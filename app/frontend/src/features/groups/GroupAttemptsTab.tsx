import { useState } from 'react';
import { Link, useSearchParams } from 'react-router-dom';
import { keepPreviousData, useMutation, useQuery } from '@tanstack/react-query';
import { api } from '../../lib/api';
import { queryKeys } from '../../lib/query';
import { formatDateTime, formatRemaining } from '../../lib/format';
import { useCan } from '../../lib/permissions';
import { saveDownloadedFile } from '../../lib/download';
import { isApiError } from '../../lib/problem';
import { SectionCard } from '../../components/PageHeader';
import { Button } from '../../components/Button';
import { Field, Input, Select, Textarea } from '../../components/Form';
import { Badge, EmptyState, ErrorState, LoadingState, MaskedPiiBadge, StatusBadge } from '../../components/Feedback';
import { Modal } from '../../components/Modal';
import { ProblemAlert } from '../../components/ProblemAlert';
import { Pagination, Table, TableRow, TableWrap, Td, Th } from '../../components/Table';
import { useToast } from '../../components/Toast';
import { GroupMonitorCard } from './GroupMonitorCard';
import { GroupAnalyticsCard } from './GroupAnalyticsCard';
import type { AssessmentGroup } from '../../types/api';

export function GroupAttemptsTab({ group }: { group: AssessmentGroup }) {
  const toast = useToast();
  const [params, setParams] = useSearchParams();
  const canRead = useCan('attempts.read');
  const canManage = useCan('attempts.manage');
  const canExport = useCan('exports.run');
  const canAnalytics = useCan('analytics.read');
  const canReadPii = useCan('candidates.read_pii');

  const page = Number(params.get('attempt_page') ?? '1') || 1;
  const statusFilter = params.get('attempt_status') ?? '';

  const [includePii, setIncludePii] = useState(false);
  const [exporting, setExporting] = useState(false);
  const [exportError, setExportError] = useState<unknown>(null);
  const [extendOpen, setExtendOpen] = useState(false);
  const [minutes, setMinutes] = useState('10');
  const [reason, setReason] = useState('');
  const [sectionId, setSectionId] = useState('');
  const [webhookOpen, setWebhookOpen] = useState(false);

  const attemptsQuery = useQuery({
    queryKey: queryKeys.groupAttempts(group.id, { page, status: statusFilter }),
    queryFn: () =>
      api.groups.attempts(group.id, {
        page,
        page_size: 20,
        ...(statusFilter ? { status: statusFilter } : {}),
      }),
    enabled: canRead,
    placeholderData: keepPreviousData,
  });

  const sectionsQuery = useQuery({
    queryKey: queryKeys.groupSections(group.id),
    queryFn: () => api.groups.sections(group.id),
    enabled: canManage,
    retry: false,
  });

  const extendMutation = useMutation({
    mutationFn: (values: { minutes: number; reason: string; section_id?: string | null }) =>
      api.groups.extendGroup(group.id, values),
    onSuccess: (result) => {
      setExtendOpen(false);
      setReason('');
      toast.push({
        tone: 'success',
        title: `Tambahan ${result.minutes} menit diterapkan ke ${result.extended_ids.length} attempt`,
        description:
          result.skipped_ids.length > 0
            ? `${result.skipped_ids.length} attempt dilewati karena tidak IN_PROGRESS atau melewati batas 600 menit.`
            : undefined,
      });
      void attemptsQuery.refetch();
    },
  });

  const webhookMutation = useMutation({
    mutationFn: () => api.groups.queueWebhook(group.id),
    onSuccess: (result) => {
      setWebhookOpen(false);
      toast.push({
        tone: 'success',
        title: 'Webhook HRIS diantrekan',
        description: `Outbox ID ${result.id} · status ${result.status}.`,
      });
    },
  });

  const handleExport = async () => {
    setExporting(true);
    setExportError(null);
    try {
      const file = await api.groups.exportResults(group.id, includePii && canReadPii);
      saveDownloadedFile(file);
      toast.push({ tone: 'success', title: 'CSV hasil diunduh' });
    } catch (error) {
      setExportError(error);
    } finally {
      setExporting(false);
    }
  };

  const setQuery = (next: { page?: number; status?: string }) => {
    const search = new URLSearchParams(params);
    if (next.page !== undefined) {
      if (next.page <= 1) search.delete('attempt_page');
      else search.set('attempt_page', String(next.page));
    }
    if (next.status !== undefined) {
      if (!next.status) search.delete('attempt_status');
      else search.set('attempt_status', next.status);
      search.delete('attempt_page');
    }
    setParams(search, { replace: true });
  };

  const webhookNotConfigured =
    isApiError(webhookMutation.error) && webhookMutation.error.problem.code === 'EXPORT_WEBHOOK_NOT_CONFIGURED';

  if (!canRead) {
    return (
      <SectionCard>
        <p className="text-sm text-slate-600">Role Anda tidak memiliki permission attempts.read.</p>
      </SectionCard>
    );
  }

  return (
    <div className="space-y-4">
      <SectionCard
        title="Attempt & penilaian"
        description="Satu attempt per kandidat per bagian. Email di-mask tanpa candidates.read_pii."
        actions={
          <div className="flex flex-wrap items-center gap-2">
            {canExport && (
              <>
                <label className="flex items-center gap-1.5 text-xs text-slate-600">
                  <input
                    type="checkbox"
                    className="h-4 w-4 rounded border-slate-300 text-indigo-600 focus:ring-indigo-500"
                    checked={includePii}
                    disabled={!canReadPii}
                    onChange={(event) => setIncludePii(event.target.checked)}
                  />
                  Sertakan PII asli
                </label>
                <Button size="sm" variant="secondary" loading={exporting} onClick={() => void handleExport()}>
                  Unduh CSV
                </Button>
                <Button size="sm" variant="secondary" onClick={() => setWebhookOpen(true)}>
                  Kirim Webhook HRIS
                </Button>
              </>
            )}
            {canManage && (
              <Button size="sm" onClick={() => setExtendOpen(true)}>
                Tambah Waktu Massal
              </Button>
            )}
          </div>
        }
      >
        {exportError ? <ProblemAlert error={exportError} className="mb-3" /> : null}
        {!canReadPii && (
          <p className="mb-3 text-xs text-slate-500">
            Kolom email dan telepon pada CSV tetap di-mask karena role Anda tidak memegang
            candidates.read_pii.
          </p>
        )}

        <div className="mb-3 flex flex-wrap items-end gap-2">
          <Field label="Filter status" htmlFor="attempt-status">
            <Select
              id="attempt-status"
              value={statusFilter}
              onChange={(event) => setQuery({ status: event.target.value })}
            >
              <option value="">Semua status</option>
              <option value="IN_PROGRESS">Sedang dikerjakan</option>
              <option value="SUBMITTED">Dikumpulkan</option>
              <option value="AUTO_SUBMITTED">Dikumpulkan otomatis</option>
              <option value="GRADED">Sudah dinilai</option>
            </Select>
          </Field>
        </div>

        {attemptsQuery.isLoading ? (
          <LoadingState label="Memuat attempt…" />
        ) : attemptsQuery.error ? (
          <ErrorState error={attemptsQuery.error} onRetry={() => void attemptsQuery.refetch()} />
        ) : attemptsQuery.data && attemptsQuery.data.data.length === 0 ? (
          <EmptyState
            title="Belum ada attempt"
            description="Attempt muncul setelah kandidat memulai bagian ujian dari portal."
          />
        ) : (
          <>
            <TableWrap>
              <Table>
                <thead className="bg-slate-50">
                  <tr>
                    <Th>Kandidat</Th>
                    <Th>Bagian</Th>
                    <Th>Status</Th>
                    <Th>Skor</Th>
                    <Th>Mulai / Tenggat</Th>
                    <Th>Sinyal</Th>
                    <Th className="text-right">Aksi</Th>
                  </tr>
                </thead>
                <tbody className="divide-y divide-slate-100">
                  {attemptsQuery.data?.data.map((attempt) => (
                    <TableRow key={attempt.id}>
                      <Td>
                        <span className="font-medium text-slate-900">
                          {attempt.candidate_full_name}
                        </span>
                        <span className="mt-0.5 flex items-center gap-1.5 text-xs text-slate-500">
                          {attempt.candidate_email}
                          {attempt.pii_masked && <MaskedPiiBadge />}
                        </span>
                      </Td>
                      <Td className="text-xs text-slate-600">{attempt.section_title}</Td>
                      <Td>
                        <StatusBadge kind="attempt" value={attempt.status} />
                        {attempt.is_auto_submitted && (
                          <span className="mt-0.5 block text-[11px] text-amber-700">
                            auto-submit
                          </span>
                        )}
                      </Td>
                      <Td className="whitespace-nowrap text-xs">
                        {attempt.score_points == null ? '—' : `${attempt.score_points} / ${attempt.max_points}`}
                      </Td>
                      <Td className="whitespace-nowrap text-xs text-slate-500">
                        {formatDateTime(attempt.started_at)}
                        <br />
                        {formatDateTime(attempt.deadline_at)}
                      </Td>
                      <Td className="whitespace-nowrap text-xs text-slate-600">
                        {attempt.proctoring_event_count} sinyal
                        {attempt.flags_count ? ` · ${attempt.flags_count} flag` : ''}
                        {attempt.extension_minutes > 0
                          ? ` · +${attempt.extension_minutes} menit`
                          : ''}
                      </Td>
                      <Td className="text-right">
                        <Link
                          to={`/attempts/${attempt.id}`}
                          className="text-xs font-medium text-indigo-600 hover:text-indigo-800"
                        >
                          Detail & nilai
                        </Link>
                      </Td>
                    </TableRow>
                  ))}
                </tbody>
              </Table>
            </TableWrap>
            {attemptsQuery.data && (
              <Pagination
                page={attemptsQuery.data.meta.page}
                totalPages={attemptsQuery.data.meta.total_pages}
                totalItems={attemptsQuery.data.meta.total_items}
                onPageChange={(next) => setQuery({ page: next })}
              />
            )}
          </>
        )}
      </SectionCard>

      <GroupMonitorCard groupId={group.id} />
      {canAnalytics && <GroupAnalyticsCard groupId={group.id} />}

      <Modal
        open={extendOpen}
        onClose={() => (extendMutation.isPending ? undefined : setExtendOpen(false))}
        title="Tambah waktu massal"
        description="Menambahkan menit ke setiap attempt IN_PROGRESS pada grup atau bagian terpilih. Attempt lain dilewati."
        footer={
          <>
            <Button variant="secondary" disabled={extendMutation.isPending} onClick={() => setExtendOpen(false)}>
              Batal
            </Button>
            <Button
              loading={extendMutation.isPending}
              disabled={
                !Number.isInteger(Number(minutes)) ||
                Number(minutes) < 1 ||
                Number(minutes) > 120 ||
                reason.trim().length < 5
              }
              onClick={() =>
                extendMutation.mutate({
                  minutes: Number(minutes),
                  reason: reason.trim(),
                  section_id: sectionId || null,
                })
              }
            >
              Tambah waktu
            </Button>
          </>
        }
      >
        <div className="space-y-3">
          <Field label="Tambahan menit" htmlFor="extend-minutes" required hint="1–120 menit.">
            <Input
              id="extend-minutes"
              type="number"
              min={1}
              max={120}
              value={minutes}
              onChange={(event) => setMinutes(event.target.value)}
            />
          </Field>
          <Field label="Bagian" htmlFor="extend-section" hint="Kosongkan untuk semua attempt grup.">
            <Select id="extend-section" value={sectionId} onChange={(event) => setSectionId(event.target.value)}>
              <option value="">Semua bagian</option>
              {sectionsQuery.data?.data.map((section) => (
                <option key={section.id} value={section.id}>
                  {section.position}. {section.title}
                </option>
              ))}
            </Select>
          </Field>
          <Field
            label="Alasan operasional"
            htmlFor="extend-reason"
            required
            error={reason.length > 0 && reason.trim().length < 5 ? 'Alasan minimal 5 karakter.' : undefined}
          >
            <Textarea
              id="extend-reason"
              rows={3}
              maxLength={500}
              value={reason}
              onChange={(event) => setReason(event.target.value)}
              placeholder="Contoh: koneksi internet kandidat terputus 15 menit"
            />
          </Field>
          {extendMutation.error && <ProblemAlert error={extendMutation.error} />}
        </div>
      </Modal>

      <Modal
        open={webhookOpen}
        onClose={() => (webhookMutation.isPending ? undefined : setWebhookOpen(false))}
        title="Kirim hasil ke HRIS"
        description="Webhook ditandatangani HMAC dan diantrekan lewat outbox. Hanya hasil GRADED yang dikirim."
        footer={
          <>
            <Button variant="secondary" disabled={webhookMutation.isPending} onClick={() => setWebhookOpen(false)}>
              Batal
            </Button>
            <Button loading={webhookMutation.isPending} onClick={() => webhookMutation.mutate()}>
              Antrekan webhook
            </Button>
          </>
        }
      >
        <p className="text-sm text-slate-700">
          Pengiriman bersifat minimal sekali; penerima harus mendeduplikasi dengan{' '}
          <span className="font-mono">X-CAP-Message-Id</span>.
        </p>
        {webhookNotConfigured && (
          <p className="mt-2 rounded-lg bg-amber-50 px-3 py-2 text-xs text-amber-900">
            Integrasi webhook HRIS belum dikonfigurasi pada environment ini
            (`CAP_HRIS_WEBHOOK_URL` kosong).
          </p>
        )}
        {webhookMutation.error && <ProblemAlert error={webhookMutation.error} className="mt-2" />}
      </Modal>

      <div className="flex flex-wrap items-center gap-2 text-xs text-slate-500">
        <Badge tone="info">Sisa waktu</Badge>
        <span>
          {group.phase === 'ONGOING'
            ? `Jendela grup berakhir ${formatDateTime(group.end_at)} (${formatRemaining(
                group.end_at ? (new Date(group.end_at).getTime() - Date.now()) / 1000 : null,
              )}).`
            : 'Monitor aktif selama ujian berlangsung.'}
        </span>
      </div>
    </div>
  );
}
