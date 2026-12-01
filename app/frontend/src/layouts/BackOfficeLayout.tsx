import { useState } from 'react';
import { NavLink, Outlet } from 'react-router-dom';
import { cn } from '../components/cn';
import { useAuthStore } from '../stores/auth';
import { hasPermission, ROLE_LABELS, useCan } from '../lib/permissions';
import { useLogout } from '../features/auth/useAuth';
import { APP_NAME } from '../lib/env';
import { MaskedPiiBadge } from '../components/Feedback';
import type { Permission } from '../types/api';

interface NavItem {
  to: string;
  label: string;
  permission: Permission;
  section: string;
}

const NAV_ITEMS: NavItem[] = [
  { to: '/candidates', label: 'Kandidat', permission: 'candidates.read', section: 'Operasional' },
  { to: '/groups', label: 'Grup Asesmen', permission: 'groups.read', section: 'Operasional' },
  { to: '/questions', label: 'Bank Soal', permission: 'questions.read', section: 'Konten' },
  { to: '/divisions', label: 'Divisi', permission: 'divisions.read', section: 'Master Data' },
  { to: '/categories', label: 'Kategori', permission: 'groups.read', section: 'Master Data' },
  { to: '/users', label: 'Pengguna', permission: 'users.manage', section: 'Administrasi' },
  { to: '/audit-logs', label: 'Audit Log', permission: 'audit.read', section: 'Administrasi' },
  { to: '/account', label: 'Akun', permission: 'candidates.read', section: 'Akun' },
];

const SECTIONS = ['Operasional', 'Konten', 'Master Data', 'Administrasi', 'Akun'];

function NavItems({ onNavigate }: { onNavigate?: () => void }) {
  const user = useAuthStore((state) => state.user);
  const visible = NAV_ITEMS.filter((item) => hasPermission(user, item.permission));
  return (
    <nav className="flex-1 space-y-5 overflow-y-auto px-3 py-4">
      {SECTIONS.map((section) => {
        const items = visible.filter((item) => item.section === section);
        if (items.length === 0) return null;
        return (
          <div key={section}>
            <p className="px-3 pb-1.5 text-[11px] font-semibold uppercase tracking-wider text-slate-400">
              {section}
            </p>
            <ul className="space-y-0.5">
              {items.map((item) => (
                <li key={item.to}>
                  <NavLink
                    to={item.to}
                    onClick={onNavigate}
                    className={({ isActive }) =>
                      cn(
                        'flex items-center gap-2.5 rounded-lg px-3 py-2 text-sm font-medium transition-colors',
                        isActive
                          ? 'bg-indigo-50 text-indigo-700'
                          : 'text-slate-600 hover:bg-slate-100 hover:text-slate-900',
                      )
                    }
                  >
                    <span className="h-1.5 w-1.5 rounded-full bg-current opacity-60" />
                    {item.label}
                  </NavLink>
                </li>
              ))}
            </ul>
          </div>
        );
      })}
    </nav>
  );
}

function Brand() {
  return (
    <div className="flex h-16 items-center gap-2.5 border-b border-slate-200 px-5">
      <span className="flex h-9 w-9 items-center justify-center rounded-xl bg-indigo-600 text-sm font-bold text-white">
        A
      </span>
      <div>
        <p className="text-sm font-semibold tracking-tight text-slate-900">{APP_NAME}</p>
        <p className="text-[11px] text-slate-500">Back Office</p>
      </div>
    </div>
  );
}

export function BackOfficeLayout() {
  const [mobileOpen, setMobileOpen] = useState(false);
  const user = useAuthStore((state) => state.user);
  const logout = useLogout();
  const canReadPii = useCan('candidates.read_pii');

  const initials = (user?.full_name ?? '?')
    .split(' ')
    .slice(0, 2)
    .map((part) => part[0]?.toUpperCase() ?? '')
    .join('');

  return (
    <div className="min-h-screen bg-slate-50">
      <aside className="fixed inset-y-0 left-0 z-30 hidden w-64 flex-col border-r border-slate-200 bg-white lg:flex">
        <Brand />
        <NavItems />
        <div className="border-t border-slate-200 p-3">
          <div className="rounded-lg bg-slate-50 px-3 py-2">
            <div className="flex items-center gap-2">
              <span className="flex h-8 w-8 items-center justify-center rounded-full bg-indigo-100 text-xs font-semibold text-indigo-700">
                {initials}
              </span>
              <div className="min-w-0">
                <p className="truncate text-xs font-semibold text-slate-800">{user?.full_name}</p>
                <p className="truncate text-[11px] text-slate-500">
                  {user ? ROLE_LABELS[user.role] : ''}
                </p>
              </div>
            </div>
            {!canReadPii && (
              <div className="mt-2">
                <MaskedPiiBadge />
              </div>
            )}
            <button
              type="button"
              onClick={() => void logout()}
              className="mt-2 w-full rounded-md border border-slate-300 bg-white px-2 py-1.5 text-xs font-medium text-slate-600 hover:bg-slate-100"
            >
              Keluar
            </button>
          </div>
        </div>
      </aside>

      <div className="lg:pl-64">
        <header className="sticky top-0 z-20 flex h-14 items-center justify-between gap-3 border-b border-slate-200 bg-white/95 px-4 backdrop-blur sm:px-6">
          <div className="flex items-center gap-2">
            <button
              type="button"
              onClick={() => setMobileOpen((open) => !open)}
              className="rounded-lg border border-slate-300 p-1.5 text-slate-600 hover:bg-slate-100 lg:hidden"
              aria-label="Buka menu"
              aria-expanded={mobileOpen}
            >
              <svg viewBox="0 0 20 20" className="h-5 w-5" fill="none" stroke="currentColor" strokeWidth="1.7">
                <path d="M3 5h14M3 10h14M3 15h14" strokeLinecap="round" />
              </svg>
            </button>
            <span className="text-sm font-medium text-slate-500">
              {user ? ROLE_LABELS[user.role] : ''}
            </span>
            {!canReadPii && <MaskedPiiBadge />}
          </div>
          <div className="flex items-center gap-3">
            <div className="hidden text-right sm:block">
              <p className="text-xs font-semibold text-slate-800">{user?.full_name}</p>
              <p className="text-[11px] text-slate-500">{user?.email}</p>
            </div>
            <NavLink
              to="/account"
              className="flex h-9 w-9 items-center justify-center rounded-full bg-indigo-100 text-xs font-semibold text-indigo-700 hover:bg-indigo-200"
              aria-label="Buka akun"
            >
              {initials}
            </NavLink>
          </div>
        </header>

        {mobileOpen && (
          <div className="border-b border-slate-200 bg-white lg:hidden">
            <NavItems onNavigate={() => setMobileOpen(false)} />
            <div className="border-t border-slate-200 px-4 py-3">
              <button
                type="button"
                onClick={() => void logout()}
                className="w-full rounded-lg border border-slate-300 px-3 py-2 text-sm font-medium text-slate-600 hover:bg-slate-100"
              >
                Keluar
              </button>
            </div>
          </div>
        )}

        <main className="mx-auto w-full max-w-7xl px-4 py-6 sm:px-6 lg:py-8">
          <Outlet />
        </main>
      </div>
    </div>
  );
}
