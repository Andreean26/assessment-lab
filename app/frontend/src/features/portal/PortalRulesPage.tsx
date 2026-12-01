import { useState } from 'react';
import { Link, useNavigate, useParams } from 'react-router-dom';
import { useMutation, useQuery } from '@tanstack/react-query';
import { api } from '../../lib/api';
import { queryKeys, queryClient } from '../../lib/query';
import { formatDateTime } from '../../lib/format';
import { isApiError } from '../../lib/problem';
import { Badge, Banner, ErrorState, LoadingState } from '../../components/Feedback';
import { Button } from '../../components/Button';
import { ProblemAlert } from '../../components/ProblemAlert';
import { useToast } from '../../components/Toast';

const PROCTORING_TEXT: Record<string, string> = {
  BASIC: 'Basic — sistem mencatat sinyal browser tanpa memaksa layar penuh.',
  STANDARD: 'Standard — layar penuh wajib dan clipboard diblokir selama ujian.',
  STRICT: 'Strict — selain layar penuh dan clipboard, perangkat kedua ditolak selama sesi aktif.',
};

export function PortalRulesPage() {
  const { groupId = '' } = useParams<{ groupId: string }>();
  const navigate = useNavigate();
  const toast = useToast();
  const [understood, setUnderstood] = useState(false);

  const query = useQuery({
    queryKey: queryKeys.portalAgreement(groupId),
    queryFn: () => api.portal.agreement(groupId),
    enabled: Boolean(groupId),
    retry: false,
  });

  const acceptMutation = useMutation({
    mutationFn: (hash: string) =>
      api.portal.acceptAgreement(groupId, { rules_version_hash: hash, is_understood: true }),
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: queryKeys.portalExams });
      void queryClient.invalidateQueries({ queryKey: queryKeys.portalAgreement(groupId) });
      toast.push({ tone: 'success', title: 'Aturan ujian disetujui' });
      navigate('/portal');
    },
  });

  const agreement = query.data;
  const outdated =
    isApiError(acceptMutation.error) && acceptMutation.error.problem.code === 'EXAM_AGREEMENT_OUTDATED';

  if (query.isLoading) return <LoadingState label="Memuat aturan ujian…" />;
  if (query.error) return <ErrorState error={query.error} onRetry={() => void query.refetch()} />;
  if (!agreement) return null;

  const alreadyAccepted = Boolean(agreement.accepted_at);

  return (
    <div className="mx-auto max-w-3xl space-y-4">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div>
          <Link to="/portal" className="text-xs font-medium text-indigo-600 hover:text-indigo-800">
            ← Kembali ke daftar ujian
          </Link>
          <h1 className="mt-1 text-xl font-semibold tracking-tight text-slate-900">Aturan Ujian</h1>
          <p className="mt-1 text-xs text-slate-500">
            Template aturan {agreement.rules_template_version} · hash{' '}
            <span className="font-mono">{agreement.rules_version_hash.slice(0, 16)}…</span>
          </p>
        </div>
        <Badge tone={alreadyAccepted ? 'success' : 'warning'}>
          {alreadyAccepted ? `Disetujui ${formatDateTime(agreement.accepted_at)}` : 'Belum disetujui'}
        </Badge>
      </div>

      <div className="flex flex-wrap gap-2">
        <Badge tone="neutral">Proctoring {agreement.proctoring_level}</Badge>
        <Badge tone="neutral">
          Ambang pelanggaran: {agreement.violation_threshold ?? 'tidak ada'}
        </Badge>
        <Badge tone={agreement.violation_action === 'AUTO_SUBMIT' ? 'danger' : 'neutral'}>
          Aksi: {agreement.violation_action === 'AUTO_SUBMIT' ? 'kumpulkan otomatis' : 'tandai saja'}
        </Badge>
      </div>

      <div className="rounded-2xl border border-slate-200 bg-white p-5 shadow-sm">
        <div className="whitespace-pre-wrap text-sm leading-relaxed text-slate-800">
          {agreement.rules_text}
        </div>
      </div>

      <div className="space-y-2 rounded-xl border border-slate-200 bg-white px-4 py-3 text-xs leading-relaxed text-slate-600">
        <p>
          Tingkat proctoring: {PROCTORING_TEXT[agreement.proctoring_level] ?? agreement.proctoring_level}
        </p>
        <p>
          Proctoring browser hanya mencatat sinyal seperti tab disembunyikan, jendela kehilangan
          fokus, keluar layar penuh, salin/tempel, dan penggantian sesi. Sistem tidak dapat
          mendeteksi perangkat kedua; setiap catatan adalah indikasi, bukan bukti.
        </p>
        <p>
          Persetujuan disimpan bersama hash aturan, alamat IP, dan user agent Anda. Jika pengaturan
          grup berubah, Anda wajib menyetujui versi aturan terbaru sebelum memulai bagian.
        </p>
      </div>

      {alreadyAccepted ? (
        <Banner tone="success" title="Anda sudah menyetujui aturan ini">
          Persetujuan tercatat pada {formatDateTime(agreement.accepted_at)}. Anda dapat memulai
          bagian ujian dari daftar ujian.
          <div className="mt-2">
            <Button size="sm" onClick={() => navigate('/portal')}>
              Ke daftar ujian
            </Button>
          </div>
        </Banner>
      ) : (
        <div className="space-y-3 rounded-xl border border-slate-200 bg-white px-4 py-4 shadow-sm">
          <label className="flex items-start gap-3 text-sm text-slate-800">
            <input
              type="checkbox"
              className="mt-0.5 h-4 w-4 rounded border-slate-300 text-indigo-600 focus:ring-indigo-500"
              checked={understood}
              onChange={(event) => setUnderstood(event.target.checked)}
            />
            <span className="font-medium">Saya Mengerti dan Paham Konsekuensinya</span>
          </label>

          {outdated && (
            <div className="rounded-lg bg-amber-50 px-3 py-2 text-xs text-amber-900">
              Aturan ujian berubah sejak halaman ini dimuat. Muat ulang aturan lalu setujui versi
              terbaru.
              <div className="mt-1">
                <Button size="sm" variant="secondary" onClick={() => void query.refetch()}>
                  Muat ulang aturan
                </Button>
              </div>
            </div>
          )}

          {acceptMutation.error && !outdated && <ProblemAlert error={acceptMutation.error} />}

          <div className="flex flex-wrap items-center gap-2">
            <Button
              disabled={!understood}
              loading={acceptMutation.isPending}
              onClick={() => acceptMutation.mutate(agreement.rules_version_hash)}
            >
              Setujui dan lanjutkan
            </Button>
            <Button variant="secondary" onClick={() => navigate('/portal')}>
              Nanti saja
            </Button>
          </div>
          <p className="text-xs text-slate-500">
            Tombol aktif setelah Anda mencentang pernyataan di atas. Persetujuan mengikat Anda pada
            versi aturan yang ditampilkan saat ini.
          </p>
        </div>
      )}
    </div>
  );
}
