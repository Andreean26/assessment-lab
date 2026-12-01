import { useState } from 'react';
import { useNavigate } from 'react-router-dom';
import { useMutation } from '@tanstack/react-query';
import { api } from '../../lib/api';
import { queryKeys, queryClient } from '../../lib/query';
import { canOperateGroup } from '../../lib/groupOps';
import { useCan } from '../../lib/permissions';
import { formatDateTime, formatDurationMinutes } from '../../lib/format';
import { Button } from '../../components/Button';
import { Modal } from '../../components/Modal';
import { ProblemAlert } from '../../components/ProblemAlert';
import { useToast } from '../../components/Toast';
import { isApiError } from '../../lib/problem';
import type { AssessmentGroup } from '../../types/api';

type LifecycleAction = 'publish' | 'unpublish' | 'close' | 'archive' | 'delete';

const ACTION_TITLES: Record<LifecycleAction, string> = {
  publish: 'Publikasikan grup?',
  unpublish: 'Kembalikan grup ke Draf?',
  close: 'Tutup grup lebih awal?',
  archive: 'Arsipkan grup?',
  delete: 'Hapus grup (soft delete)?',
};

export function GroupLifecycleActions({ group }: { group: AssessmentGroup }) {
  const navigate = useNavigate();
  const toast = useToast();
  const canPublish = useCan('groups.publish');
  const canWrite = useCan('groups.write');
  const [action, setAction] = useState<LifecycleAction | null>(null);
  const [reason, setReason] = useState('');

  const mutation = useMutation({
    mutationFn: async (next: LifecycleAction) => {
      switch (next) {
        case 'publish':
          return api.groups.publish(group.id, group.version);
        case 'unpublish':
          return api.groups.unpublish(group.id, group.version);
        case 'close':
          return api.groups.close(group.id, { version: group.version, reason: reason.trim() });
        case 'archive':
          return api.groups.archive(group.id, group.version);
        case 'delete':
          return api.groups.remove(group.id);
      }
    },
    onSuccess: (result, next) => {
      setAction(null);
      setReason('');
      if (next === 'delete') {
        void queryClient.invalidateQueries({ queryKey: ['groups'] });
        toast.push({ tone: 'success', title: 'Grup dihapus (soft delete)' });
        navigate('/groups');
        return;
      }
      if (result && 'id' in result) {
        queryClient.setQueryData(queryKeys.group(group.id), result);
      }
      void queryClient.invalidateQueries({ queryKey: ['group', group.id] });
      void queryClient.invalidateQueries({ queryKey: ['groups'] });
      toast.push({
        tone: 'success',
        title:
          next === 'publish'
            ? 'Grup dipublikasikan'
            : next === 'unpublish'
              ? 'Grup kembali ke Draf'
              : next === 'close'
                ? 'Grup ditutup lebih awal'
                : 'Grup diarsipkan',
      });
    },
  });

  const publishFailed =
    isApiError(mutation.error) && mutation.error.problem.code === 'GROUP_PUBLISH_PRECONDITION_FAILED';
  const failedProblem = isApiError(mutation.error) ? mutation.error.problem : null;

  const open = (next: LifecycleAction) => {
    mutation.reset();
    setReason('');
    setAction(next);
  };

  const closeReasonValid = reason.trim().length >= 5 && reason.trim().length <= 500;

  return (
    <>
      <div className="flex flex-wrap gap-2">
        {canPublish && canOperateGroup(group, 'publish') && (
          <Button onClick={() => open('publish')}>Publikasikan</Button>
        )}
        {canPublish && canOperateGroup(group, 'unpublish') && (
          <Button variant="secondary" onClick={() => open('unpublish')}>
            Kembali ke Draf
          </Button>
        )}
        {canPublish && canOperateGroup(group, 'close') && (
          <Button variant="danger" onClick={() => open('close')}>
            Tutup Lebih Awal
          </Button>
        )}
        {canPublish && canOperateGroup(group, 'archive') && (
          <Button variant="secondary" onClick={() => open('archive')}>
            Arsipkan
          </Button>
        )}
        {canWrite && canOperateGroup(group, 'delete') && (
          <Button variant="ghost" className="text-red-600 hover:bg-red-50" onClick={() => open('delete')}>
            Hapus Grup
          </Button>
        )}
      </div>

      <Modal
        open={action !== null}
        onClose={() => (mutation.isPending ? undefined : setAction(null))}
        title={action ? ACTION_TITLES[action] : ''}
        description={`${group.name} · versi ${group.version} · status ${group.status}`}
        dismissable={!mutation.isPending}
        size="lg"
        footer={
          <>
            <Button variant="secondary" disabled={mutation.isPending} onClick={() => setAction(null)}>
              Batal
            </Button>
            <Button
              variant={action === 'close' || action === 'delete' ? 'danger' : 'primary'}
              loading={mutation.isPending}
              disabled={action === 'close' && !closeReasonValid}
              onClick={() => action && mutation.mutate(action)}
            >
              {action === 'publish'
                ? 'Publikasikan sekarang'
                : action === 'unpublish'
                  ? 'Kembalikan ke Draf'
                  : action === 'close'
                    ? 'Tutup grup'
                    : action === 'archive'
                      ? 'Arsipkan'
                      : 'Hapus grup'}
            </Button>
          </>
        }
      >
        <div className="space-y-4 text-sm text-slate-700">
          {action === 'publish' && (
            <>
              <p>
                Publish membekukan snapshot setiap soal, opsi, kunci jawaban, dan test case. Setelah
                itu perubahan bank soal tidak lagi memengaruhi grup ini.
              </p>
              <dl className="grid grid-cols-2 gap-2 rounded-lg bg-slate-50 px-3 py-2 text-xs">
                <div>
                  <dt className="text-slate-500">Kandidat</dt>
                  <dd className="font-semibold">{group.candidates_count}</dd>
                </div>
                <div>
                  <dt className="text-slate-500">Soal</dt>
                  <dd className="font-semibold">{group.questions_count}</dd>
                </div>
                <div>
                  <dt className="text-slate-500">Total poin</dt>
                  <dd className="font-semibold">{group.total_points}</dd>
                </div>
                <div>
                  <dt className="text-slate-500">Durasi</dt>
                  <dd className="font-semibold">{formatDurationMinutes(group.duration_minutes)}</dd>
                </div>
                <div className="col-span-2">
                  <dt className="text-slate-500">Jendela ujian</dt>
                  <dd className="font-semibold">
                    {formatDateTime(group.start_at)} – {formatDateTime(group.end_at)}
                  </dd>
                </div>
              </dl>
              <p className="text-xs text-amber-800">
                Prasyarat: minimal 1 kandidat aktif, minimal 1 soal aktif, divisi aktif, setiap soal
                berada di tepat satu bagian, dan setiap bagian memiliki minimal 1 soal.
              </p>
            </>
          )}

          {action === 'unpublish' && (
            <p>
              Grup kembali ke Draf dan snapshot dihapus. Unpublish hanya diizinkan selama fase Akan
              Datang, sebelum ujian dimulai.
            </p>
          )}

          {action === 'close' && (
            <>
              <p>
                Grup ditutup lebih awal dengan mengisi <span className="font-mono">end_at</span> ke
                waktu sekarang. Attempt yang sedang berjalan akan berakhir. Alasan wajib diisi.
              </p>
              <div className="space-y-1.5">
                <label htmlFor="close-reason" className="text-sm font-medium text-slate-700">
                  Alasan penutupan <span className="text-red-600">*</span>
                </label>
                <textarea
                  id="close-reason"
                  className="w-full rounded-lg border border-slate-300 px-3 py-2 text-sm"
                  rows={3}
                  minLength={5}
                  maxLength={500}
                  value={reason}
                  onChange={(event) => setReason(event.target.value)}
                  placeholder="Contoh: soal bocor di grup chat kandidat"
                />
                <p className="text-xs text-slate-500">
                  5–500 karakter. Alasan disimpan pada grup dan audit log.
                </p>
              </div>
            </>
          )}

          {action === 'archive' && (
            <p>
              Grup diarsipkan dan tidak dapat diubah lagi kecuali pengaturan hasil. Arsip hanya
              diizinkan saat fase Akan Datang atau Selesai.
            </p>
          )}

          {action === 'delete' && (
            <div className="space-y-2">
              <p>
                Soft delete hanya untuk grup berstatus Draf. Grup dihapus dari daftar, tetapi baris
                dan jejak auditnya tetap tersimpan.
              </p>
              {group.candidates_count > 0 || group.questions_count > 0 ? (
                <p className="rounded-lg bg-amber-50 px-3 py-2 text-xs text-amber-900">
                  Grup masih memiliki {group.candidates_count} kandidat dan {group.questions_count}{' '}
                  soal. Hapus hanya dapat dilakukan setelah grup bersih bila diwajibkan backend.
                </p>
              ) : null}
            </div>
          )}

          {mutation.error && <ProblemAlert error={mutation.error} />}

          {publishFailed && failedProblem && (
            <div className="rounded-lg border border-amber-200 bg-amber-50 px-3 py-2 text-xs text-amber-900">
              <p className="font-semibold">Checklist prasyarat publish</p>
              <ul className="mt-1 list-inside list-disc space-y-0.5">
                {(failedProblem.errors ?? []).map((item) => (
                  <li key={`${item.field}-${item.code}`}>
                    <span className="font-mono">{item.field}</span>: {item.message}
                  </li>
                ))}
                {(!failedProblem.errors || failedProblem.errors.length === 0) && (
                  <li>{failedProblem.detail ?? 'Prasyarat belum terpenuhi.'}</li>
                )}
              </ul>
              {failedProblem.offending_ids && failedProblem.offending_ids.length > 0 && (
                <p className="mt-1 break-all font-mono">{failedProblem.offending_ids.join(', ')}</p>
              )}
            </div>
          )}
        </div>
      </Modal>
    </>
  );
}
