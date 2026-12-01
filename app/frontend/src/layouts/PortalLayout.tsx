import { Link, Outlet } from 'react-router-dom';
import { APP_NAME } from '../lib/env';
import { usePortalSession } from '../features/portal/PortalSession';
import { Badge } from '../components/Feedback';

export function PortalLayout() {
  const { candidate, logout } = usePortalSession();

  return (
    <div className="flex min-h-screen flex-col bg-slate-100">
      <header className="border-b border-slate-200 bg-white">
        <div className="mx-auto flex h-14 w-full max-w-7xl items-center justify-between gap-4 px-4 sm:px-6">
          <Link to="/portal" className="flex items-center gap-2.5">
            <span className="flex h-8 w-8 items-center justify-center rounded-lg bg-indigo-600 text-xs font-bold text-white">
              A
            </span>
            <span className="text-sm font-semibold tracking-tight text-slate-900">{APP_NAME}</span>
            <Badge tone="indigo">Portal Ujian</Badge>
          </Link>
          <div className="flex items-center gap-3">
            <div className="hidden text-right sm:block">
              <p className="text-xs font-semibold text-slate-800">{candidate.full_name}</p>
              <p className="text-[11px] text-slate-500">{candidate.email}</p>
            </div>
            <button
              type="button"
              onClick={() => void logout()}
              className="rounded-lg border border-slate-300 px-3 py-1.5 text-xs font-medium text-slate-600 hover:bg-slate-50"
            >
              Keluar
            </button>
          </div>
        </div>
      </header>

      <main className="mx-auto w-full max-w-7xl flex-1 px-4 py-6 sm:px-6">
        <Outlet />
      </main>

      <footer className="border-t border-slate-200 bg-white px-4 py-3 text-center text-[11px] text-slate-500">
        Proctoring browser bersifat indikatif, bukan bukti. Sesi Anda dicatat untuk keperluan
        integritas ujian.
      </footer>
    </div>
  );
}
