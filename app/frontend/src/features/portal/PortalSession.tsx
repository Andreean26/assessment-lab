import { createContext, useContext, type ReactNode } from 'react';
import { useQuery } from '@tanstack/react-query';
import { Link } from 'react-router-dom';
import { api, PORTAL_LOGIN_URL } from '../../lib/api';
import { queryKeys, queryClient } from '../../lib/query';
import { ApiError } from '../../lib/problem';
import { APP_NAME } from '../../lib/env';
import { Button } from '../../components/Button';
import { ErrorState, LoadingState } from '../../components/Feedback';
import type { PortalMe } from '../../types/api';

interface PortalSessionValue {
  candidate: PortalMe;
  logout: () => Promise<void>;
}

const PortalSessionContext = createContext<PortalSessionValue | null>(null);

export function usePortalSession(): PortalSessionValue {
  const context = useContext(PortalSessionContext);
  if (!context) throw new Error('usePortalSession harus dipakai di dalam PortalSessionProvider');
  return context;
}

export function PortalSessionProvider({ children }: { children: ReactNode }) {
  const query = useQuery({
    queryKey: queryKeys.portalMe,
    queryFn: api.portal.me,
    retry: false,
    staleTime: 60_000,
  });

  if (query.isLoading) {
    return (
      <div className="flex min-h-screen items-center justify-center bg-slate-50">
        <LoadingState label="Memeriksa sesi portal…" />
      </div>
    );
  }

  if (query.error) {
    if (query.error instanceof ApiError && query.error.status === 401) {
      return <PortalLoginScreen />;
    }
    return (
      <div className="mx-auto max-w-xl px-4 py-16">
        <ErrorState error={query.error} onRetry={() => void query.refetch()} />
      </div>
    );
  }

  if (!query.data) return null;

  const logout = async () => {
    try {
      await api.portal.logout();
    } finally {
      queryClient.removeQueries({ queryKey: ['portal'] });
      window.location.assign('/portal');
    }
  };

  return (
    <PortalSessionContext.Provider value={{ candidate: query.data, logout }}>
      {children}
    </PortalSessionContext.Provider>
  );
}

function PortalLoginScreen() {
  return (
    <div className="flex min-h-screen flex-col bg-slate-950">
      <header className="flex items-center justify-between px-6 py-5 text-white">
        <div className="flex items-center gap-2.5">
          <span className="flex h-9 w-9 items-center justify-center rounded-xl bg-indigo-600 text-sm font-bold">A</span>
          <span className="text-sm font-semibold tracking-tight">{APP_NAME} Portal Ujian</span>
        </div>
        <Link to="/login" className="text-xs text-slate-400 hover:text-white">
          Back Office
        </Link>
      </header>
      <main className="flex flex-1 items-center justify-center px-6 py-12">
        <div className="w-full max-w-md space-y-5 rounded-2xl border border-slate-800 bg-slate-900 p-8 text-slate-100">
          <div className="space-y-1.5">
            <h1 className="text-xl font-semibold">Masuk ke Portal Ujian</h1>
            <p className="text-sm leading-relaxed text-slate-300">
              Gunakan akun Google dengan email yang didaftarkan tim rekrutmen. Tidak ada tautan
              undangan atau kata sandi; kelayakan diperiksa ulang di setiap permintaan.
            </p>
          </div>
          <a
            href={PORTAL_LOGIN_URL}
            className="flex h-11 w-full items-center justify-center gap-3 rounded-lg bg-white text-sm font-medium text-slate-800 transition-colors hover:bg-slate-100"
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
          <div className="rounded-lg border border-slate-800 bg-slate-950/60 px-3 py-2 text-xs leading-relaxed text-slate-400">
            Hanya kandidat aktif yang terdaftar pada minimal satu grup PUBLISHED yang dapat masuk.
            Bila ditolak, hubungi tim rekrutmen.
          </div>
          <Button variant="ghost" className="w-full text-slate-300 hover:bg-slate-800 hover:text-white" onClick={() => void queryClient.invalidateQueries({ queryKey: queryKeys.portalMe })}>
            Sudah masuk? Periksa ulang sesi
          </Button>
        </div>
      </main>
    </div>
  );
}
