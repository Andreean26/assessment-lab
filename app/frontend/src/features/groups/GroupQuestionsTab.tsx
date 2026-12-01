import { useEffect, useState } from 'react';
import { Link } from 'react-router-dom';
import { useMutation, useQuery } from '@tanstack/react-query';
import { api } from '../../lib/api';
import { queryKeys, queryClient } from '../../lib/query';
import { canOperateGroup } from '../../lib/groupOps';
import { truncate } from '../../lib/format';
import { useCan } from '../../lib/permissions';
import { useDebouncedValue } from '../../lib/useDebouncedValue';
import { SectionCard } from '../../components/PageHeader';
import { Button } from '../../components/Button';
import { Field, Input, Select } from '../../components/Form';
import { Badge, EmptyState, ErrorState, LoadingState, StatusBadge } from '../../components/Feedback';
import { Modal } from '../../components/Modal';
import { ProblemAlert } from '../../components/ProblemAlert';
import { useToast } from '../../components/Toast';
import { isApiError } from '../../lib/problem';
import type { AssessmentGroup, GroupQuestionItem, Question } from '../../types/api';

export function GroupQuestionsTab({ group }: { group: AssessmentGroup }) {
  const toast = useToast();
  const canWrite = useCan('groups.write');
  const canAdd = canWrite && canOperateGroup(group, 'addQuestion');
  const canRemove = canWrite && canOperateGroup(group, 'removeQuestion');
  const canReorder = canWrite && canOperateGroup(group, 'reorderQuestion');

  const query = useQuery({
    queryKey: queryKeys.groupQuestions(group.id),
    queryFn: () => api.groups.questions(group.id),
  });

  const [order, setOrder] = useState<GroupQuestionItem[]>([]);
  const [orderDirty, setOrderDirty] = useState(false);
  const [addOpen, setAddOpen] = useState(false);
  const [search, setSearch] = useState('');
  const debouncedSearch = useDebouncedValue(search, 300);
  const [typeFilter, setTypeFilter] = useState('');
  const [selected, setSelected] = useState<Map<string, Question>>(new Map());
  const [points, setPoints] = useState('1');
  const [removeTarget, setRemoveTarget] = useState<GroupQuestionItem | null>(null);

  useEffect(() => {
    if (!query.data) return;
    setOrder(query.data.data);
    setOrderDirty(false);
  }, [query.data]);

  const existingIds = new Set(query.data?.data.map((item) => item.question_id) ?? []);

  const searchQuery = useQuery({
    queryKey: queryKeys.questions({ scope: 'group-add', group: group.id, q: debouncedSearch, type: typeFilter }),
    queryFn: () =>
      api.questions.list({
        page: 1,
        page_size: 50,
        status: 'ACTIVE',
        type: typeFilter || undefined,
        q: debouncedSearch.trim().length >= 2 ? debouncedSearch.trim() : undefined,
      }),
    enabled: addOpen,
  });

  const addMutation = useMutation({
    mutationFn: () =>
      api.groups.addQuestions(group.id, Array.from(selected.keys()), Number(points)),
    onSuccess: (result) => {
      toast.push({
        tone: 'success',
        title: `${result.added_ids.length} soal ditambahkan`,
        description:
          result.already_member_ids.length > 0
            ? `${result.already_member_ids.length} soal sudah ada di grup.`
            : undefined,
      });
      setSelected(new Map());
      setAddOpen(false);
      void queryClient.invalidateQueries({ queryKey: ['group', group.id] });
      void queryClient.invalidateQueries({ queryKey: ['groups'] });
      void queryClient.invalidateQueries({ queryKey: ['questions'] });
    },
  });

  const reorderMutation = useMutation({
    mutationFn: () => api.groups.reorderQuestions(group.id, order.map((item) => item.question_id)),
    onSuccess: () => {
      setOrderDirty(false);
      toast.push({ tone: 'success', title: 'Urutan soal tersimpan' });
      void queryClient.invalidateQueries({ queryKey: queryKeys.groupQuestions(group.id) });
    },
  });

  const removeMutation = useMutation({
    mutationFn: (questionId: string) => api.groups.removeQuestion(group.id, questionId),
    onSuccess: () => {
      setRemoveTarget(null);
      toast.push({ tone: 'success', title: 'Soal dikeluarkan dari grup' });
      void queryClient.invalidateQueries({ queryKey: ['group', group.id] });
      void queryClient.invalidateQueries({ queryKey: ['groups'] });
      void queryClient.invalidateQueries({ queryKey: ['questions'] });
    },
  });

  const move = (index: number, direction: -1 | 1) => {
    const target = index + direction;
    if (target < 0 || target >= order.length) return;
    const next = [...order];
    const [item] = next.splice(index, 1);
    next.splice(target, 0, item);
    setOrder(next);
    setOrderDirty(true);
  };

  const toggleQuestion = (question: Question) => {
    if (selected.size >= 100 && !selected.has(question.id)) return;
    const next = new Map(selected);
    if (next.has(question.id)) next.delete(question.id);
    else next.set(question.id, question);
    setSelected(next);
  };

  const pointsNumber = Number(points);
  const pointsValid = Number.isInteger(pointsNumber) && pointsNumber >= 1 && pointsNumber <= 100;
  const offending = isApiError(addMutation.error) ? addMutation.error.problem.offending_ids ?? [] : [];
  const offendingSet = new Set(offending);

  return (
    <div className="space-y-4">
      <SectionCard
        title="Soal grup"
        description={
          group.status === 'DRAFT'
            ? 'Urutan soal menentukan posisi tampil pada attempt. Setiap soal harus masuk tepat satu bagian sebelum publish.'
            : 'Grup sudah dipublikasikan: daftar ini berasal dari snapshot yang dibekukan saat publish.'
        }
        actions={
          <div className="flex flex-wrap gap-2">
            {canReorder && orderDirty && (
              <>
                <Button
                  size="sm"
                  variant="secondary"
                  onClick={() => {
                    setOrder(query.data?.data ?? []);
                    setOrderDirty(false);
                  }}
                >
                  Batal urutan
                </Button>
                <Button
                  size="sm"
                  loading={reorderMutation.isPending}
                  onClick={() => reorderMutation.mutate()}
                >
                  Simpan urutan
                </Button>
              </>
            )}
            {canAdd && <Button size="sm" onClick={() => setAddOpen(true)}>Tambah Soal</Button>}
          </div>
        }
      >
        {reorderMutation.error && <ProblemAlert error={reorderMutation.error} className="mb-3" />}
        {removeMutation.error && <ProblemAlert error={removeMutation.error} className="mb-3" />}

        {query.isLoading ? (
          <LoadingState label="Memuat soal grup…" />
        ) : query.error ? (
          <ErrorState error={query.error} onRetry={() => void query.refetch()} />
        ) : order.length === 0 ? (
          <EmptyState
            title="Belum ada soal"
            description="Tambahkan soal aktif dari bank soal ke grup ini."
            action={canAdd ? <Button size="sm" onClick={() => setAddOpen(true)}>Tambah Soal</Button> : undefined}
          />
        ) : (
          <ol className="space-y-2">
            {order.map((item, index) => (
              <li
                key={item.question_id}
                className="flex flex-col gap-3 rounded-lg border border-slate-200 px-3 py-3 sm:flex-row sm:items-start"
              >
                <div className="flex items-center gap-2 sm:w-24">
                  <span className="inline-flex h-7 w-7 items-center justify-center rounded-full bg-slate-100 text-xs font-semibold text-slate-600">
                    {index + 1}
                  </span>
                  {canReorder && (
                    <div className="flex flex-col gap-0.5">
                      <button
                        type="button"
                        className="rounded border border-slate-200 px-1 text-[10px] text-slate-600 hover:bg-slate-100 disabled:opacity-30"
                        onClick={() => move(index, -1)}
                        disabled={index === 0}
                        aria-label="Naikkan urutan"
                      >
                        ▲
                      </button>
                      <button
                        type="button"
                        className="rounded border border-slate-200 px-1 text-[10px] text-slate-600 hover:bg-slate-100 disabled:opacity-30"
                        onClick={() => move(index, 1)}
                        disabled={index === order.length - 1}
                        aria-label="Turunkan urutan"
                      >
                        ▼
                      </button>
                    </div>
                  )}
                </div>
                <div className="min-w-0 flex-1">
                  <Link
                    to={`/questions/${item.question_id}`}
                    className="text-sm font-medium text-slate-900 hover:text-indigo-700"
                  >
                    {truncate(item.body, 160)}
                  </Link>
                  <div className="mt-1 flex flex-wrap items-center gap-1.5">
                    <StatusBadge kind="questionType" value={item.type} />
                    <StatusBadge kind="difficulty" value={item.difficulty} />
                    <Badge tone="neutral">{item.points} poin</Badge>
                    {item.is_snapshot && <Badge tone="info">Snapshot</Badge>}
                    {item.question_version != null && (
                      <span className="text-[11px] text-slate-500">v{item.question_version}</span>
                    )}
                    {item.tags.map((tag) => (
                      <Badge key={tag} tone="neutral">
                        {tag}
                      </Badge>
                    ))}
                  </div>
                </div>
                {canRemove && (
                  <Button
                    size="sm"
                    variant="ghost"
                    className="text-red-600 hover:bg-red-50"
                    onClick={() => setRemoveTarget(item)}
                  >
                    Keluarkan
                  </Button>
                )}
              </li>
            ))}
          </ol>
        )}
      </SectionCard>

      <Modal
        open={addOpen}
        onClose={() => (addMutation.isPending ? undefined : setAddOpen(false))}
        title="Tambah soal ke grup"
        description="Hanya soal aktif yang belum dihapus. Maksimal 100 soal per penambahan."
        size="lg"
        dismissable={!addMutation.isPending}
        footer={
          <>
            <Button variant="secondary" disabled={addMutation.isPending} onClick={() => setAddOpen(false)}>
              Batal
            </Button>
            <Button
              loading={addMutation.isPending}
              disabled={selected.size === 0 || !pointsValid}
              onClick={() => addMutation.mutate()}
            >
              Tambah {selected.size > 0 ? `${selected.size} soal` : 'soal'}
            </Button>
          </>
        }
      >
        <div className="space-y-3">
          <div className="grid gap-3 sm:grid-cols-3">
            <Field label="Cari soal" htmlFor="group-question-search" className="sm:col-span-2">
              <Input
                id="group-question-search"
                value={search}
                onChange={(event) => setSearch(event.target.value)}
                placeholder="Teks soal, minimal 2 karakter…"
              />
            </Field>
            <Field label="Tipe" htmlFor="group-question-type">
              <Select id="group-question-type" value={typeFilter} onChange={(event) => setTypeFilter(event.target.value)}>
                <option value="">Semua tipe</option>
                <option value="MULTIPLE_CHOICE">Pilihan ganda</option>
                <option value="ESSAY">Essay</option>
                <option value="WEIGHTED_CHOICE">Pilihan berbobot</option>
                <option value="CODING">Coding</option>
              </Select>
            </Field>
          </div>

          <div className="grid gap-3 sm:grid-cols-3">
            <Field
              label="Poin untuk soal yang ditambahkan"
              htmlFor="group-question-points"
              error={pointsValid ? undefined : 'Poin 1–100.'}
              hint="Nilai ini berlaku untuk semua soal pada request ini."
            >
              <Input
                id="group-question-points"
                type="number"
                min={1}
                max={100}
                value={points}
                onChange={(event) => setPoints(event.target.value)}
                invalid={!pointsValid}
              />
            </Field>
          </div>

          {selected.size > 0 && (
            <div className="flex flex-wrap gap-1.5 rounded-lg bg-slate-50 px-3 py-2">
              {Array.from(selected.values()).map((question) => (
                <button
                  key={question.id}
                  type="button"
                  className="inline-flex max-w-full items-center gap-1 rounded-full bg-indigo-100 px-2 py-0.5 text-xs text-indigo-800"
                  onClick={() => toggleQuestion(question)}
                  title="Klik untuk melepas"
                >
                  <span className="max-w-56 truncate">{truncate(question.body, 50)}</span>
                  <span aria-hidden="true">×</span>
                </button>
              ))}
            </div>
          )}

          {addMutation.error && <ProblemAlert error={addMutation.error} />}

          {searchQuery.isLoading ? (
            <LoadingState label="Mencari soal…" />
          ) : searchQuery.error ? (
            <ErrorState error={searchQuery.error} onRetry={() => void searchQuery.refetch()} />
          ) : searchQuery.data && searchQuery.data.data.length === 0 ? (
            <EmptyState title="Soal tidak ditemukan" description="Ubah kata kunci atau tipe soal." />
          ) : (
            <ul className="max-h-80 space-y-1 overflow-y-auto rounded-lg border border-slate-200 p-2">
              {searchQuery.data?.data.map((question) => {
                const isExisting = existingIds.has(question.id);
                const isSelected = selected.has(question.id);
                const isOffending = offendingSet.has(question.id);
                return (
                  <li key={question.id}>
                    <label
                      className={`flex cursor-pointer items-start gap-3 rounded-lg px-2 py-2 text-sm hover:bg-slate-50 ${
                        isOffending ? 'bg-red-50' : ''
                      } ${isExisting ? 'cursor-not-allowed opacity-60' : ''}`}
                    >
                      <input
                        type="checkbox"
                        className="mt-0.5 h-4 w-4 rounded border-slate-300 text-indigo-600 focus:ring-indigo-500"
                        checked={isSelected || isExisting}
                        disabled={isExisting || (!isSelected && selected.size >= 100)}
                        onChange={() => toggleQuestion(question)}
                      />
                      <span className="min-w-0 flex-1">
                        <span className="line-clamp-2 text-slate-800">{question.body}</span>
                        <span className="mt-1 flex flex-wrap items-center gap-1.5">
                          <StatusBadge kind="questionType" value={question.type} />
                          <StatusBadge kind="difficulty" value={question.difficulty} />
                          {question.used_in_groups_count > 0 && (
                            <span className="text-[11px] text-slate-500">
                              dipakai {question.used_in_groups_count} grup
                            </span>
                          )}
                        </span>
                      </span>
                      {isExisting && <span className="text-[11px] text-slate-500">sudah di grup</span>}
                    </label>
                  </li>
                );
              })}
            </ul>
          )}
        </div>
      </Modal>

      <Modal
        open={removeTarget !== null}
        onClose={() => (removeMutation.isPending ? undefined : setRemoveTarget(null))}
        title="Keluarkan soal dari grup?"
        description="Posisi soal lain akan dirapatkan. Soal tetap ada di bank soal."
        footer={
          <>
            <Button variant="secondary" disabled={removeMutation.isPending} onClick={() => setRemoveTarget(null)}>
              Batal
            </Button>
            <Button
              variant="danger"
              loading={removeMutation.isPending}
              onClick={() => removeTarget && removeMutation.mutate(removeTarget.question_id)}
            >
              Keluarkan
            </Button>
          </>
        }
      >
        {removeTarget && (
          <p className="text-sm text-slate-700">{truncate(removeTarget.body, 240)}</p>
        )}
        {removeMutation.error && <ProblemAlert error={removeMutation.error} compact />}
      </Modal>
    </div>
  );
}
