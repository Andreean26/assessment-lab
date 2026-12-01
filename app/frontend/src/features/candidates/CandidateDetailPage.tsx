import { useState } from 'react';
import { Link, useParams } from 'react-router-dom';
import { useMutation, useQuery } from '@tanstack/react-query';
import { api } from '../../lib/api';
import { queryKeys, queryClient } from '../../lib/query';
import { formatDate, formatDateTime } from '../../lib/format';
import { useCan } from '../../lib/permissions';
import { PageHeader, DetailRow, SectionCard } from '../../components/PageHeader';
import { Badge, Banner, ErrorState, LoadingState, MaskedPiiBadge, StatusBadge } from '../../components/Feedback';
import { Modal } from '../../components/Modal';
import { ProblemAlert } from '../../components/ProblemAlert';
import { Button, buttonClasses } from '../../components/Button';
import { Checkbox, Field, Input } from '../../components/Form';
import { Table, TableWrap, Td, Th } from '../../components/Table';
import { useToast } from '../../components/Toast';

export function CandidateDetailPage() {
  const { id = '' } = useParams<{ id: string }>();
  const toast = useToast();
  const canWrite = useCan('candidates.write');
  const canAnonymize = useCan('candidates.anonymize');

  const [confirmAction, setConfirmAction] = useState<'deactivate' | 'activate' | null>(null);
  const [anonymizeOpen, setAnonymizeOpen] = useState(false);
  const [anonymizeStep, setAnonymizeStep] = useState<1 | 2>(1);
  const [anonymizeText, setAnonymizeText] = useState('');
  const [anonymizeChecked, setAnonymizeChecked] = useState(false);

  const query = useQuery({
    queryKey: queryKeys.candidate(id),
    queryFn: () => api.candidates.get(id),
    enabled: Boolean(id),
  });

  const refresh = () => {
    void query.refetch();
    void queryClient.invalidateQueries({ queryKey: ['candidates'] });
  };

  const statusMutation = useMutation({
    mutationFn: (action: 'deactivate' | 'activate') =>
      action === 'deactivate' ? api.candidates.deactivate(id) : api.candidates.activate(id),
    onSuccess: (candidate) => {
      setConfirmAction(null);
      toast.push({
        tone: 'success',
        title: candidate.status === 'ACTIVE' ? 'Kandidat diaktifkan' : 'Kandidat dinonaktifkan',
      });
      refresh();
    },
  });

  const anonymizeMutation = useMutation({
    mutationFn: () => api.candidates.anonymize(id),
    onSuccess: () => {
      setAnonymizeOpen(false);
      setAnonymizeStep(1);
      setAnonymizeText('');
      setAnonymizeChecked(false);
      toast.push({ tone: 'success', title: 'Kandidat dianonimisasi', description: 'PII telah dihapus permanen.' });
      refresh();
    },
  });

  if (query.isLoading) return <LoadingState label="Memuat detail kandidat…" />;
  if (query.error) return <ErrorState error={query.error} onRetry={() => void query.refetch()} />;
  const candidate = query.data;
  if (!candidate) return null;

  const isAnonymized = Boolean(candidate.anonymized_at);
  const actionError = statusMutation.error ?? anonymizeMutation.error;

  return (
    <div className="space-y-4">
      <PageHeader
        eyebrow="Detail kandidat"
        title={
          <span className="flex flex-wrap items-center gap-2">
            {candidate.full_name}
            <StatusBadge kind="entity" value={candidate.status} />
            {candidate.pii_masked && <MaskedPiiBadge />}
            {isAnonymized && <Badge tone="neutral">Anonim</Badge>}
          </span>
        }
        description={`ID ${candidate.id}`}
        actions={
          <>
            <Link to="/candidates" className={buttonClasses('secondary')}>
              Kembali
            </Link>
            {canWrite && !isAnonymized && (
              <Link to={`/candidates/${candidate.id}/edit`} className={buttonClasses('primary')}>
                Edit
              </Link>
            )}
            {canWrite && !isAnonymized && (
              <Button
                variant={candidate.status === 'ACTIVE' ? 'danger' : 'success'}
                onClick={() => setConfirmAction(candidate.status === 'ACTIVE' ? 'deactivate' : 'activate')}
              >
                {candidate.status === 'ACTIVE' ? 'Nonaktifkan' : 'Aktifkan'}
              </Button>
            )}
            {canAnonymize && !isAnonymized && (
              <Button variant="danger" onClick={() => setAnonymizeOpen(true)}>
                Anonimisasi
              </Button>
            )}
          </>
        }
      />

      {candidate.pii_masked && (
        <Banner tone="warning" title="Sebagian data disamarkan">
          Email dan telepon ditampilkan dalam bentuk masking karena role Anda tidak memegang
          permission <span className="font-mono">candidates.read_pii</span>.
        </Banner>
      )}

      {isAnonymized && (
        <Banner tone="warning" title="Kandidat sudah dianonimisasi">
          Seluruh data identitas telah dihapus permanen sesuai UU PDP. Form edit, aktivasi, dan
          anonymize ulang tidak tersedia. Skor agregat tetap dipertahankan.
        </Banner>
      )}

      {actionError && <ProblemAlert error={actionError} />}

      <div className="grid gap-4 lg:grid-cols-3">
        <SectionCard title="Profil" className="lg:col-span-2">
          <div className="grid gap-x-8 sm:grid-cols-2">
            <dl className="divide-y divide-slate-100">
              <DetailRow label="Nama lengkap">{candidate.full_name}</DetailRow>
              <DetailRow label="Email">{candidate.email}</DetailRow>
              <DetailRow label="Telepon">{candidate.phone ?? '—'}</DetailRow>
              <DetailRow label="Status">
                <StatusBadge kind="entity" value={candidate.status} />
              </DetailRow>
            </dl>
            <dl className="divide-y divide-slate-100">
              <DetailRow label="Versi">{candidate.version}</DetailRow>
              <DetailRow label="Dibuat">{formatDateTime(candidate.created_at)}</DetailRow>
              <DetailRow label="Diperbarui">{formatDateTime(candidate.updated_at)}</DetailRow>
              <DetailRow label="Anonimisasi">{formatDateTime(candidate.anonymized_at)}</DetailRow>
            </dl>
          </div>
          <div className="mt-3 border-t border-slate-100 pt-3">
            <p className="text-xs font-medium uppercase tracking-wide text-slate-500">Catatan</p>
            <p className="mt-1 whitespace-pre-wrap text-sm text-slate-700">
              {candidate.notes || <span className="text-slate-400">Tidak ada catatan.</span>}
            </p>
          </div>
        </SectionCard>

        <SectionCard title="Ringkasan grup" description="Keanggotaan assessment group.">
          <dl className="divide-y divide-slate-100">
            <DetailRow label="Grup diikuti">{candidate.groups.length}</DetailRow>
            <DetailRow label="Grup berjalan">
              {candidate.groups.filter((group) => group.phase === 'ONGOING').length}
            </DetailRow>
            <DetailRow label="Grup selesai">
              {candidate.groups.filter((group) => group.phase === 'ENDED').length}
            </DetailRow>
          </dl>
        </SectionCard>
      </div>

      <SectionCard title="Keanggotaan grup asesmen" description="Keanggotaan tidak dihapus saat kandidat dinonaktifkan.">
        {candidate.groups.length === 0 ? (
          <p className="py-4 text-sm text-slate-500">Kandidat belum terdaftar pada grup asesmen mana pun.</p>
        ) : (
          <TableWrap>
            <Table>
              <thead className="bg-slate-50">
                <tr>
                  <Th>Grup</Th>
                  <Th>Divisi</Th>
                  <Th>Status</Th>
                  <Th>Fase</Th>
                  <Th>Jadwal</Th>
                  <Th>Ditambahkan</Th>
                </tr>
              </thead>
              <tbody className="divide-y divide-slate-100">
                {candidate.groups.map((group) => (
                  <tr key={group.group_id} className="hover:bg-slate-50/70">
                    <Td>
                      <Link to={`/groups/${group.group_id}`} className="font-medium text-indigo-700 hover:underline">
                        {group.group_name}
                      </Link>
                    </Td>
                    <Td>
                      <span className="font-mono text-xs text-slate-500">{group.division_code}</span>
                      <span className="block text-xs text-slate-500">{group.division_name}</span>
                    </Td>
                    <Td>
                      <StatusBadge kind="group" value={group.status} />
                    </Td>
                    <Td>{group.phase ? <StatusBadge kind="phase" value={group.phase} /> : '—'}</Td>
                    <Td className="whitespace-nowrap text-xs text-slate-500">
                      {formatDate(group.start_at)} – {formatDate(group.end_at)}
                    </Td>
                    <Td className="whitespace-nowrap text-xs text-slate-500">{formatDateTime(group.added_at)}</Td>
                  </tr>
                ))}
              </tbody>
            </Table>
          </TableWrap>
        )}
      </SectionCard>

      <Modal
        open={confirmAction !== null}
        onClose={() => (statusMutation.isPending ? undefined : setConfirmAction(null))}
        title={confirmAction === 'deactivate' ? 'Nonaktifkan kandidat?' : 'Aktifkan kembali kandidat?'}
        description={
          confirmAction === 'deactivate'
            ? 'Kandidat tidak dapat ditambahkan ke grup baru. Keanggotaan grup yang sudah ada tetap dipertahankan sesuai BR-08.'
            : 'Kandidat akan dapat ditambahkan ke grup asesmen kembali.'
        }
        dismissable={!statusMutation.isPending}
        footer={
          <>
            <Button variant="secondary" disabled={statusMutation.isPending} onClick={() => setConfirmAction(null)}>
              Batal
            </Button>
            <Button
              variant={confirmAction === 'deactivate' ? 'danger' : 'success'}
              loading={statusMutation.isPending}
              onClick={() => confirmAction && statusMutation.mutate(confirmAction)}
            >
              {confirmAction === 'deactivate' ? 'Nonaktifkan' : 'Aktifkan'}
            </Button>
          </>
        }
      >
        {statusMutation.error && <ProblemAlert error={statusMutation.error} compact />}
      </Modal>

      <Modal
        open={anonymizeOpen}
        onClose={() => {
          if (anonymizeMutation.isPending) return;
          setAnonymizeOpen(false);
          setAnonymizeStep(1);
          setAnonymizeText('');
          setAnonymizeChecked(false);
        }}
        title="Anonimisasi permanen kandidat"
        description={
          anonymizeStep === 1
            ? 'Langkah 1 dari 2 — tinjau dampak tindakan.'
            : 'Langkah 2 dari 2 — konfirmasi akhir.'
        }
        dismissable={!anonymizeMutation.isPending}
        size="lg"
        footer={
          <>
            <Button
              variant="secondary"
              disabled={anonymizeMutation.isPending}
              onClick={() => {
                setAnonymizeOpen(false);
                setAnonymizeStep(1);
                setAnonymizeText('');
                setAnonymizeChecked(false);
              }}
            >
              Batal
            </Button>
            {anonymizeStep === 1 ? (
              <Button variant="danger" onClick={() => setAnonymizeStep(2)}>
                Saya mengerti, lanjutkan
              </Button>
            ) : (
              <Button
                variant="danger"
                loading={anonymizeMutation.isPending}
                disabled={!anonymizeChecked || anonymizeText !== 'ANONIMISASI'}
                onClick={() => anonymizeMutation.mutate()}
              >
                Anonimisasi sekarang
              </Button>
            )}
          </>
        }
      >
        {anonymizeStep === 1 ? (
          <div className="space-y-3 text-sm leading-relaxed text-slate-700">
            <p>Tindakan ini tidak dapat dibatalkan dan menghapus:</p>
            <ul className="list-inside list-disc space-y-1 text-slate-600">
              <li>Nama, email, nomor telepon, dan catatan kandidat.</li>
              <li>Binding akun Google portal (`google_sub`) dan akses portal kandidat.</li>
              <li>Isi jawaban essay, kode sumber, serta detail sinyal proctoring.</li>
              <li>Persetujuan aturan ujian beserta alamat dan browser saat menyetujui.</li>
            </ul>
            <p className="rounded-lg bg-amber-50 px-3 py-2 text-xs text-amber-900">
              Skor numerik dan relasi grup tetap disimpan untuk integritas data HRIS. Setelah
              dianonimisasi, kandidat tidak dapat diedit atau diaktifkan kembali (BR-15).
            </p>
            {anonymizeMutation.error && <ProblemAlert error={anonymizeMutation.error} />}
          </div>
        ) : (
          <div className="space-y-4 text-sm text-slate-700">
            <Checkbox
              id="anonymize-confirm"
              checked={anonymizeChecked}
              onChange={(event) => setAnonymizeChecked(event.target.checked)}
              label="Saya memahami tindakan ini permanen dan tidak dapat dibatalkan."
            />
            <Field
              label="Ketik ANONIMISASI untuk mengonfirmasi"
              htmlFor="anonymize-text"
              hint={`Kandidat: ${candidate.full_name} · ${candidate.email}`}
            >
              <Input
                id="anonymize-text"
                value={anonymizeText}
                onChange={(event) => setAnonymizeText(event.target.value)}
                placeholder="ANONIMISASI"
                autoComplete="off"
              />
            </Field>
            {anonymizeMutation.error && <ProblemAlert error={anonymizeMutation.error} />}
          </div>
        )}
      </Modal>
    </div>
  );
}
