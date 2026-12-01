import { Field, Textarea } from '../../components/Form';
import { Button } from '../../components/Button';
import type { TestCase } from '../../types/api';

export function TestCaseEditor({
  value,
  onChange,
  disabled = false,
  error,
}: {
  value: TestCase[];
  onChange: (testCases: TestCase[]) => void;
  disabled?: boolean;
  error?: string;
}) {
  const visibleCount = value.filter((testCase) => !testCase.is_hidden).length;
  const hiddenCount = value.length - visibleCount;

  const update = (index: number, patch: Partial<TestCase>) => {
    onChange(value.map((item, rowIndex) => (rowIndex === index ? { ...item, ...patch } : item)));
  };

  const add = () => {
    if (value.length >= 20) return;
    onChange([
      ...value,
      { position: value.length + 1, input: '', expected_output: '', is_hidden: value.length > 0 },
    ]);
  };

  const remove = (index: number) => {
    onChange(
      value
        .filter((_, rowIndex) => rowIndex !== index)
        .map((item, rowIndex) => ({ ...item, position: rowIndex + 1 })),
    );
  };

  return (
    <div className="space-y-3">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <div>
          <h3 className="text-sm font-semibold text-slate-900">Test case</h3>
          <p className="text-xs text-slate-500">
            1–20 test. Wajib ada minimal satu terlihat dan satu tersembunyi. Test tersembunyi tidak
            pernah dikirim ke kandidat.
          </p>
        </div>
        <div className="flex items-center gap-2 text-xs">
          <span className="rounded-full bg-sky-50 px-2 py-0.5 text-sky-700">Terlihat {visibleCount}</span>
          <span className="rounded-full bg-slate-100 px-2 py-0.5 text-slate-600">Tersembunyi {hiddenCount}</span>
          <Button size="sm" variant="secondary" onClick={add} disabled={disabled || value.length >= 20}>
            Tambah test
          </Button>
        </div>
      </div>

      {error && (
        <p className="text-xs font-medium text-red-600" role="alert">
          {error}
        </p>
      )}

      {value.length === 0 && (
        <p className="rounded-lg border border-dashed border-slate-300 px-3 py-4 text-xs text-slate-500">
          Belum ada test case. Tambahkan minimal satu test terlihat dan satu test tersembunyi
          sebelum soal dapat dipublikasikan.
        </p>
      )}

      <ul className="space-y-3">
        {value.map((testCase, index) => (
          <li key={index} className="rounded-lg border border-slate-200 bg-slate-50/50 px-3 py-3">
            <div className="flex flex-wrap items-center justify-between gap-2">
              <span className="text-xs font-semibold text-slate-700">Test #{index + 1}</span>
              <div className="flex items-center gap-3">
                <label className="inline-flex items-center gap-1.5 text-xs text-slate-600">
                  <input
                    type="checkbox"
                    className="h-4 w-4 rounded border-slate-300 text-indigo-600 focus:ring-indigo-500"
                    checked={testCase.is_hidden}
                    disabled={disabled}
                    onChange={(event) => update(index, { is_hidden: event.target.checked })}
                  />
                  Tersembunyi
                </label>
                <Button
                  size="sm"
                  variant="ghost"
                  className="text-red-600 hover:bg-red-50"
                  onClick={() => remove(index)}
                  disabled={disabled}
                >
                  Hapus
                </Button>
              </div>
            </div>
            <div className="mt-2 grid gap-2 md:grid-cols-2">
              <Field label="Input (stdin)" htmlFor={`test-input-${index}`}>
                <Textarea
                  id={`test-input-${index}`}
                  rows={3}
                  className="min-h-20 font-mono text-xs"
                  value={testCase.input}
                  disabled={disabled}
                  onChange={(event) => update(index, { input: event.target.value })}
                />
              </Field>
              <Field label="Output yang diharapkan" htmlFor={`test-output-${index}`}>
                <Textarea
                  id={`test-output-${index}`}
                  rows={3}
                  className="min-h-20 font-mono text-xs"
                  value={testCase.expected_output}
                  disabled={disabled}
                  onChange={(event) => update(index, { expected_output: event.target.value })}
                />
              </Field>
            </div>
          </li>
        ))}
      </ul>
    </div>
  );
}
