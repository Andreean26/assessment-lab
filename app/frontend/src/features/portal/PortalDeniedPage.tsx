import { Link, useSearchParams } from 'react-router-dom';
import { PORTAL_LOGIN_URL } from '../../lib/api';
import { Badge } from '../../components/Feedback';

const DENIAL_MESSAGES: Record<string, { title: string; body: string }> = {
  EXAM_NOT_ELIGIBLE: {
    title: 'Anda belum memenuhi syarat mengikuti ujian',
    body: 'Email Google Anda tidak terdaftar sebagai kandidat aktif, belum diundang pada grup ujian yang dipublikasikan, atau akun Google Anda berbeda dari yang terdaftar. Hubungi tim rekrutmen bila menurut Anda ini keliru.',
  },
  AUTH_OAUTH_STATE_INVALID: {
    title: 'Proses login kedaluwarsa',
    body: 'Sesi login portal tidak valid atau sudah kedaluwarsa. Mulai login kembali dari halaman portal.',
  },
  EXAM_DEVICE_NOT_SUPPORTED: {
    title: 'Perangkat tidak didukung',
    body: 'Gunakan laptop atau komputer desktop dengan lebar layar minimal 1024 px untuk mengerjakan ujian.',
  },
};

export function PortalDeniedPage() {
  const [params] = useSearchParams();
  const code = params.get('error') ?? 'EXAM_NOT_ELIGIBLE';
  const message = DENIAL_MESSAGES[code] ?? {
    title: 'Akses portal ditolak',
    body: 'Anda tidak dapat mengakses portal ujian. Hubungi tim rekrutmen untuk bantuan.',
  };

  return (
    <div className="flex min-h-screen items-center justify-center bg-slate-950 px-6 py-12">
      <div className="w-full max-w-lg space-y-5 rounded-2xl border border-slate-800 bg-slate-900 p-8 text-slate-100">
        <div className="flex items-center gap-3">
          <span className="flex h-11 w-11 items-center justify-center rounded-full bg-red-500/10 text-red-400">
            <svg viewBox="0 0 24 24" className="h-5 w-5" fill="none" stroke="currentColor" strokeWidth="1.8">
              <path d="M12 8v5" strokeLinecap="round" />
              <circle cx="12" cy="16.5" r="0.9" fill="currentColor" stroke="none" />
              <path d="M10.3 3.9 2.6 17.4A2 2 0 0 0 4.3 20.4h15.4a2 2 0 0 0 1.7-3L13.7 3.9a2 2 0 0 0-3.4 0Z" />
            </svg>
          </span>
          <div>
            <h1 className="text-lg font-semibold">{message.title}</h1>
            <p className="text-xs text-slate-400">Portal Ujian AssessmentLab</p>
          </div>
        </div>

        <p className="text-sm leading-relaxed text-slate-300">{message.body}</p>

        <div className="flex flex-wrap items-center gap-2 rounded-lg border border-slate-800 bg-slate-950/60 px-3 py-2 text-xs text-slate-400">
          <span>Kode</span>
          <Badge tone="neutral">
            <span className="font-mono">{code}</span>
          </Badge>
        </div>

        <div className="flex flex-wrap gap-2">
          <a
            href={PORTAL_LOGIN_URL}
            className="inline-flex h-10 items-center rounded-lg bg-indigo-600 px-4 text-sm font-medium text-white hover:bg-indigo-500"
          >
            Coba masuk lagi
          </a>
          <Link
            to="/portal"
            className="inline-flex h-10 items-center rounded-lg border border-slate-700 px-4 text-sm font-medium text-slate-200 hover:bg-slate-800"
          >
            Kembali ke portal
          </Link>
        </div>

        <p className="text-xs leading-relaxed text-slate-500">
          Semua penolakan login portal memakai satu kode yang sama untuk mencegah penebakan email
          terdaftar. Tim rekrutmen dapat memeriksa status pendaftaran Anda.
        </p>
      </div>
    </div>
  );
}
