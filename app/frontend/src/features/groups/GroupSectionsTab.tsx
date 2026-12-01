import { useEffect, useRef, useState } from 'react';
import { useMutation, useQuery } from '@tanstack/react-query';
import { api } from '../../lib/api';
import { queryKeys, queryClient } from '../../lib/query';
import { canOperateGroup } from '../../lib/groupOps';
import { useCan } from '../../lib/permissions';
import { SectionCard } from '../../components/PageHeader';
import { Button } from '../../components/Button';
import { Field, Input, Select } from '../../components/Form';
import { Banner, ErrorState, LoadingState, StatusBadge } from '../../components/Feedback';
import { ProblemAlert } from '../../components/ProblemAlert';
import { useToast } from '../../components/Toast';
import { truncate } from '../../lib/format';
import { isApiError } from '../../lib/problem';
import type { AssessmentGroup, GroupQuestionItem, GroupSection, SectionInput } from '../../types/api';

interface SectionDraft {
  id: string | null;
  title: string;
  category_id: string;
  duration_minutes: string;
  is_shuffled: boolean;
  question_ids: string[];
}

function toDraft(section: GroupSection): SectionDraft {
  return {
    id: section.id,
    title: section.title,
    category_id: section.category_id ?? '',
    duration_minutes: section.duration_minutes == null ? '' : String(section.duration_minutes),
    is_shuffled: section.is_shuffled,
    question_ids: section.question_ids,
  };
}

export function GroupSectionsTab({ group }: { group: AssessmentGroup }) {
  const toast = useToast();
  const canWrite = useCan('groups.write');
  const editable = canWrite && canOperateGroup(group, 'editSections');

  const sectionsQuery = useQuery({
    queryKey: queryKeys.groupSections(group.id),
    queryFn: () => api.groups.sections(group.id),
    retry: false,
  });
  const questionsQuery = useQuery({
    queryKey: queryKeys.groupQuestions(group.id),
    queryFn: () => api.groups.questions(group.id),
  });
  const categoriesQuery = useQuery({
    queryKey: queryKeys.categories(),
    queryFn: () => api.categories.list(),
  });

  const [sections, setSections] = useState<SectionDraft[]>([]);
  const [validationError, setValidationError] = useState<string | null>(null);
  const initializedRef = useRef<string | null>(null);

  const questions = questionsQuery.data?.data ?? [];
  const sectionsMissing =
    isApiError(sectionsQuery.error) && sectionsQuery.error.status === 404;
  const sectionsUnavailable = sectionsQuery.error && !sectionsMissing ? sectionsQuery.error : null;

  useEffect(() => {
    if ((!sectionsQuery.data && !sectionsMissing) || !questionsQuery.data) return;
    const key = `${group.id}:${group.version}:${sectionsQuery.data ? 'loaded' : 'missing'}`;
    if (initializedRef.current === key) return;
    initializedRef.current = key;
    const loaded = sectionsQuery.data?.data ?? [];
    if (loaded.length === 0) {
      setSections([
        {
          id: null,
          title: 'Bagian 1',
          category_id: '',
          duration_minutes: '',
          is_shuffled: false,
          question_ids: questionsQuery.data.data.map((question) => question.question_id),
        },
      ]);
    } else {
      setSections(loaded.map(toDraft));
    }
    setValidationError(null);
  }, [sectionsQuery.data, sectionsMissing, questionsQuery.data, group.id, group.version]);

  const mutation = useMutation({
    mutationFn: (payload: { version: number; sections: SectionInput[] }) =>
      api.groups.replaceSections(group.id, payload),
    onSuccess: (result) => {
      toast.push({ tone: 'success', title: 'Susunan bagian tersimpan' });
      initializedRef.current = null;
      queryClient.setQueryData(queryKeys.groupSections(group.id), result);
      void queryClient.invalidateQueries({ queryKey: ['group', group.id] });
    },
  });

  const questionById = new Map(questions.map((question) => [question.question_id, question]));

  const assignedCount = new Map<string, number>();
  for (const section of sections) {
    for (const questionId of section.question_ids) {
      assignedCount.set(questionId, (assignedCount.get(questionId) ?? 0) + 1);
    }
  }

  const updateSection = (index: number, patch: Partial<SectionDraft>) => {
    setSections((current) => current.map((section, rowIndex) => (rowIndex === index ? { ...section, ...patch } : section)));
  };

  const toggleQuestion = (sectionIndex: number, questionId: string) => {
    setSections((current) =>
      current.map((section, rowIndex) => {
        if (rowIndex === sectionIndex) {
          const has = section.question_ids.includes(questionId);
          return {
            ...section,
            question_ids: has
              ? section.question_ids.filter((id) => id !== questionId)
              : [...section.question_ids, questionId],
          };
        }
        return {
          ...section,
          question_ids: section.question_ids.filter((id) => id !== questionId),
        };
      }),
    );
  };

  const addSection = () => {
    if (sections.length >= 10) return;
    setSections((current) => [
      ...current,
      {
        id: null,
        title: `Bagian ${current.length + 1}`,
        category_id: '',
        duration_minutes: '',
        is_shuffled: false,
        question_ids: [],
      },
    ]);
  };

  const removeSection = (index: number) => {
    setSections((current) => current.filter((_, rowIndex) => rowIndex !== index));
  };

  const moveSection = (index: number, direction: -1 | 1) => {
    const target = index + direction;
    if (target < 0 || target >= sections.length) return;
    setSections((current) => {
      const next = [...current];
      const [item] = next.splice(index, 1);
      next.splice(target, 0, item);
      return next;
    });
  };

  const autoArrange = () => {
    if (questions.length === 0) return;
    setSections([
      {
        id: sections[0]?.id ?? null,
        title: sections[0]?.title || 'Bagian 1',
        category_id: sections[0]?.category_id ?? '',
        duration_minutes: sections[0]?.duration_minutes ?? '',
        is_shuffled: sections[0]?.is_shuffled ?? false,
        question_ids: questions.map((question) => question.question_id),
      },
    ]);
  };

  const validate = (): SectionInput[] | null => {
    if (sections.length < 1 || sections.length > 10) {
      setValidationError('Jumlah bagian harus 1 sampai 10.');
      return null;
    }
    for (const [index, section] of sections.entries()) {
      if (!section.title.trim()) {
        setValidationError(`Judul bagian ${index + 1} wajib diisi.`);
        return null;
      }
      if (section.question_ids.length === 0) {
        setValidationError(`Bagian ${index + 1} harus memiliki minimal satu soal.`);
        return null;
      }
      if (section.duration_minutes) {
        const duration = Number(section.duration_minutes);
        if (!Number.isInteger(duration) || duration < 5 || duration > 600) {
          setValidationError(`Durasi bagian ${index + 1} harus 5–600 menit atau kosong.`);
          return null;
        }
      }
    }
    const unassigned = questions.filter((question) => (assignedCount.get(question.question_id) ?? 0) === 0);
    if (unassigned.length > 0) {
      setValidationError(
        `${unassigned.length} soal belum dimasukkan ke bagian mana pun. Setiap soal grup wajib berada di tepat satu bagian.`,
      );
      return null;
    }
    const duplicate = questions.find((question) => (assignedCount.get(question.question_id) ?? 0) > 1);
    if (duplicate) {
      setValidationError('Ada soal yang berada di lebih dari satu bagian.');
      return null;
    }
    setValidationError(null);
    return sections.map((section) => ({
      id: section.id,
      title: section.title.trim(),
      category_id: section.category_id || null,
      duration_minutes: section.duration_minutes ? Number(section.duration_minutes) : null,
      is_shuffled: section.is_shuffled,
      question_ids: section.question_ids,
    }));
  };

  const save = () => {
    const payload = validate();
    if (!payload) return;
    mutation.mutate({ version: group.version, sections: payload });
  };

  if (sectionsQuery.isLoading || questionsQuery.isLoading) {
    return <LoadingState label="Memuat bagian ujian…" />;
  }
  if (questionsQuery.error) {
    return <ErrorState error={questionsQuery.error} onRetry={() => void questionsQuery.refetch()} />;
  }

  const categoryOptions = categoriesQuery.data?.data ?? [];

  return (
    <div className="space-y-4">
      {!editable && (
        <Banner tone="info" title="Bagian hanya dapat diubah pada status Draf">
          Grup ini berstatus {group.status}
          {group.phase ? ` (${group.phase})` : ''}. Susunan bagian ditampilkan sebagai referensi.
        </Banner>
      )}

      {questions.length === 0 && (
        <Banner tone="warning" title="Belum ada soal pada grup">
          Tambahkan soal aktif pada tab Soal sebelum menyusun bagian.
        </Banner>
      )}

      {sectionsUnavailable && (
        <>
          <Banner tone="warning" title="Bagian belum tersedia">
            Server mengembalikan error saat memuat bagian. Periksa kembali setelah grup memiliki soal.
          </Banner>
          <ProblemAlert error={sectionsUnavailable} />
        </>
      )}

      {validationError && <Banner tone="danger" title="Susunan belum valid">{validationError}</Banner>}
      {categoriesQuery.error ? <ProblemAlert error={categoriesQuery.error} compact /> : null}
      {mutation.error && <ProblemAlert error={mutation.error} />}

      <div className="flex flex-wrap items-center justify-between gap-2">
        <div className="flex flex-wrap gap-2">
          {editable && (
            <Button variant="secondary" onClick={autoArrange} disabled={questions.length === 0}>
              Susun otomatis satu bagian
            </Button>
          )}
          {editable && (
            <Button variant="secondary" onClick={addSection} disabled={sections.length >= 10}>
              Tambah bagian
            </Button>
          )}
        </div>
        {editable && (
          <Button
            loading={mutation.isPending}
            onClick={save}
            disabled={
              sections.length === 0 ||
              questions.length === 0 ||
              (!sectionsQuery.data && !sectionsMissing)
            }
          >
            Simpan susunan
          </Button>
        )}
      </div>

      {sections.length === 0 ? (
        <SectionCard>
          <p className="text-sm text-slate-500">
            Belum ada bagian. {editable ? 'Tambahkan bagian dan bagikan soal grup ke dalamnya.' : ''}
          </p>
        </SectionCard>
      ) : (
        <ol className="space-y-3">
          {sections.map((section, index) => {
            const sectionQuestions = section.question_ids
              .map((questionId) => questionById.get(questionId))
              .filter((question): question is GroupQuestionItem => Boolean(question));
            return (
              <li key={section.id ?? `new-${index}`}>
                <SectionCard
                  title={
                    <span className="flex flex-wrap items-center gap-2">
                      Bagian {index + 1}
                      <span className="text-xs font-normal text-slate-500">
                        {section.question_ids.length} soal
                      </span>
                    </span>
                  }
                  actions={
                    editable ? (
                      <div className="flex flex-wrap gap-1">
                        <Button
                          size="sm"
                          variant="secondary"
                          onClick={() => moveSection(index, -1)}
                          disabled={index === 0}
                        >
                          Naik
                        </Button>
                        <Button
                          size="sm"
                          variant="secondary"
                          onClick={() => moveSection(index, 1)}
                          disabled={index === sections.length - 1}
                        >
                          Turun
                        </Button>
                        <Button
                          size="sm"
                          variant="ghost"
                          className="text-red-600 hover:bg-red-50"
                          onClick={() => removeSection(index)}
                        >
                          Hapus bagian
                        </Button>
                      </div>
                    ) : undefined
                  }
                >
                  <div className="grid gap-3 sm:grid-cols-2 lg:grid-cols-4">
                    <Field label="Judul bagian" htmlFor={`section-title-${index}`}>
                      <Input
                        id={`section-title-${index}`}
                        value={section.title}
                        disabled={!editable}
                        onChange={(event) => updateSection(index, { title: event.target.value })}
                        maxLength={100}
                      />
                    </Field>
                    <Field label="Kategori" htmlFor={`section-category-${index}`}>
                      <Select
                        id={`section-category-${index}`}
                        value={section.category_id}
                        disabled={!editable}
                        onChange={(event) => updateSection(index, { category_id: event.target.value })}
                      >
                        <option value="">Tanpa kategori</option>
                        {categoryOptions.map((category) => (
                          <option key={category.id} value={category.id} disabled={category.status !== 'ACTIVE'}>
                            {category.code} — {category.name}
                            {category.status === 'INACTIVE' ? ' (nonaktif)' : ''}
                          </option>
                        ))}
                      </Select>
                    </Field>
                    <Field
                      label="Durasi (menit)"
                      htmlFor={`section-duration-${index}`}
                      hint="Kosong = durasi grup"
                    >
                      <Input
                        id={`section-duration-${index}`}
                        type="number"
                        min={5}
                        max={600}
                        value={section.duration_minutes}
                        disabled={!editable}
                        onChange={(event) => updateSection(index, { duration_minutes: event.target.value })}
                      />
                    </Field>
                    <label className="flex items-end gap-2 pb-2 text-sm text-slate-700">
                      <input
                        type="checkbox"
                        className="h-4 w-4 rounded border-slate-300 text-indigo-600 focus:ring-indigo-500"
                        checked={section.is_shuffled}
                        disabled={!editable}
                        onChange={(event) => updateSection(index, { is_shuffled: event.target.checked })}
                      />
                      Acak urutan soal & opsi
                    </label>
                  </div>

                  <div className="mt-3 border-t border-slate-100 pt-3">
                    <p className="mb-2 text-xs font-semibold uppercase tracking-wide text-slate-500">
                      Soal pada bagian ini
                    </p>
                    {questions.length === 0 ? (
                      <p className="text-sm text-slate-500">Belum ada soal pada grup.</p>
                    ) : (
                      <ul className="grid gap-1.5 lg:grid-cols-2">
                        {questions.map((question) => {
                          const checked = section.question_ids.includes(question.question_id);
                          const assignedElsewhere =
                            !checked && (assignedCount.get(question.question_id) ?? 0) > 0;
                          return (
                            <li key={question.question_id}>
                              <label
                                className={`flex items-start gap-2 rounded-lg border px-2 py-1.5 text-xs ${
                                  checked ? 'border-indigo-200 bg-indigo-50/50' : 'border-slate-200'
                                } ${!editable ? 'opacity-80' : 'cursor-pointer hover:bg-slate-50'}`}
                              >
                                <input
                                  type="checkbox"
                                  className="mt-0.5 h-3.5 w-3.5 rounded border-slate-300 text-indigo-600 focus:ring-indigo-500"
                                  checked={checked}
                                  disabled={!editable}
                                  onChange={() => toggleQuestion(index, question.question_id)}
                                />
                                <span className="min-w-0 flex-1">
                                  <span className="block text-slate-800">{truncate(question.body, 90)}</span>
                                  <span className="mt-0.5 flex flex-wrap items-center gap-1">
                                    <StatusBadge kind="questionType" value={question.type} />
                                    <span className="text-[10px] text-slate-500">{question.points} poin</span>
                                    {assignedElsewhere && (
                                      <span className="text-[10px] text-amber-700">
                                        dipindahkan dari bagian lain jika dicentang
                                      </span>
                                    )}
                                  </span>
                                </span>
                              </label>
                            </li>
                          );
                        })}
                      </ul>
                    )}
                  </div>

                  {sectionQuestions.length > 0 && (
                    <p className="mt-2 text-xs text-slate-500">
                      Terpilih: {sectionQuestions.map((question) => `#${question.position}`).join(', ')}
                    </p>
                  )}
                </SectionCard>
              </li>
            );
          })}
        </ol>
      )}
    </div>
  );
}
