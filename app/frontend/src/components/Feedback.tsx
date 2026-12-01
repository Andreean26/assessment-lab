import type { ReactNode } from 'react';
import { cn } from './cn';
import { Spinner } from './Button';
import { ProblemAlert } from './ProblemAlert';
import type { AttemptStatus, EntityStatus, GroupStatus, MonitorStatus, QuestionDifficulty, QuestionType, UserStatus } from '../types/api';

export type Tone = 'neutral' | 'success' | 'warning' | 'danger' | 'info' | 'indigo';

const toneClasses: Record<Tone, string> = {
  neutral: 'bg-slate-100 text-slate-700 ring-slate-200',
  success: 'bg-emerald-50 text-emerald-700 ring-emerald-200',
  warning: 'bg-amber-50 text-amber-800 ring-amber-200',
  danger: 'bg-red-50 text-red-700 ring-red-200',
  info: 'bg-sky-50 text-sky-700 ring-sky-200',
  indigo: 'bg-indigo-50 text-indigo-700 ring-indigo-200',
};

export function Badge({
  tone = 'neutral',
  children,
  className,
}: {
  tone?: Tone;
  children: ReactNode;
  className?: string;
}) {
  return (
    <span
      className={cn(
        'inline-flex items-center gap-1 rounded-full px-2 py-0.5 text-xs font-medium ring-1 ring-inset',
        toneClasses[tone],
        className,
      )}
    >
      {children}
    </span>
  );
}

const ENTITY_LABELS: Record<EntityStatus, string> = { ACTIVE: 'Aktif', INACTIVE: 'Nonaktif' };
const GROUP_LABELS: Record<GroupStatus, string> = {
  DRAFT: 'Draf',
  PUBLISHED: 'Dipublikasikan',
  ARCHIVED: 'Diarsipkan',
};
const PHASE_LABELS = { UPCOMING: 'Akan datang', ONGOING: 'Berlangsung', ENDED: 'Selesai' } as const;
const USER_LABELS: Record<UserStatus, string> = {
  INVITED: 'Diundang',
  ACTIVE: 'Aktif',
  DISABLED: 'Dinonaktifkan',
};
const ATTEMPT_LABELS: Record<AttemptStatus, string> = {
  IN_PROGRESS: 'Berlangsung',
  SUBMITTED: 'Dikumpulkan',
  AUTO_SUBMITTED: 'Dikumpulkan otomatis',
  GRADED: 'Dinilai',
};
const MONITOR_LABELS: Record<MonitorStatus, string> = {
  NOT_STARTED: 'Belum mulai',
  ...ATTEMPT_LABELS,
};
const QUESTION_TYPE_LABELS: Record<QuestionType, string> = {
  MULTIPLE_CHOICE: 'Pilihan ganda',
  ESSAY: 'Essay',
  WEIGHTED_CHOICE: 'Pilihan berbobot',
  CODING: 'Coding',
};
const DIFFICULTY_LABELS: Record<QuestionDifficulty, string> = {
  EASY: 'Mudah',
  MEDIUM: 'Sedang',
  HARD: 'Sulit',
};

export type StatusKind =
  | 'entity'
  | 'group'
  | 'phase'
  | 'user'
  | 'attempt'
  | 'monitor'
  | 'questionType'
  | 'difficulty';

export function StatusBadge({ kind, value }: { kind: StatusKind; value: string | null | undefined }) {
  if (!value) return <span className="text-slate-400">—</span>;
  switch (kind) {
    case 'entity': {
      const status = value as EntityStatus;
      return <Badge tone={status === 'ACTIVE' ? 'success' : 'neutral'}>{ENTITY_LABELS[status] ?? value}</Badge>;
    }
    case 'group': {
      const status = value as GroupStatus;
      const tone: Tone = status === 'DRAFT' ? 'warning' : status === 'PUBLISHED' ? 'success' : 'neutral';
      return <Badge tone={tone}>{GROUP_LABELS[status] ?? value}</Badge>;
    }
    case 'phase': {
      const phase = value as keyof typeof PHASE_LABELS;
      const tone: Tone = phase === 'ONGOING' ? 'indigo' : phase === 'UPCOMING' ? 'info' : 'neutral';
      return <Badge tone={tone}>{PHASE_LABELS[phase] ?? value}</Badge>;
    }
    case 'user': {
      const status = value as UserStatus;
      const tone: Tone = status === 'ACTIVE' ? 'success' : status === 'INVITED' ? 'info' : 'danger';
      return <Badge tone={tone}>{USER_LABELS[status] ?? value}</Badge>;
    }
    case 'attempt': {
      const status = value as AttemptStatus;
      const tone: Tone =
        status === 'IN_PROGRESS'
          ? 'indigo'
          : status === 'GRADED'
            ? 'success'
            : status === 'AUTO_SUBMITTED'
              ? 'warning'
              : 'info';
      return <Badge tone={tone}>{ATTEMPT_LABELS[status] ?? value}</Badge>;
    }
    case 'monitor': {
      const status = value as MonitorStatus;
      const tone: Tone =
        status === 'IN_PROGRESS'
          ? 'indigo'
          : status === 'GRADED'
            ? 'success'
            : status === 'AUTO_SUBMITTED'
              ? 'warning'
              : status === 'NOT_STARTED'
                ? 'neutral'
                : 'info';
      return <Badge tone={tone}>{MONITOR_LABELS[status] ?? value}</Badge>;
    }
    case 'questionType':
      return <Badge tone="indigo">{QUESTION_TYPE_LABELS[value as QuestionType] ?? value}</Badge>;
    case 'difficulty': {
      const tone: Tone = value === 'EASY' ? 'success' : value === 'MEDIUM' ? 'warning' : 'danger';
      return <Badge tone={tone}>{DIFFICULTY_LABELS[value as QuestionDifficulty] ?? value}</Badge>;
    }
  }
}

const BANNER_TONES: Record<Tone, string> = {
  neutral: 'border-slate-200 bg-slate-50 text-slate-700',
  success: 'border-emerald-200 bg-emerald-50 text-emerald-800',
  warning: 'border-amber-200 bg-amber-50 text-amber-900',
  danger: 'border-red-200 bg-red-50 text-red-800',
  info: 'border-sky-200 bg-sky-50 text-sky-800',
  indigo: 'border-indigo-200 bg-indigo-50 text-indigo-800',
};

export function Banner({
  tone = 'info',
  title,
  children,
  className,
  actions,
}: {
  tone?: Tone;
  title?: ReactNode;
  children?: ReactNode;
  className?: string;
  actions?: ReactNode;
}) {
  return (
    <div className={cn('rounded-xl border px-4 py-3 text-sm', BANNER_TONES[tone], className)} role="status">
      <div className="flex flex-wrap items-start justify-between gap-3">
        <div className="min-w-0 space-y-1">
          {title && <p className="font-semibold">{title}</p>}
          {children && <div className="leading-relaxed">{children}</div>}
        </div>
        {actions && <div className="flex shrink-0 items-center gap-2">{actions}</div>}
      </div>
    </div>
  );
}

export function LoadingState({ label = 'Memuat data…' }: { label?: string }) {
  return (
    <div className="flex flex-col items-center justify-center gap-3 rounded-xl border border-slate-200 bg-white py-14 text-sm text-slate-500">
      <Spinner className="h-6 w-6 text-indigo-600" />
      <span>{label}</span>
    </div>
  );
}

export function EmptyState({
  title,
  description,
  action,
}: {
  title: string;
  description?: string;
  action?: ReactNode;
}) {
  return (
    <div className="flex flex-col items-center justify-center gap-2 rounded-xl border border-dashed border-slate-300 bg-white px-6 py-12 text-center">
      <p className="text-sm font-semibold text-slate-700">{title}</p>
      {description && <p className="max-w-md text-xs leading-relaxed text-slate-500">{description}</p>}
      {action && <div className="mt-2">{action}</div>}
    </div>
  );
}

export function ErrorState({ error, onRetry }: { error: unknown; onRetry?: () => void }) {
  return (
    <div className="space-y-3">
      <ProblemAlert error={error} />
      {onRetry && (
        <div>
          <button
            type="button"
            onClick={onRetry}
            className="text-sm font-medium text-indigo-600 hover:text-indigo-800"
          >
            Coba lagi
          </button>
        </div>
      )}
    </div>
  );
}

export function MaskedPiiBadge() {
  return <Badge tone="warning">PII disamarkan</Badge>;
}

export function ViewerMaskBanner() {
  return (
    <Banner tone="warning" title="Mode Viewer: PII disamarkan">
      Email dan telepon kandidat ditampilkan dalam bentuk masking. Kunci jawaban dan catatan
      kandidat tidak ditampilkan untuk role Anda.
    </Banner>
  );
}
