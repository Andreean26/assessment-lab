import { useState } from 'react';
import { useMutation, useQuery } from '@tanstack/react-query';
import { api } from '../../lib/api';
import { queryKeys, queryClient } from '../../lib/query';
import { canOperateGroup } from '../../lib/groupOps';
import { formatDateTime } from '../../lib/format';
import { useCan } from '../../lib/permissions';
import { useDebouncedValue } from '../../lib/useDebouncedValue';
import { SectionCard } from '../../components/PageHeader';
import { Button } from '../../components/Button';
import { Field, Input } from '../../components/Form';
import { EmptyState, ErrorState, LoadingState, MaskedPiiBadge, StatusBadge } from '../../components/Feedback';
import { Modal } from '../../components/Modal';
import { ProblemAlert } from '../../components/ProblemAlert';
import { Table, TableRow, TableWrap, Td, Th } from '../../components/Table';
import { useToast } from '../../components/Toast';
import { isApiError } from '../../lib/problem';
import type { AssessmentGroup, Candidate } from '../../types/api';

export function GroupCandidatesTab({ group }: { group: AssessmentGroup }) {
  const toast = useToast();
  const canWrite = useCan('groups.write');
  const canAdd = canWrite && canOperateGroup(group, 'addCandidate');
  const canRemove = canWrite && canOperateGroup(group, 'removeCandidate');

  const [memberSearch, setMemberSearch] = useState('');
  const debouncedMemberSearch = useDebouncedValue(memberSearch, 300);
  const [addOpen, setAddOpen] = useState(false);
  const [candidateSearch, setCandidateSearch] = useState('');
  const debouncedCandidateSearch = useDebouncedValue(candidateSearch, 300);
  const [selected, setSelected] = useState<Map<string, Candidate>>(new Map());
  const [removeTarget, setRemoveTarget] = useState<{ id: string; name: string } | null>(null);

  const membersQuery = useQuery({
    queryKey: queryKeys.groupCandidates(group.id, debouncedMemberSearch),
    queryFn: () =>
      api.groups.candidates(group.id, {
        q: debouncedMemberSearch.trim().length >= 2 ? debouncedMemberSearch.trim() : undefined,
      }),
  });

  const memberIds = new Set(membersQuery.data?.data.map((member) => member.candidate_id) ?? []);

  const searchQuery = useQuery({
    queryKey: queryKeys.candidates({ scope: 'group-add', group: group.id, q: debouncedCandidateSearch }),
    queryFn: () =>
      api.candidates.list({
        page: 1,
        page_size: 50,
        status: 'ACTIVE',
        q: debouncedCandidateSearch.trim().length >= 2 ? debouncedCandidateSearch.trim() : undefined,
      }),
    enabled: addOpen,
  });

  const addMutation = useMutation({
    mutationFn: () => api.groups.addCandidates(group.id, Array.from(selected.keys())),
    onSuccess: (result) => {
      toast.push({
        tone: 'success',
        title: `${result.added_ids.length} kandidat ditambahkan`,
        description:
          result.already_member_ids.length > 0
            ? `${result.already_member_ids.length} kandidat sudah menjadi anggota.`
            : undefined,
      });
      setSelected(new Map());
      setAddOpen(false);
      void queryClient.invalidateQueries({ queryKey: ['group', group.id] });
      void queryClient.invalidateQueries({ queryKey: ['groups'] });
    },
  });

  const removeMutation = useMutation({
    mutationFn: (candidateId: string) => api.groups.removeCandidate(group.id, candidateId),
    onSuccess: () => {
      setRemoveTarget(null);
      toast.push({ tone: 'success', title: 'Kandidat dikeluarkan dari grup' });
      void queryClient.invalidateQueries({ queryKey: ['group', group.id] });
      void queryClient.invalidateQueries({ queryKey: ['groups'] });
    },
  });

  const toggleCandidate = (candidate: Candidate) => {
    if (selected.size >= 100 && !selected.has(candidate.id)) return;
    const next = new Map(selected);
    if (next.has(candidate.id)) next.delete(candidate.id);
    else next.set(candidate.id, candidate);
    setSelected(next);
  };

  const offending = isApiError(addMutation.error) ? addMutation.error.problem.offending_ids ?? [] : [];
  const offendingSet = new Set(offending);

  return (
    <div className="space-y-4">
      <SectionCard
        title="Kandidat terdaftar"
        description={`${group.candidates_count} kandidat pada grup ini. Maksimal 100 kandidat per penambahan.`}
        actions={canAdd ? <Button onClick={() => setAddOpen(true)}>Tambah Kandidat</Button> : undefined}
      >
        <div className="mb-3 max-w-sm">
          <Field label="Cari anggota" htmlFor="group-member-search">
            <Input
              id="group-member-search"
              value={memberSearch}
              onChange={(event) => setMemberSearch(event.target.value)}
              placeholder="Nama atau email, minimal 2 karakter…"
            />
          </Field>
        </div>

        {removeMutation.error && <ProblemAlert error={removeMutation.error} className="mb-3" />}

        {membersQuery.isLoading ? (
          <LoadingState label="Memuat anggota grup…" />
        ) : membersQuery.error ? (
          <ErrorState error={membersQuery.error} onRetry={() => void membersQuery.refetch()} />
        ) : membersQuery.data && membersQuery.data.data.length === 0 ? (
          <EmptyState
            title="Belum ada kandidat"
            description="Tambahkan kandidat aktif ke grup sebelum publikasi."
            action={canAdd ? <Button size="sm" onClick={() => setAddOpen(true)}>Tambah Kandidat</Button> : undefined}
          />
        ) : (
          <TableWrap>
            <Table>
              <thead className="bg-slate-50">
                <tr>
                  <Th>Nama</Th>
                  <Th>Email</Th>
                  <Th>Telepon</Th>
                  <Th>Status</Th>
                  <Th>Ditambahkan</Th>
                  {canRemove && <Th className="text-right">Aksi</Th>}
                </tr>
              </thead>
              <tbody className="divide-y divide-slate-100">
                {membersQuery.data?.data.map((member) => (
                  <TableRow key={member.candidate_id}>
                    <Td className="font-medium text-slate-900">{member.full_name}</Td>
                    <Td>
                      <span className={member.pii_masked ? 'italic text-slate-500' : ''}>{member.email}</span>
                      {member.pii_masked && (
                        <span className="ml-2 inline-block align-middle">
                          <MaskedPiiBadge />
                        </span>
                      )}
                    </Td>
                    <Td>{member.phone ?? '—'}</Td>
                    <Td>
                      <StatusBadge kind="entity" value={member.status} />
                    </Td>
                    <Td className="whitespace-nowrap text-xs text-slate-500">{formatDateTime(member.added_at)}</Td>
                    {canRemove && (
                      <Td className="text-right">
                        <Button
                          size="sm"
                          variant="ghost"
                          className="text-red-600 hover:bg-red-50"
                          onClick={() => setRemoveTarget({ id: member.candidate_id, name: member.full_name })}
                        >
                          Keluarkan
                        </Button>
                      </Td>
                    )}
                  </TableRow>
                ))}
              </tbody>
            </Table>
          </TableWrap>
        )}
      </SectionCard>

      <Modal
        open={addOpen}
        onClose={() => (addMutation.isPending ? undefined : setAddOpen(false))}
        title="Tambah kandidat ke grup"
        description="Hanya kandidat aktif. Penambahan bersifat all-or-nothing dan maksimal 100 kandidat."
        size="lg"
        dismissable={!addMutation.isPending}
        footer={
          <>
            <Button variant="secondary" disabled={addMutation.isPending} onClick={() => setAddOpen(false)}>
              Batal
            </Button>
            <Button
              loading={addMutation.isPending}
              disabled={selected.size === 0}
              onClick={() => addMutation.mutate()}
            >
              Tambah {selected.size > 0 ? `${selected.size} kandidat` : 'kandidat'}
            </Button>
          </>
        }
      >
        <div className="space-y-3">
          <Field label="Cari kandidat aktif" htmlFor="group-add-search">
            <Input
              id="group-add-search"
              value={candidateSearch}
              onChange={(event) => setCandidateSearch(event.target.value)}
              placeholder="Nama atau email, minimal 2 karakter…"
            />
          </Field>

          {selected.size > 0 && (
            <div className="flex flex-wrap gap-1.5 rounded-lg bg-slate-50 px-3 py-2">
              {Array.from(selected.values()).map((candidate) => (
                <button
                  key={candidate.id}
                  type="button"
                  onClick={() => toggleCandidate(candidate)}
                  className="inline-flex items-center gap-1 rounded-full bg-indigo-100 px-2 py-0.5 text-xs text-indigo-800"
                  title="Klik untuk melepas"
                >
                  {candidate.full_name}
                  <span aria-hidden="true">×</span>
                </button>
              ))}
            </div>
          )}

          {addMutation.error && <ProblemAlert error={addMutation.error} />}

          {searchQuery.isLoading ? (
            <LoadingState label="Mencari kandidat…" />
          ) : searchQuery.error ? (
            <ErrorState error={searchQuery.error} onRetry={() => void searchQuery.refetch()} />
          ) : searchQuery.data && searchQuery.data.data.length === 0 ? (
            <EmptyState title="Kandidat tidak ditemukan" description="Ubah kata kunci pencarian." />
          ) : (
            <ul className="max-h-72 space-y-1 overflow-y-auto rounded-lg border border-slate-200 p-2">
              {searchQuery.data?.data.map((candidate) => {
                const isMember = memberIds.has(candidate.id);
                const isSelected = selected.has(candidate.id);
                const isOffending = offendingSet.has(candidate.id);
                return (
                  <li key={candidate.id}>
                    <label
                      className={`flex cursor-pointer items-center gap-3 rounded-lg px-2 py-2 text-sm hover:bg-slate-50 ${
                        isOffending ? 'bg-red-50' : ''
                      } ${isMember ? 'cursor-not-allowed opacity-60' : ''}`}
                    >
                      <input
                        type="checkbox"
                        className="h-4 w-4 rounded border-slate-300 text-indigo-600 focus:ring-indigo-500"
                        checked={isSelected || isMember}
                        disabled={isMember || (!isSelected && selected.size >= 100)}
                        onChange={() => toggleCandidate(candidate)}
                      />
                      <span className="min-w-0 flex-1">
                        <span className="block truncate font-medium text-slate-800">{candidate.full_name}</span>
                        <span className="block truncate text-xs text-slate-500">{candidate.email}</span>
                      </span>
                      {isMember && <span className="text-[11px] text-slate-500">sudah anggota</span>}
                      {isOffending && <span className="text-[11px] font-medium text-red-600">nonaktif</span>}
                      <StatusBadge kind="entity" value={candidate.status} />
                    </label>
                  </li>
                );
              })}
            </ul>
          )}
          {offending.length > 0 && (
            <p className="text-xs text-red-700">
              Kandidat dengan ID berikut ditolak server (nonaktif/terhapus):{' '}
              <span className="font-mono break-all">{offending.join(', ')}</span>
            </p>
          )}
        </div>
      </Modal>

      <Modal
        open={removeTarget !== null}
        onClose={() => (removeMutation.isPending ? undefined : setRemoveTarget(null))}
        title="Keluarkan kandidat dari grup?"
        description="Keanggotaan dihapus. Data kandidat tetap ada di daftar kandidat."
        footer={
          <>
            <Button variant="secondary" disabled={removeMutation.isPending} onClick={() => setRemoveTarget(null)}>
              Batal
            </Button>
            <Button
              variant="danger"
              loading={removeMutation.isPending}
              onClick={() => removeTarget && removeMutation.mutate(removeTarget.id)}
            >
              Keluarkan
            </Button>
          </>
        }
      >
        {removeTarget && <p className="text-sm text-slate-700">{removeTarget.name}</p>}
        {removeMutation.error && <ProblemAlert error={removeMutation.error} compact />}
      </Modal>
    </div>
  );
}
