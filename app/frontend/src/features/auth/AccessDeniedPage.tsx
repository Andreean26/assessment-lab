import { Link, useSearchParams } from 'react-router-dom';
import { PROBLEM_MESSAGES } from '../../lib/problem';
import { useAuthStore } from '../../stores/auth';
import { Badge } from '../../components/Feedback';

const ERROR_TITLES: Record<string, string> = {
  AUTH_NOT_WHITELISTED: 'Akun tidak terdaftar',
  AUTH_USER_DISABLED: 'Akun dinonaktifkan',
  AUTH_EMAIL_NOT_VERIFIED: 'Email belum terverifikasi',
  AUTH_FORBIDDEN: 'Akses ditolak',
};

export function AccessDeniedPage() {
  const [params] = useSearchParams();
  const status = useAuthStore((state) => state.status);
  const code = params.get('error') ?? 'AUTH_FORBIDDEN';
  const title = ERROR_TITLES[code] ?? 'Akses ditolak';
  const message =
    PROBLEM_MESSAGES[code] ??
    'Anda tidak dapat mengakses halaman ini. Hubungi Super Admin bila menurut Anda ini keliru.';

  return (
    <div className="flex min-h-screen items-center justify-center bg-slate-50 px-4 py-12">
      <div className="w-full max-w-lg space-y-5 rounded-2xl border border-slate-200 bg-white p-8 shadow-sm">
        <div className="flex items-center gap-3">
          <span className="flex h-11 w-11 items-center justify-center rounded-full bg-red-50 text-red-600">
            <svg viewBox="0 0 24 24" className="h-5 w-5" fill="none" stroke="currentColor" strokeWidth="1.8">
              <path d="M12 8v5" strokeLinecap="round" />
              <circle cx="12" cy="16.5" r="0.9" fill="currentColor" stroke="none" />
              <path d="M10.3 3.9 2.6 17.4A2 2 0 0 0 4.3 20.4h15.4a2 2 0 0 0 1.7-3L13.7 3.9a2 2 0 0 0-3.4 0Z" />
            </svg>
          </span>
          <div>
            <h1 className="text-lg font-semibold text-slate-900">{title}</h1>
            <p className="text-xs text-slate-500">AssessmentLab Back Office</p>
          </div>
        </div>

        <p className="text-sm leading-relaxed text-slate-700">{message}</p>

        <div className="space-y-2 rounded-xl bg-slate-50 px-4 py-3 text-xs text-slate-600">
          <div className="flex flex-wrap items-center gap-2">
            <span className="font-medium">Kode alasan</span>
            <Badge tone="neutral">
              <span className="font-mono">{code}</span>
            </Badge>
          </div>
          <p>
            Penolakan login internal dicatat pada audit log. Jika akun Anda baru diundang, pastikan
            login memakai email Google yang diundang.
          </p>
        </div>

        <div className="flex flex-wrap gap-2">
          <Link
            to="/login"
            className="inline-flex h-10 items-center rounded-lg bg-indigo-600 px-4 text-sm font-medium text-white hover:bg-indigo-700"
          >
            Kembali ke login
          </Link>
          {status === 'authenticated' && (
            <Link
              to="/candidates"
              className="inline-flex h-10 items-center rounded-lg border border-slate-300 bg-white px-4 text-sm font-medium text-slate-700 hover:bg-slate-50"
            >
              Kembali ke beranda
            </Link>
          )}
        </div>
      </div>
    </div>
  );
}
