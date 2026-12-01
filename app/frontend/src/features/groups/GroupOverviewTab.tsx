import { useEffect, useState } from 'react';
import { useMutation, useQuery } from '@tanstack/react-query';
import { useForm } from 'react-hook-form';
import { zodResolver } from '@hookform/resolvers/zod';
import { api } from '../../lib/api';
import { queryKeys, queryClient } from '../../lib/query';
import { applyServerFieldErrors } from '../../lib/formErrors';
import { isApiError } from '../../lib/problem';
import { useCan } from '../../lib/permissions';
import { canOperateGroup, groupStage } from '../../lib/groupOps';
import { formatDateTime } from '../../lib/format';
import { SectionCard, DetailRow } from '../../components/PageHeader';
import { Button } from '../../components/Button';
import { Banner } from '../../components/Feedback';
import { ProblemAlert } from '../../components/ProblemAlert';
import { useToast } from '../../components/Toast';
import {
  buildGroupPayload,
  GroupSettingsFields,
  groupFormSchema,
  groupToForm,
  type GroupFormValues,
} from './groupForm';
import type { AssessmentGroup } from '../../types/api';

const STAGE_HINTS: Record<string, string> = {
  DRAFT: 'Semua pengaturan dapat diubah pada status Draf.',
  UPCOMING: 'Nama, deskripsi, jadwal, dan kandidat masih dapat diubah sebelum ujian mulai.',
  ONGOING: 'Ujian sedang berlangsung: hanya deskripsi dan pengaturan hasil yang dapat diubah.',
  ENDED: 'Ujian selesai: hanya pengaturan hasil (ambang lulus dan visibilitas skor) yang dapat diubah.',
  ARCHIVED: 'Grup diarsipkan: hanya pengaturan hasil yang dapat diubah.',
};

export function GroupOverviewTab({ group }: { group: AssessmentGroup }) {
  const toast = useToast();
  const canWrite = useCan('groups.write');
  const [noChanges, setNoChanges] = useState(false);

  const divisionsQuery = useQuery({
    queryKey: queryKeys.divisions(),
    queryFn: () => api.divisions.list(),
  });

  const form = useForm<GroupFormValues>({
    resolver: zodResolver(groupFormSchema),
    defaultValues: groupToForm(group),
  });
  const { reset, formState, handleSubmit, setError } = form;

  useEffect(() => {
    reset(groupToForm(group));
  }, [group, reset]);

  const mutation = useMutation({
    mutationFn: (values: GroupFormValues) => {
      const payload = buildGroupPayload(values);
      const dirty = form.formState.dirtyFields;
      const body: Record<string, unknown> = { version: group.version };
      const allowed: (keyof GroupFormValues)[] = [];
      if (canOperateGroup(group, 'changeDivision')) allowed.push('division_id');
      if (canOperateGroup(group, 'editName')) allowed.push('name');
      if (canOperateGroup(group, 'editDescription')) allowed.push('description');
      if (canOperateGroup(group, 'editSchedule')) {
        allowed.push(
          'start_at',
          'end_at',
          'duration_minutes',
          'latest_start_at',
          'proctoring_level',
          'violation_threshold',
          'violation_action',
        );
      }
      if (canOperateGroup(group, 'editResultSettings')) {
        allowed.push('pass_threshold_percent', 'score_visibility');
      }
      for (const key of allowed) {
        if (dirty[key]) body[key] = payload[key];
      }
      if (Object.keys(body).length <= 1) {
        throw new NoChangesError();
      }
      return api.groups.update(group.id, body);
    },
    onSuccess: (updated) => {
      setNoChanges(false);
      queryClient.setQueryData(queryKeys.group(updated.id), updated);
      void queryClient.invalidateQueries({ queryKey: ['groups'] });
      reset(groupToForm(updated));
      toast.push({ tone: 'success', title: 'Pengaturan grup tersimpan' });
    },
    onError: (error) => {
      if (error instanceof NoChangesError) {
        setNoChanges(true);
        return;
      }
      applyServerFieldErrors(error, setError, [
        'division_id',
        'name',
        'description',
        'start_at',
        'end_at',
        'duration_minutes',
        'pass_threshold_percent',
        'score_visibility',
        'latest_start_at',
        'proctoring_level',
        'violation_threshold',
        'violation_action',
      ]);
    },
  });

  const conflict = isApiError(mutation.error) && mutation.error.problem.code === 'CONCURRENCY_CONFLICT';
  const groupError = mutation.error instanceof NoChangesError ? null : mutation.error;
  const stage = groupStage(group);

  return (
    <div className="space-y-4">
      {conflict && (
        <Banner
          tone="warning"
          title="Data grup sudah berubah"
          actions={
            <Button
              size="sm"
              variant="secondary"
              onClick={() => void queryClient.invalidateQueries({ queryKey: queryKeys.group(group.id) })}
            >
              Muat ulang
            </Button>
          }
        >
          Versi grup yang Anda buka sudah usang. Muat ulang sebelum menyimpan lagi.
        </Banner>
      )}

      {noChanges && <Banner tone="info">Tidak ada perubahan yang perlu disimpan.</Banner>}
      {divisionsQuery.error ? <ProblemAlert error={divisionsQuery.error} /> : null}
      {groupError && <ProblemAlert error={groupError} />}

      <SectionCard
        title="Pengaturan grup"
        description={STAGE_HINTS[stage]}
        actions={
          canWrite ? (
            <Button
              type="submit"
              form="group-settings-form"
              loading={mutation.isPending}
              disabled={!formState.isDirty}
            >
              Simpan perubahan
            </Button>
          ) : undefined
        }
      >
        <form
          id="group-settings-form"
          onSubmit={handleSubmit((values) => mutation.mutate(values))}
          noValidate
        >
          <GroupSettingsFields
            form={form}
            divisions={divisionsQuery.data?.data ?? []}
            disabled={{
              division_id: !canWrite || !canOperateGroup(group, 'changeDivision'),
              name: !canWrite || !canOperateGroup(group, 'editName'),
              description: !canWrite || !canOperateGroup(group, 'editDescription'),
              start_at: !canWrite || !canOperateGroup(group, 'editSchedule'),
              end_at: !canWrite || !canOperateGroup(group, 'editSchedule'),
              duration_minutes: !canWrite || !canOperateGroup(group, 'editSchedule'),
              latest_start_at: !canWrite || !canOperateGroup(group, 'editSchedule'),
              proctoring_level: !canWrite || !canOperateGroup(group, 'editSchedule'),
              violation_threshold: !canWrite || !canOperateGroup(group, 'editSchedule'),
              violation_action: !canWrite || !canOperateGroup(group, 'editSchedule'),
              pass_threshold_percent: !canWrite || !canOperateGroup(group, 'editResultSettings'),
              score_visibility: !canWrite || !canOperateGroup(group, 'editResultSettings'),
            }}
          />
        </form>
      </SectionCard>

      <SectionCard title="Jejak grup">
        <dl className="grid gap-x-8 sm:grid-cols-2">
          <div className="divide-y divide-slate-100">
            <DetailRow label="Dibuat">{formatDateTime(group.created_at)}</DetailRow>
            <DetailRow label="Diperbarui">{formatDateTime(group.updated_at)}</DetailRow>
            <DetailRow label="Dipublikasikan">{formatDateTime(group.published_at)}</DetailRow>
            <DetailRow label="Diarsipkan">{formatDateTime(group.archived_at)}</DetailRow>
          </div>
          <div className="divide-y divide-slate-100">
            <DetailRow label="Versi">{group.version}</DetailRow>
            <DetailRow label="Alasan ditutup">{group.closed_reason ?? '—'}</DetailRow>
            <DetailRow label="Total poin">{group.total_points}</DetailRow>
            <DetailRow label="Kandidat / soal">
              {group.candidates_count} kandidat · {group.questions_count} soal
            </DetailRow>
          </div>
        </dl>
      </SectionCard>
    </div>
  );
}

class NoChangesError extends Error {
  constructor() {
    super('Tidak ada perubahan');
    this.name = 'NoChangesError';
  }
}
