import { ApiError, fieldErrorMap, problemMessage } from '../lib/problem';
import { cn } from './cn';

export function ProblemAlert({
  error,
  className,
  compact = false,
}: {
  error: unknown;
  className?: string;
  compact?: boolean;
}) {
  if (!error) return null;
  const isProblem = error instanceof ApiError;
  const problem = isProblem ? error.problem : null;
  const message = problem
    ? problemMessage(problem)
    : error instanceof Error
      ? error.message
      : 'Terjadi kesalahan yang tidak dikenali.';
  const fields = problem ? Object.entries(fieldErrorMap(problem)) : [];
  const offending = problem?.offending_ids ?? [];

  return (
    <div
      className={cn(
        'rounded-xl border border-red-200 bg-red-50 text-red-800',
        compact ? 'px-3 py-2 text-xs' : 'px-4 py-3 text-sm',
        className,
      )}
      role="alert"
    >
      <p className="font-semibold">{message}</p>
      {fields.length > 0 && (
        <ul className="mt-2 list-inside list-disc space-y-1 text-xs">
          {fields.map(([field, fieldMessage]) => (
            <li key={field}>
              <span className="font-mono">{field}</span>: {fieldMessage}
            </li>
          ))}
        </ul>
      )}
      {offending.length > 0 && (
        <div className="mt-2 text-xs">
          <span className="font-semibold">ID bermasalah: </span>
          <span className="font-mono break-all">{offending.join(', ')}</span>
        </div>
      )}
      {problem && (
        <p className="mt-2 text-[11px] leading-relaxed text-red-700/80">
          <span className="font-mono">{problem.code}</span>
          {problem.request_id && (
            <>
              {' · request '}
              <span className="font-mono">{problem.request_id}</span>
            </>
          )}
          {problem.detail && problem.detail !== message && (
            <span className="mt-1 block break-words text-red-700/70">{problem.detail}</span>
          )}
        </p>
      )}
    </div>
  );
}
