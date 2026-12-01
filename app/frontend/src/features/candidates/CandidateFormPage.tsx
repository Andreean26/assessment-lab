import { useEffect } from 'react';
import { Link, useNavigate, useParams } from 'react-router-dom';
import { useMutation, useQuery } from '@tanstack/react-query';
import { useForm } from 'react-hook-form';
import { zodResolver } from '@hookform/resolvers/zod';
import { z } from 'zod';
import { api } from '../../lib/api';
import { queryKeys, queryClient } from '../../lib/query';
import { ApiError, isApiError } from '../../lib/problem';
import { applyServerFieldErrors } from '../../lib/formErrors';
import { PageHeader, SectionCard } from '../../components/PageHeader';
import { Button, buttonClasses } from '../../components/Button';
import { Field, Input, Textarea } from '../../components/Form';
import { Banner, ErrorState, LoadingState } from '../../components/Feedback';
import { ProblemAlert } from '../../components/ProblemAlert';
import { useToast } from '../../components/Toast';
import { useCan } from '../../lib/permissions';

const schema = z.object({
  full_name: z.string().min(2, 'Nama minimal 2 karakter').max(150, 'Nama maksimal 150 karakter'),
  email: z
    .string()
    .min(3, 'Email wajib diisi')
    .max(254, 'Email maksimal 254 karakter')
    .regex(/^[^\s@]+@[^\s@]+\.[^\s@]+$/, 'Format email tidak valid'),
  phone: z
    .string()
    .regex(/^$|^\+[1-9][0-9]{6,14}$/, 'Gunakan format E.164, contoh +6281200000001'),
  notes: z.string().max(2000, 'Catatan maksimal 2000 karakter'),
});

type FormValues = z.infer<typeof schema>;

const EMPTY_VALUES: FormValues = { full_name: '', email: '', phone: '', notes: '' };

export function CandidateFormPage() {
  const { id } = useParams<{ id: string }>();
  const isEdit = Boolean(id);
  const navigate = useNavigate();
  const toast = useToast();
  const canWrite = useCan('candidates.write');

  const candidateQuery = useQuery({
    queryKey: queryKeys.candidate(id ?? ''),
    queryFn: () => api.candidates.get(id ?? ''),
    enabled: isEdit,
  });

  const form = useForm<FormValues>({
    resolver: zodResolver(schema),
    defaultValues: EMPTY_VALUES,
  });
  const { register, handleSubmit, reset, setError, formState } = form;
  const { errors, isSubmitting } = formState;

  useEffect(() => {
    const candidate = candidateQuery.data;
    if (!candidate) return;
    reset({
      full_name: candidate.full_name,
      email: candidate.email,
      phone: candidate.phone ?? '',
      notes: candidate.notes ?? '',
    });
  }, [candidateQuery.data, reset]);

  const createMutation = useMutation({
    mutationFn: (values: FormValues) =>
      api.candidates.create({
        full_name: values.full_name.trim(),
        email: values.email.trim(),
        phone: values.phone.trim() || null,
        notes: values.notes.trim() || null,
      }),
    onSuccess: (candidate) => {
      toast.push({ tone: 'success', title: 'Kandidat dibuat', description: 'Data kandidat tersimpan.' });
      void queryClient.invalidateQueries({ queryKey: ['candidates'] });
      navigate(`/candidates/${candidate.id}`);
    },
    onError: (error) => {
      applyServerFieldErrors(error, setError, ['full_name', 'email', 'phone', 'notes']);
    },
  });

  const updateMutation = useMutation({
    mutationFn: (values: FormValues) => {
      const candidate = candidateQuery.data;
      if (!candidate) throw new Error('Kandidat belum dimuat');
      return api.candidates.update(candidate.id, {
        version: candidate.version,
        full_name: values.full_name.trim(),
        email: values.email.trim(),
        phone: values.phone.trim() || null,
        notes: values.notes.trim() || null,
      });
    },
    onSuccess: (candidate) => {
      queryClient.setQueryData(queryKeys.candidate(candidate.id), candidate);
      void queryClient.invalidateQueries({ queryKey: ['candidate', candidate.id] });
      void queryClient.invalidateQueries({ queryKey: ['candidates'] });
      toast.push({ tone: 'success', title: 'Perubahan tersimpan' });
      navigate(`/candidates/${candidate.id}`);
    },
    onError: (error) => {
      applyServerFieldErrors(error, setError, ['full_name', 'email', 'phone', 'notes']);
    },
  });

  const mutationError = createMutation.error ?? updateMutation.error;
  const conflict = isApiError(mutationError) && mutationError.problem.code === 'CONCURRENCY_CONFLICT';
  const candidate = candidateQuery.data;

  const onSubmit = handleSubmit((values) => {
    if (!canWrite) return;
    if (isEdit) updateMutation.mutate(values);
    else createMutation.mutate(values);
  });

  if (isEdit && candidateQuery.isLoading) return <LoadingState label="Memuat kandidat…" />;
  if (isEdit && candidateQuery.error) {
    return <ErrorState error={candidateQuery.error} onRetry={() => void candidateQuery.refetch()} />;
  }

  if (isEdit && candidate?.anonymized_at) {
    return (
      <div className="space-y-4">
        <PageHeader title="Kandidat telah dianonimisasi" description="Data tidak dapat diubah lagi." />
        <Banner tone="warning" title="Hanya-baca">
          Kandidat ini sudah dianonimisasi permanen. Form edit dinonaktifkan; hanya data agregat
          yang dipertahankan.
        </Banner>
        <Link to={`/candidates/${candidate.id}`} className={buttonClasses('secondary')}>
          Kembali ke detail
        </Link>
      </div>
    );
  }

  return (
    <div className="space-y-4">
      <PageHeader
        eyebrow={isEdit ? 'Edit kandidat' : 'Kandidat baru'}
        title={isEdit ? candidate?.full_name ?? 'Edit kandidat' : 'Tambah kandidat'}
        description="Email dinormalisasi menjadi huruf kecil dan unik secara global. Nomor telepon memakai format internasional E.164."
        actions={
          <Link to={isEdit && id ? `/candidates/${id}` : '/candidates'} className={buttonClasses('secondary')}>
            Batal
          </Link>
        }
      />

      {conflict && (
        <Banner tone="warning" title="Data sudah berubah di tempat lain">
          Versi yang Anda buka sudah usang. Muat ulang data terbaru sebelum menyimpan lagi.
          <div className="mt-2">
            <Button size="sm" variant="secondary" onClick={() => void candidateQuery.refetch()}>
              Muat ulang data
            </Button>
          </div>
        </Banner>
      )}

      {mutationError && <ProblemAlert error={mutationError} />}

      <form onSubmit={onSubmit} noValidate className="space-y-4">
        <SectionCard title="Profil kandidat">
          <div className="grid gap-4 sm:grid-cols-2">
            <Field label="Nama lengkap" htmlFor="full_name" required error={errors.full_name?.message}>
              <Input id="full_name" invalid={!!errors.full_name} {...register('full_name')} autoComplete="name" />
            </Field>
            <Field
              label="Email"
              htmlFor="email"
              required
              error={errors.email?.message}
              hint="Gunakan email pribadi kandidat yang sama dengan akun Google portal."
            >
              <Input id="email" type="email" invalid={!!errors.email} {...register('email')} autoComplete="email" />
            </Field>
            <Field
              label="Telepon"
              htmlFor="phone"
              error={errors.phone?.message}
              hint="Opsional. Contoh: +6281200000001"
            >
              <Input id="phone" invalid={!!errors.phone} {...register('phone')} inputMode="tel" />
            </Field>
            <Field label="Catatan" htmlFor="notes" error={errors.notes?.message} className="sm:col-span-2">
              <Textarea id="notes" rows={4} invalid={!!errors.notes} {...register('notes')} />
            </Field>
          </div>
        </SectionCard>

        <div className="flex flex-wrap items-center gap-2">
          <Button type="submit" loading={isSubmitting || createMutation.isPending || updateMutation.isPending}>
            {isEdit ? 'Simpan perubahan' : 'Buat kandidat'}
          </Button>
          <Link to={isEdit && id ? `/candidates/${id}` : '/candidates'} className={buttonClasses('secondary')}>
            Batal
          </Link>
          {isEdit && candidate && (
            <span className="text-xs text-slate-500">Versi data: {candidate.version}</span>
          )}
        </div>
      </form>

      {mutationError instanceof ApiError && (
        <p className="text-xs text-slate-500">
          Data tidak tersimpan. Perbaiki isian bertanda merah lalu coba lagi.
        </p>
      )}
    </div>
  );
}
