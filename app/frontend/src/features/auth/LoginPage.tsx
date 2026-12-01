import { useEffect } from 'react';
import { useNavigate, useSearchParams } from 'react-router-dom';
import { AUTH_LOGIN_URL } from '../../lib/api';
import { useAuthStore } from '../../stores/auth';
import { APP_NAME } from '../../lib/env';
import { Badge } from '../../components/Feedback';

function safeReturnTo(value: string | null): string {
  if (!value) return '/';
  if (!value.startsWith('/') || value.startsWith('//') || value.includes('://')) return '/';
  return value;
}

export function LoginPage() {
  const [params] = useSearchParams();
  const navigate = useNavigate();
  const status = useAuthStore((state) => state.status);
  const returnTo = safeReturnTo(params.get('return_to'));

  useEffect(() => {
    if (status === 'authenticated') navigate(returnTo, { replace: true });
  }, [status, navigate, returnTo]);

  return (
    <div className="flex min-h-screen flex-col bg-slate-50 lg:flex-row">
      <div className="flex flex-col justify-between bg-indigo-950 px-8 py-10 text-white lg:w-1/2 lg:px-16 lg:py-14">
        <div className="flex items-center gap-3">
          <span className="flex h-10 w-10 items-center justify-center rounded-xl bg-indigo-500 text-lg font-bold">A</span>
          <span className="text-lg font-semibold tracking-tight">{APP_NAME}</span>
        </div>
        <div className="max-w-md space-y-4 py-10">
          <h1 className="text-3xl font-semibold leading-tight tracking-tight lg:text-4xl">
            Asesmen kandidat, bank soal, dan pengawasan ujian dalam satu tempat.
          </h1>
          <p className="text-sm leading-relaxed text-indigo-200">
            Masuk dengan akun Google Workspace yang sudah di-whitelist oleh Super Admin. Role dan
            status akses ditentukan oleh whitelist internal, bukan oleh akun Google.
          </p>
        </div>
        <p className="text-xs text-indigo-300">
          Access token disimpan hanya di memori browser; refresh token berada di cookie HttpOnly.
        </p>
      </div>

      <div className="flex flex-1 items-center justify-center px-6 py-12">
        <div className="w-full max-w-sm space-y-6">
          <div className="space-y-1.5">
            <h2 className="text-xl font-semibold tracking-tight text-slate-900">Masuk ke Back Office</h2>
            <p className="text-sm text-slate-600">
              Gunakan tombol di bawah untuk memulai login Google OIDC.
            </p>
          </div>

          <a
            href={AUTH_LOGIN_URL(returnTo)}
            className="flex h-11 w-full items-center justify-center gap-3 rounded-lg border border-slate-300 bg-white text-sm font-medium text-slate-700 shadow-sm transition-colors hover:bg-slate-50"
          >
            <svg viewBox="0 0 24 24" className="h-4 w-4" aria-hidden="true">
              <path
                fill="#4285F4"
                d="M23.5 12.3c0-.8-.1-1.6-.2-2.3H12v4.5h6.5a5.6 5.6 0 0 1-2.4 3.6v3h3.9c2.3-2.1 3.5-5.2 3.5-8.8Z"
              />
              <path
                fill="#34A853"
                d="M12 24c3.2 0 5.9-1.1 7.9-2.9l-3.9-3c-1.1.7-2.4 1.1-4 1.1-3.1 0-5.7-2.1-6.6-4.9H1.4v3.1A12 12 0 0 0 12 24Z"
              />
              <path fill="#FBBC05" d="M5.4 14.3a7.2 7.2 0 0 1 0-4.6V6.6H1.4a12 12 0 0 0 0 10.8l4-3.1Z" />
              <path
                fill="#EA4335"
                d="M12 4.8c1.7 0 3.3.6 4.5 1.8l3.4-3.4A12 12 0 0 0 1.4 6.6l4 3.1C6.3 6.9 8.9 4.8 12 4.8Z"
              />
            </svg>
            Masuk dengan Google
          </a>

          <div className="flex flex-wrap items-center gap-2 rounded-lg border border-slate-200 bg-white px-3 py-2 text-xs text-slate-500">
            <Badge tone="neutral">Whitelist</Badge>
            <span>Hanya email yang diundang yang dapat masuk.</span>
          </div>

          <p className="text-xs leading-relaxed text-slate-500">
            Jika akun Anda ditolak, halaman akses akan menampilkan alasan penolakan. Hubungi Super
            Admin untuk undangan atau pengaktifan kembali.
          </p>

          <a href="/portal" className="block text-xs font-medium text-indigo-600 hover:text-indigo-800">
            Saya kandidat — buka Portal Ujian
          </a>
        </div>
      </div>
    </div>
  );
}
