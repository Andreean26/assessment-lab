import { z } from 'zod';
import type { UseFormReturn } from 'react-hook-form';
import type { AssessmentGroup, Division, ProctoringLevel, ScoreVisibility, ViolationAction } from '../../types/api';
import { Field, Input, Select, Textarea } from '../../components/Form';
import { isoToWibInput, wibInputToIso } from '../../lib/format';

export interface GroupFormValues {
  division_id: string;
  name: string;
  description: string;
  start_at: string;
  end_at: string;
  duration_minutes: string;
  pass_threshold_percent: string;
  score_visibility: ScoreVisibility;
  latest_start_at: string;
  proctoring_level: ProctoringLevel;
  violation_threshold: string;
  violation_action: ViolationAction;
}

export const groupFormSchema = z
  .object({
    division_id: z.string().min(1, 'Pilih divisi'),
    name: z
      .string()
      .refine((value) => value.trim().length >= 3, 'Nama minimal 3 karakter')
      .refine((value) => value.length <= 150, 'Nama maksimal 150 karakter'),
    description: z.string().max(2000, 'Deskripsi maksimal 2000 karakter'),
    start_at: z.string().min(1, 'Waktu mulai wajib diisi'),
    end_at: z.string().min(1, 'Waktu selesai wajib diisi'),
    duration_minutes: z.string(),
    pass_threshold_percent: z.string(),
    score_visibility: z.enum(['NEVER', 'AFTER_SUBMIT', 'AFTER_GRADED']),
    latest_start_at: z.string(),
    proctoring_level: z.enum(['BASIC', 'STANDARD', 'STRICT']),
    violation_threshold: z.string(),
    violation_action: z.enum(['FLAG_ONLY', 'AUTO_SUBMIT']),
  })
  .superRefine((values, ctx) => {
    const start = values.start_at ? new Date(`${values.start_at}:00+07:00`) : null;
    const end = values.end_at ? new Date(`${values.end_at}:00+07:00`) : null;
    if (start && end && end.getTime() <= start.getTime()) {
      ctx.addIssue({ code: 'custom', path: ['end_at'], message: 'Waktu selesai harus setelah waktu mulai.' });
    }
    if (values.latest_start_at) {
      const latest = new Date(`${values.latest_start_at}:00+07:00`);
      if (start && latest.getTime() <= start.getTime()) {
        ctx.addIssue({
          code: 'custom',
          path: ['latest_start_at'],
          message: 'Batas mulai terakhir harus setelah waktu mulai.',
        });
      }
      if (end && latest.getTime() >= end.getTime()) {
        ctx.addIssue({
          code: 'custom',
          path: ['latest_start_at'],
          message: 'Batas mulai terakhir harus sebelum waktu selesai.',
        });
      }
    }
    if (values.duration_minutes) {
      const duration = Number(values.duration_minutes);
      if (!Number.isInteger(duration) || duration < 5 || duration > 600) {
        ctx.addIssue({
          code: 'custom',
          path: ['duration_minutes'],
          message: 'Durasi 5–600 menit, atau kosongkan untuk memakai waktu sampai selesai.',
        });
      }
    }
    if (values.pass_threshold_percent) {
      const threshold = Number(values.pass_threshold_percent);
      if (!Number.isInteger(threshold) || threshold < 1 || threshold > 100) {
        ctx.addIssue({ code: 'custom', path: ['pass_threshold_percent'], message: 'Ambang lulus 1–100.' });
      }
    }
    if (values.violation_threshold) {
      const threshold = Number(values.violation_threshold);
      if (!Number.isInteger(threshold) || threshold < 1 || threshold > 50) {
        ctx.addIssue({ code: 'custom', path: ['violation_threshold'], message: 'Ambang pelanggaran 1–50.' });
      }
    }
    if (values.violation_action === 'AUTO_SUBMIT' && !values.violation_threshold) {
      ctx.addIssue({
        code: 'custom',
        path: ['violation_threshold'],
        message: 'Aksi kumpulkan otomatis memerlukan ambang pelanggaran.',
      });
    }
  });

export function groupToForm(group: AssessmentGroup): GroupFormValues {
  return {
    division_id: group.division_id,
    name: group.name,
    description: group.description ?? '',
    start_at: isoToWibInput(group.start_at),
    end_at: isoToWibInput(group.end_at),
    duration_minutes: group.duration_minutes == null ? '' : String(group.duration_minutes),
    pass_threshold_percent:
      group.pass_threshold_percent == null ? '' : String(group.pass_threshold_percent),
    score_visibility: group.score_visibility,
    latest_start_at: isoToWibInput(group.latest_start_at),
    proctoring_level: group.proctoring_level,
    violation_threshold: group.violation_threshold == null ? '' : String(group.violation_threshold),
    violation_action: group.violation_action,
  };
}

export function buildGroupPayload(values: GroupFormValues): Record<string, unknown> {
  return {
    division_id: values.division_id,
    name: values.name.trim(),
    description: values.description.trim(),
    start_at: wibInputToIso(values.start_at),
    end_at: wibInputToIso(values.end_at),
    duration_minutes: values.duration_minutes ? Number(values.duration_minutes) : null,
    pass_threshold_percent: values.pass_threshold_percent ? Number(values.pass_threshold_percent) : null,
    score_visibility: values.score_visibility,
    latest_start_at: wibInputToIso(values.latest_start_at),
    proctoring_level: values.proctoring_level,
    violation_threshold: values.violation_threshold ? Number(values.violation_threshold) : null,
    violation_action: values.violation_action,
  };
}

export interface GroupCreatePayload {
  division_id: string;
  name: string;
  description: string | null;
  start_at: string;
  end_at: string;
}

/** Only these five fields are accepted by POST /groups; the rest use PATCH. */
export function buildGroupCreatePayload(values: GroupFormValues): GroupCreatePayload {
  return {
    division_id: values.division_id,
    name: values.name.trim(),
    description: values.description.trim() || null,
    start_at: wibInputToIso(values.start_at) ?? '',
    end_at: wibInputToIso(values.end_at) ?? '',
  };
}

/** Advanced fields accepted by PATCH /groups on a DRAFT group. */
export function buildGroupAdvancedPayload(values: GroupFormValues): Record<string, unknown> | null {
  const body: Record<string, unknown> = {};
  if (values.duration_minutes) body.duration_minutes = Number(values.duration_minutes);
  if (values.pass_threshold_percent) {
    body.pass_threshold_percent = Number(values.pass_threshold_percent);
  }
  if (values.score_visibility !== 'NEVER') body.score_visibility = values.score_visibility;
  if (values.latest_start_at) body.latest_start_at = wibInputToIso(values.latest_start_at);
  if (values.proctoring_level !== 'STANDARD') body.proctoring_level = values.proctoring_level;
  if (values.violation_threshold) body.violation_threshold = Number(values.violation_threshold);
  if (values.violation_action !== 'FLAG_ONLY') body.violation_action = values.violation_action;
  return Object.keys(body).length > 0 ? body : null;
}

export function GroupSettingsFields({
  form,
  divisions,
  disabled = {},
}: {
  form: UseFormReturn<GroupFormValues>;
  divisions: Division[];
  disabled?: Partial<Record<keyof GroupFormValues, boolean>>;
}) {
  const {
    register,
    watch,
    formState: { errors },
  } = form;
  const violationAction = watch('violation_action');

  return (
    <div className="grid gap-4 sm:grid-cols-2">
      <Field label="Divisi" htmlFor="division_id" required error={errors.division_id?.message}>
        <Select
          id="division_id"
          invalid={!!errors.division_id}
          disabled={disabled.division_id}
          {...register('division_id')}
        >
          <option value="">Pilih divisi…</option>
          {divisions.map((division) => (
            <option key={division.id} value={division.id} disabled={division.status !== 'ACTIVE'}>
              {division.code} — {division.name}
              {division.status === 'INACTIVE' ? ' (nonaktif)' : ''}
            </option>
          ))}
        </Select>
      </Field>

      <Field label="Nama grup" htmlFor="name" required error={errors.name?.message}>
        <Input id="name" invalid={!!errors.name} disabled={disabled.name} {...register('name')} />
      </Field>

      <Field
        label="Deskripsi"
        htmlFor="description"
        error={errors.description?.message}
        className="sm:col-span-2"
      >
        <Textarea id="description" rows={3} disabled={disabled.description} {...register('description')} />
      </Field>

      <Field label="Mulai" htmlFor="start_at" required error={errors.start_at?.message} hint="Waktu WIB">
        <Input
          id="start_at"
          type="datetime-local"
          invalid={!!errors.start_at}
          disabled={disabled.start_at}
          {...register('start_at')}
        />
      </Field>
      <Field label="Selesai" htmlFor="end_at" required error={errors.end_at?.message} hint="Waktu WIB">
        <Input
          id="end_at"
          type="datetime-local"
          invalid={!!errors.end_at}
          disabled={disabled.end_at}
          {...register('end_at')}
        />
      </Field>

      <Field
        label="Durasi attempt (menit)"
        htmlFor="duration_minutes"
        error={errors.duration_minutes?.message}
        hint="5–600 menit. Kosongkan untuk memakai sisa waktu sampai selesai."
      >
        <Input
          id="duration_minutes"
          type="number"
          min={5}
          max={600}
          invalid={!!errors.duration_minutes}
          disabled={disabled.duration_minutes}
          {...register('duration_minutes')}
        />
      </Field>
      <Field
        label="Batas mulai terakhir (opsional)"
        htmlFor="latest_start_at"
        error={errors.latest_start_at?.message}
        hint="Batas mulai bagian pertama, di dalam jendela ujian."
      >
        <Input
          id="latest_start_at"
          type="datetime-local"
          invalid={!!errors.latest_start_at}
          disabled={disabled.latest_start_at}
          {...register('latest_start_at')}
        />
      </Field>

      <Field
        label="Ambang lulus (%)"
        htmlFor="pass_threshold_percent"
        error={errors.pass_threshold_percent?.message}
        hint="Kosongkan bila tidak ada status lulus/tidak lulus."
      >
        <Input
          id="pass_threshold_percent"
          type="number"
          min={1}
          max={100}
          disabled={disabled.pass_threshold_percent}
          {...register('pass_threshold_percent')}
        />
      </Field>
      <Field
        label="Visibilitas skor"
        htmlFor="score_visibility"
        error={errors.score_visibility?.message}
      >
        <Select id="score_visibility" disabled={disabled.score_visibility} {...register('score_visibility')}>
          <option value="NEVER">Tidak pernah ditampilkan</option>
          <option value="AFTER_SUBMIT">Setelah submit (sementara)</option>
          <option value="AFTER_GRADED">Setelah dinilai</option>
        </Select>
      </Field>

      <Field label="Tingkat proctoring" htmlFor="proctoring_level" error={errors.proctoring_level?.message}>
        <Select id="proctoring_level" disabled={disabled.proctoring_level} {...register('proctoring_level')}>
          <option value="BASIC">Basic — hanya sinyal</option>
          <option value="STANDARD">Standard — layar penuh & clipboard dikunci</option>
          <option value="STRICT">Strict — satu sesi aktif</option>
        </Select>
      </Field>
      <Field
        label="Aksi pelanggaran"
        htmlFor="violation_action"
        error={errors.violation_action?.message}
      >
        <Select id="violation_action" disabled={disabled.violation_action} {...register('violation_action')}>
          <option value="FLAG_ONLY">Tandai saja</option>
          <option value="AUTO_SUBMIT">Kumpulkan otomatis</option>
        </Select>
      </Field>
      <Field
        label="Ambang pelanggaran"
        htmlFor="violation_threshold"
        error={errors.violation_threshold?.message}
        hint={
          violationAction === 'AUTO_SUBMIT'
            ? 'Wajib diisi untuk aksi kumpulkan otomatis.'
            : 'Opsional; jumlah sinyal unik sebelum aksi dijalankan.'
        }
      >
        <Input
          id="violation_threshold"
          type="number"
          min={1}
          max={50}
          invalid={!!errors.violation_threshold}
          disabled={disabled.violation_threshold}
          {...register('violation_threshold')}
        />
      </Field>
    </div>
  );
}
