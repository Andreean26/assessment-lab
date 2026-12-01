import type { FieldValues, Path, UseFormSetError } from 'react-hook-form';
import { ApiError } from './problem';

/**
 * Memetakan `problem.errors[].field` (snake_case dari backend) ke field form.
 * Error yang tidak dikenal tetap ditampilkan oleh ProblemAlert global.
 */
export function applyServerFieldErrors<T extends FieldValues>(
  error: unknown,
  setError: UseFormSetError<T>,
  fields: readonly Path<T>[],
): number {
  if (!(error instanceof ApiError)) return 0;
  let applied = 0;
  for (const fieldError of error.problem.errors ?? []) {
    const direct = fieldError.field as Path<T>;
    const root = fieldError.field.split('.')[0] as Path<T>;
    const path = fields.includes(direct) ? direct : fields.includes(root) ? root : null;
    if (!path) continue;
    setError(path, { type: 'server', message: fieldError.message });
    applied += 1;
  }
  return applied;
}
