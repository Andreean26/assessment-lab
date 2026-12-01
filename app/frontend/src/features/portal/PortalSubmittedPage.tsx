import { Link, useSearchParams } from 'react-router-dom';
import { Badge } from '../../components/Feedback';
import type { AttemptStatus } from '../../types/api';

const STATUS_COPY: Record<string, { title: string; body: string }> = {
  SUBMITTED: {
    title: 'Jawaban berhasil dikumpulkan',
    body: 'Attempt bagian ini telah dikumpulkan. Jawaban tidak dapat diubah lagi.',
  },
  AUTO_SUBMITTED: {
    title: 'Waktu habis — jawaban dikumpulkan otomatis',
    body: 'Batas waktu bagian tercapai, sehingga sistem mengumpulkan jawaban Anda secara otomatis. Jawaban tidak dapat diubah lagi.',
  },
  GRADED: {
    title: 'Attempt telah dinilai',
    body: 'Seluruh jawaban otomatis telah dinilai. Hasil grup ditampilkan pada daftar ujian sesuai pengaturan visibilitas skor.',
  },
  IN_PROGRESS: {
    title: 'Attempt masih berjalan',
    body: 'Anda masih memiliki attempt yang berjalan. Buka daftar ujian untuk melanjutkannya.',
  },
};

const STATUS_LABELS: Record<AttemptStatus, string> = {
  IN_PROGRESS: 'Berlangsung',
  SUBMITTED: 'Dikumpulkan',
  AUTO_SUBMITTED: 'Dikumpulkan otomatis',
  GRADED: 'Dinilai',
};

export function PortalSubmittedPage() {
  const [params] = useSearchParams();
  const rawStatus = params.get('status') ?? 'SUBMITTED';
  const status = (rawStatus in STATUS_LABELS ? rawStatus : 'SUBMITTED') as AttemptStatus;
  const copy = STATUS_COPY[status] ?? STATUS_COPY.SUBMITTED;

  return (
    <div className="mx-auto max-w-2xl py-8">
      <div className="space-y-5 rounded-2xl border border-slate-200 bg-white p-8 text-center shadow-sm">
        <span className="mx-auto flex h-14 w-14 items-center justify-center rounded-full bg-emerald-50 text-emerald-600">
          <svg viewBox="0 0 24 24" className="h-7 w-7" fill="none" stroke="currentColor" strokeWidth="2">
            <path d="m5 12.5 4.2 4.2L19 6.9" strokeLinecap="round" strokeLinejoin="round" />
          </svg>
        </span>
        <div className="space-y-2">
          <h1 className="text-xl font-semibold tracking-tight text-slate-900">{copy.title}</h1>
          <p className="text-sm leading-relaxed text-slate-600">{copy.body}</p>
        </div>
        <div className="flex justify-center">
          <Badge tone={status === 'GRADED' ? 'success' : status === 'AUTO_SUBMITTED' ? 'warning' : 'info'}>
            {STATUS_LABELS[status]}
          </Badge>
        </div>

        {params.get('group_id') && (
          <p className="text-xs text-slate-500">
            Grup: <span className="font-mono">{params.get('group_id')}</span>
          </p>
        )}

        <div className="flex flex-wrap justify-center gap-2">
          <Link
            to="/portal"
            className="inline-flex h-10 items-center rounded-lg bg-indigo-600 px-4 text-sm font-medium text-white hover:bg-indigo-700"
          >
            Kembali ke daftar ujian
          </Link>
        </div>

        <p className="text-xs leading-relaxed text-slate-500">
          Rincian per soal dan kunci jawaban tidak pernah dibagikan kepada kandidat. Bila grup
          mengizinkan, total skor dan status lulus tampil pada daftar ujian setelah proses penilaian
          selesai.
        </p>
      </div>
    </div>
  );
}
