import type { Permission, User, UserRole } from '../types/api';
import { useAuthStore } from '../stores/auth';

export const PERMISSION_LABELS: Record<Permission, string> = {
  'users.manage': 'Kelola pengguna',
  'divisions.read': 'Lihat divisi',
  'divisions.manage': 'Kelola divisi',
  'candidates.read': 'Lihat kandidat',
  'candidates.read_pii': 'Lihat PII kandidat',
  'candidates.write': 'Kelola kandidat',
  'candidates.anonymize': 'Anonimisasi kandidat',
  'questions.read': 'Lihat bank soal',
  'questions.read_answer_key': 'Lihat kunci jawaban',
  'questions.write': 'Kelola bank soal',
  'media.write': 'Unggah media',
  'groups.read': 'Lihat grup asesmen',
  'groups.write': 'Kelola grup asesmen',
  'groups.publish': 'Publish grup asesmen',
  'audit.read': 'Baca audit log',
  'attempts.read': 'Lihat attempt',
  'attempts.grade': 'Nilai essay',
  'attempts.manage': 'Kelola attempt (waktu & flag)',
  'analytics.read': 'Lihat analitik',
  'exports.run': 'Ekspor hasil',
  'categories.manage': 'Kelola kategori',
};

export const ROLE_LABELS: Record<UserRole, string> = {
  SUPER_ADMIN: 'Super Admin',
  ADMIN: 'Admin',
  VIEWER: 'Viewer',
};

export function hasPermission(user: User | null, permission: Permission): boolean {
  if (!user) return false;
  return (user.permissions ?? []).includes(permission);
}

export function useCan(permission: Permission): boolean {
  const user = useAuthStore((state) => state.user);
  return hasPermission(user, permission);
}
