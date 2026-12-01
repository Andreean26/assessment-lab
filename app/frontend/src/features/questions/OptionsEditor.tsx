import { useFieldArray, type Control, type UseFormRegister, type UseFormSetValue, type UseFormWatch, type FieldErrors } from 'react-hook-form';
import type { QuestionEditorValues } from './questionSchema';
import { Input } from '../../components/Form';
import { Button } from '../../components/Button';
import { cn } from '../../components/cn';

export function OptionsEditor({
  type,
  control,
  register,
  setValue,
  watch,
  errors,
}: {
  type: 'MULTIPLE_CHOICE' | 'WEIGHTED_CHOICE';
  control: Control<QuestionEditorValues>;
  register: UseFormRegister<QuestionEditorValues>;
  setValue: UseFormSetValue<QuestionEditorValues>;
  watch: UseFormWatch<QuestionEditorValues>;
  errors: FieldErrors<QuestionEditorValues>;
}) {
  const { fields, append, remove } = useFieldArray({ control, name: 'options' });
  const options = watch('options') ?? [];

  const addOption = () => {
    if (fields.length >= 6) return;
    append({ position: fields.length + 1, body: '', is_correct: fields.length === 0, weight: '0' });
  };

  const selectCorrect = (index: number) => {
    fields.forEach((_, rowIndex) => {
      setValue(`options.${rowIndex}.is_correct`, rowIndex === index, { shouldValidate: true });
    });
  };

  return (
    <div className="space-y-3">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <div>
          <h3 className="text-sm font-semibold text-slate-900">Opsi jawaban</h3>
          <p className="text-xs text-slate-500">
            {type === 'MULTIPLE_CHOICE'
              ? '2–6 opsi dengan tepat satu jawaban benar.'
              : '2–6 opsi dengan bobot 0–100; minimal satu opsi berbobot 100.'}
          </p>
        </div>
        <Button size="sm" variant="secondary" onClick={addOption} disabled={fields.length >= 6}>
          Tambah opsi
        </Button>
      </div>

      {errors.options?.message && (
        <p className="text-xs font-medium text-red-600" role="alert">
          {errors.options.message}
        </p>
      )}
      {errors.options?.root?.message && (
        <p className="text-xs font-medium text-red-600" role="alert">
          {errors.options.root.message}
        </p>
      )}

      <ul className="space-y-2">
        {fields.map((field, index) => {
          const correct = options[index]?.is_correct;
          return (
            <li
              key={field.id}
              className={cn(
                'rounded-lg border bg-white px-3 py-3',
                correct ? 'border-emerald-300 ring-1 ring-emerald-100' : 'border-slate-200',
              )}
            >
              <div className="flex flex-col gap-3 sm:flex-row sm:items-start">
                <div className="flex items-center gap-2 pt-1 sm:w-28">
                  <span className="inline-flex h-6 w-6 items-center justify-center rounded-full bg-slate-100 text-xs font-semibold text-slate-600">
                    {index + 1}
                  </span>
                  {type === 'MULTIPLE_CHOICE' ? (
                    <label className="inline-flex items-center gap-1.5 text-xs text-slate-600">
                      <input
                        type="radio"
                        name="mcq-correct"
                        className="h-4 w-4 border-slate-300 text-emerald-600 focus:ring-emerald-500"
                        checked={Boolean(correct)}
                        onChange={() => selectCorrect(index)}
                        aria-label={`Tandai opsi ${index + 1} sebagai jawaban benar`}
                      />
                      Benar
                    </label>
                  ) : (
                    <div className="w-24">
                      <Input
                        aria-label={`Bobot opsi ${index + 1}`}
                        type="number"
                        min={0}
                        max={100}
                        className="h-8 px-2 py-1 text-xs"
                        {...register(`options.${index}.weight`)}
                      />
                      <span className="mt-0.5 block text-[10px] text-slate-400">bobot 0–100</span>
                    </div>
                  )}
                </div>
                <div className="min-w-0 flex-1">
                  <Input
                    placeholder={`Teks opsi ${index + 1}`}
                    invalid={Boolean(errors.options?.[index]?.body)}
                    {...register(`options.${index}.body`)}
                  />
                  {errors.options?.[index]?.body?.message && (
                    <p className="mt-1 text-xs text-red-600">{errors.options[index]?.body?.message}</p>
                  )}
                  {type === 'WEIGHTED_CHOICE' && errors.options?.[index]?.weight?.message && (
                    <p className="mt-1 text-xs text-red-600">{errors.options[index]?.weight?.message}</p>
                  )}
                </div>
                <Button
                  size="sm"
                  variant="ghost"
                  className="text-red-600 hover:bg-red-50"
                  onClick={() => remove(index)}
                  disabled={fields.length <= 2}
                >
                  Hapus
                </Button>
              </div>
            </li>
          );
        })}
      </ul>

      {type === 'MULTIPLE_CHOICE' && (
        <p className="text-xs text-slate-500">
          Radio “Benar” menentukan kunci jawaban. Perubahan kunci jawaban tercatat pada audit log.
        </p>
      )}
    </div>
  );
}
