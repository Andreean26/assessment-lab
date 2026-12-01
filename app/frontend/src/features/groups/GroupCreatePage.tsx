import { useState } from 'react';
import { Link, useNavigate } from 'react-router-dom';
import { useMutation, useQuery } from '@tanstack/react-query';
import { useForm } from 'react-hook-form';
import { zodResolver } from '@hookform/resolvers/zod';
import { api } from '../../lib/api';
import { queryKeys, queryClient } from '../../lib/query';
import { applyServerFieldErrors } from '../../lib/formErrors';
import { PageHeader, SectionCard } from '../../components/PageHeader';
import { Button, buttonClasses } from '../../components/Button';
import { Banner, ErrorState } from '../../components/Feedback';
import { ProblemAlert } from '../../components/ProblemAlert';
import { useToast } from '../../components/Toast';
import {
  buildGroupAdvancedPayload,
  buildGroupCreatePayload,
  GroupSettingsFields,
  groupFormSchema,
  type GroupFormValues,
} from './groupForm';

class GroupAdvancedError extends Error {
  readonly groupId: string;
  readonly cause: unknown;

  constructor(groupId: string, cause: unknown) {
    super('Grup dibuat, tetapi pengaturan lanjutan gagal disimpan');
    this.name = 'GroupAdvancedError';
    this.groupId = groupId;
    this.cause = cause;
  }
}

export function GroupCreatePage() {
  const navigate = useNavigate();
  const toast = useToast();
  const [partial, setPartial] = useState<{ groupId: string; error: unknown } | null>(null);
  const divisionsQuery = useQuery({
    queryKey: queryKeys.divisions(),
    queryFn: () => api.divisions.list(),
  });

  const form = useForm<GroupFormValues>({
    resolver: zodResolver(groupFormSchema),
    defaultValues: {
      division_id: '',
      name: '',
      description: '',
      start_at: '',
      end_at: '',
      duration_minutes: '',
      pass_threshold_percent: '',
      score_visibility: 'NEVER',
      latest_start_at: '',
      proctoring_level: 'STANDARD',
      violation_threshold: '',
      violation_action: 'FLAG_ONLY',
    },
  });

  const mutation = useMutation({
    mutationFn: async (values: GroupFormValues) => {
      const group = await api.groups.create(buildGroupCreatePayload(values));
      const advanced = buildGroupAdvancedPayload(values);
      if (!advanced) return group;
      try {
        return await api.groups.update(group.id, { version: group.version, ...advanced });
      } catch (error) {
        throw new GroupAdvancedError(group.id, error);
      }
    },
    onSuccess: (group) => {
      void queryClient.invalidateQueries({ queryKey: ['groups'] });
      toast.push({ tone: 'success', title: 'Grup dibuat', description: 'Status awal: Draf.' });
      navigate(`/groups/${group.id}`);
    },
    onError: (error) => {
      if (error instanceof GroupAdvancedError) {
        setPartial({ groupId: error.groupId, error: error.cause });
        void queryClient.invalidateQueries({ queryKey: ['groups'] });
        return;
      }
      applyServerFieldErrors(error, form.setError, [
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

  if (divisionsQuery.error) {
    return <ErrorState error={divisionsQuery.error} onRetry={() => void divisionsQuery.refetch()} />;
  }

  return (
    <div className="space-y-4">
      <PageHeader
        eyebrow="Grup baru"
        title="Buat grup asesmen"
        description="Grup dibuat berstatus Draf. Kandidat, soal, dan bagian diatur sebelum publish."
        actions={
          <Link to="/groups" className={buttonClasses('secondary')}>
            Batal
          </Link>
        }
      />

      {partial && (
        <Banner tone="warning" title="Grup sudah dibuat, pengaturan lanjutan gagal">
          Data dasar grup tersimpan. Perbaiki pengaturan lanjutan dari halaman grup; form ini
          dinonaktifkan agar tidak membuat grup duplikat.
          <div className="mt-2">
            <Link to={`/groups/${partial.groupId}`} className={buttonClasses('secondary', 'sm')}>
              Buka grup
            </Link>
          </div>
        </Banner>
      )}
      {partial?.error ? <ProblemAlert error={partial.error} /> : null}
      {mutation.error && !(mutation.error instanceof GroupAdvancedError) ? (
        <ProblemAlert error={mutation.error} />
      ) : null}

      <form
        onSubmit={form.handleSubmit((values) => {
          if (partial) return;
          mutation.mutate(values);
        })}
        noValidate
        className="space-y-4"
      >
        <SectionCard title="Pengaturan grup">
          <GroupSettingsFields form={form} divisions={divisionsQuery.data?.data ?? []} />
          <p className="mt-3 text-xs text-slate-500">
            Semua waktu diisi dalam zona WIB (UTC+7) dan dikirim ke backend sebagai UTC.
          </p>
        </SectionCard>

        <div className="flex flex-wrap items-center gap-2">
          <Button type="submit" loading={mutation.isPending} disabled={Boolean(partial)}>
            Buat grup
          </Button>
          <Link to="/groups" className={buttonClasses('secondary')}>
            Batal
          </Link>
        </div>
      </form>
    </div>
  );
}
