import { Navigate, useLocation } from 'react-router-dom';
import type { ReactNode } from 'react';
import { useAuthStore } from '../stores/auth';
import { useCan } from '../lib/permissions';
import type { Permission } from '../types/api';
import { Spinner } from '../components/Button';

export function FullScreenLoading({ label = 'Memeriksa sesi…' }: { label?: string }) {
  return (
    <div className="flex min-h-screen flex-col items-center justify-center gap-3 bg-slate-50 text-sm text-slate-500">
      <Spinner className="h-7 w-7 text-indigo-600" />
      <span>{label}</span>
    </div>
  );
}

export function RequireAuth({ children }: { children: ReactNode }) {
  const status = useAuthStore((state) => state.status);
  const location = useLocation();
  if (status === 'loading') return <FullScreenLoading />;
  if (status === 'anonymous') {
    const returnTo = `${location.pathname}${location.search}`;
    return <Navigate to={`/login?return_to=${encodeURIComponent(returnTo)}`} replace />;
  }
  return <>{children}</>;
}

export function RequirePermission({
  permission,
  children,
}: {
  permission: Permission;
  children: ReactNode;
}) {
  const allowed = useCan(permission);
  if (!allowed) return <Navigate to="/access-denied?error=AUTH_FORBIDDEN" replace />;
  return <>{children}</>;
}
