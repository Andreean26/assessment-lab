import { useQuery } from '@tanstack/react-query';
import { api } from '../../lib/api';
import { queryKeys } from '../../lib/query';
import { PERMISSION_LABELS, ROLE_LABELS } from '../../lib/permissions';
import { formatDateTime } from '../../lib/format';
import { PageHeader, DetailRow, SectionCard } from '../../components/PageHeader';
import { Badge, ErrorState, LoadingState, MaskedPiiBadge, StatusBadge } from '../../components/Feedback';
import { useLogout } from '../auth/useAuth';
import type { Permission } from '../../types/api';

export function AccountPage() {
  const { data: user, isLoading, error, refetch } = useQuery({
    queryKey: queryKeys.me,
    queryFn: api.me,
  });
  const logout = useLogout();

  if (isLoading) return <LoadingState label="Memuat profil…" />;
  if (error) return <ErrorState error={error} onRetry={() => void refetch()} />;
  if (!user) return null;

  const permissions = (user.permissions ?? []) as Permission[];
  const piiMasked = !permissions.includes('candidates.read_pii');

  return (
    <div className="space-y-5">
      <PageHeader
        title="Akun"
        description="Profil, role, dan permission yang diterima dari GET /api/v1/me."
        actions={
          <button
            type="button"
            onClick={() => void logout()}
            className="inline-flex h-10 items-center rounded-lg border border-slate-300 bg-white px-4 text-sm font-medium text-slate-700 hover:bg-slate-50"
          >
            Keluar
          </button>
        }
      />

      <div className="grid gap-4 lg:grid-cols-3">
        <SectionCard title="Profil" className="lg:col-span-1">
          <div className="flex items-center gap-3">
            <span className="flex h-12 w-12 items-center justify-center rounded-full bg-indigo-100 text-base font-semibold text-indigo-700">
              {user.full_name
                .split(' ')
                .slice(0, 2)
                .map((part) => part[0]?.toUpperCase() ?? '')
                .join('')}
            </span>
            <div className="min-w-0">
              <p className="truncate text-sm font-semibold text-slate-900">{user.full_name}</p>
              <p className="truncate text-xs text-slate-500">{user.email}</p>
            </div>
          </div>
          <div className="mt-4 flex flex-wrap gap-2">
            <Badge tone="indigo">{ROLE_LABELS[user.role]}</Badge>
            <StatusBadge kind="user" value={user.status} />
            {piiMasked && <MaskedPiiBadge />}
          </div>
          <dl className="mt-4 divide-y divide-slate-100">
            <DetailRow label="Terakhir masuk">{formatDateTime(user.last_login_at)}</DetailRow>
            <DetailRow label="Dibuat">{formatDateTime(user.created_at)}</DetailRow>
            <DetailRow label="Diperbarui">{formatDateTime(user.updated_at)}</DetailRow>
          </dl>
        </SectionCard>

        <SectionCard
          title="Permission"
          description="Aksi yang tidak diizinkan disembunyikan di seluruh antarmuka."
          className="lg:col-span-2"
        >
          {permissions.length === 0 ? (
            <p className="text-sm text-slate-500">Tidak ada permission yang dilaporkan.</p>
          ) : (
            <ul className="grid gap-2 sm:grid-cols-2">
              {permissions.map((permission) => (
                <li
                  key={permission}
                  className="rounded-lg border border-slate-200 bg-slate-50 px-3 py-2 text-sm text-slate-700"
                >
                  <span className="font-medium">{PERMISSION_LABELS[permission] ?? permission}</span>
                  <span className="mt-0.5 block font-mono text-[11px] text-slate-500">{permission}</span>
                </li>
              ))}
            </ul>
          )}
        </SectionCard>
      </div>

      <SectionCard title="Keamanan sesi">
        <ul className="list-inside list-disc space-y-1.5 text-sm leading-relaxed text-slate-600">
          <li>Access token 15 menit hanya disimpan di memory runtime dan tidak pernah di localStorage.</li>
          <li>Refresh token berada di cookie HttpOnly dan dirotasi setiap dipakai.</li>
          <li>Logout mencabut keluarga refresh token dan membersihkan cookie.</li>
        </ul>
      </SectionCard>
    </div>
  );
}
