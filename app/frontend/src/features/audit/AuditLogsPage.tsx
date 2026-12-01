import { Fragment, useState } from 'react';
import { keepPreviousData, useQuery } from '@tanstack/react-query';
import { api } from '../../lib/api';
import { queryKeys } from '../../lib/query';
import { formatDateTime, wibInputToIso } from '../../lib/format';
import { PageHeader } from '../../components/PageHeader';
import { Button } from '../../components/Button';
import { Field, Input } from '../../components/Form';
import { EmptyState, ErrorState, LoadingState } from '../../components/Feedback';
import { Pagination, Table, TableRow, TableWrap, Td, Th } from '../../components/Table';

export function AuditLogsPage() {
  const [page, setPage] = useState(1);
  const [action, setAction] = useState('');
  const [entityType, setEntityType] = useState('');
  const [entityId, setEntityId] = useState('');
  const [actor, setActor] = useState('');
  const [from, setFrom] = useState('');
  const [to, setTo] = useState('');
  const [expanded, setExpanded] = useState<string | null>(null);

  const query = useQuery({
    queryKey: queryKeys.auditLogs({ page, action, entityType, entityId, actor, from, to }),
    queryFn: () =>
      api.auditLogs.list({
        page,
        page_size: 20,
        action: action || undefined,
        entity_type: entityType || undefined,
        entity_id: entityId || undefined,
        actor: actor || undefined,
        from: wibInputToIso(from) ?? undefined,
        to: wibInputToIso(to) ?? undefined,
      }),
    placeholderData: keepPreviousData,
  });

  return (
    <div className="space-y-4">
      <PageHeader
        title="Audit Log"
        description="Jejak audit append-only untuk seluruh mutasi dan kejadian keamanan. Hanya Super Admin dengan permission audit.read."
      />

      <div className="grid gap-3 rounded-xl border border-slate-200 bg-white p-4 shadow-sm sm:grid-cols-2 lg:grid-cols-4">
        <Field label="Aksi" htmlFor="audit-action">
          <Input
            id="audit-action"
            value={action}
            onChange={(event) => {
              setAction(event.target.value.toUpperCase());
              setPage(1);
            }}
            placeholder="GROUP_PUBLISHED"
            className="font-mono text-xs"
          />
        </Field>
        <Field label="Tipe entitas" htmlFor="audit-entity-type">
          <Input
            id="audit-entity-type"
            value={entityType}
            onChange={(event) => {
              setEntityType(event.target.value);
              setPage(1);
            }}
            placeholder="assessment_groups"
            className="font-mono text-xs"
          />
        </Field>
        <Field label="ID entitas" htmlFor="audit-entity-id">
          <Input
            id="audit-entity-id"
            value={entityId}
            onChange={(event) => {
              setEntityId(event.target.value);
              setPage(1);
            }}
            placeholder="UUID entitas"
            className="font-mono text-xs"
          />
        </Field>
        <Field label="Aktor (email)" htmlFor="audit-actor">
          <Input
            id="audit-actor"
            value={actor}
            onChange={(event) => {
              setActor(event.target.value);
              setPage(1);
            }}
            placeholder="admin@example.com"
          />
        </Field>
        <Field label="Dari (WIB)" htmlFor="audit-from">
          <Input
            id="audit-from"
            type="datetime-local"
            value={from}
            onChange={(event) => {
              setFrom(event.target.value);
              setPage(1);
            }}
          />
        </Field>
        <Field label="Sampai (WIB)" htmlFor="audit-to">
          <Input
            id="audit-to"
            type="datetime-local"
            value={to}
            onChange={(event) => {
              setTo(event.target.value);
              setPage(1);
            }}
          />
        </Field>
        <div className="flex items-end gap-2">
          <Button
            variant="secondary"
            onClick={() => {
              setAction('');
              setEntityType('');
              setEntityId('');
              setActor('');
              setFrom('');
              setTo('');
              setPage(1);
            }}
          >
            Reset filter
          </Button>
        </div>
      </div>

      {query.isLoading ? (
        <LoadingState label="Memuat audit log…" />
      ) : query.error ? (
        <ErrorState error={query.error} onRetry={() => void query.refetch()} />
      ) : query.data && query.data.data.length === 0 ? (
        <EmptyState
          title="Tidak ada catatan audit"
          description="Ubah rentang waktu atau filter untuk melihat catatan lain."
        />
      ) : (
        <>
          <TableWrap>
            <Table>
              <thead className="bg-slate-50">
                <tr>
                  <Th>Waktu</Th>
                  <Th>Aktor</Th>
                  <Th>Aksi</Th>
                  <Th>Entitas</Th>
                  <Th>Request ID</Th>
                  <Th className="text-right">Detail</Th>
                </tr>
              </thead>
              <tbody className="divide-y divide-slate-100">
                {query.data?.data.map((log) => (
                  <Fragment key={log.id}>
                    <TableRow>
                      <Td className="whitespace-nowrap text-xs text-slate-600">{formatDateTime(log.created_at)}</Td>
                      <Td className="text-xs text-slate-600">
                        {log.actor_email ?? (log.actor_user_id ? <span className="font-mono">{log.actor_user_id}</span> : '—')}
                      </Td>
                      <Td>
                        <span className="rounded bg-slate-100 px-1.5 py-0.5 font-mono text-[11px] text-slate-700">
                          {log.action}
                        </span>
                      </Td>
                      <Td className="text-xs">
                        <span className="font-mono">{log.entity_type}</span>
                        <span className="mt-0.5 block break-all font-mono text-[10px] text-slate-400">{log.entity_id}</span>
                      </Td>
                      <Td className="break-all font-mono text-[10px] text-slate-500">{log.request_id}</Td>
                      <Td className="text-right">
                        <Button
                          size="sm"
                          variant="ghost"
                          onClick={() => setExpanded(expanded === log.id ? null : log.id)}
                        >
                          {expanded === log.id ? 'Tutup' : 'Lihat changes'}
                        </Button>
                      </Td>
                    </TableRow>
                    {expanded === log.id && (
                      <tr key={`${log.id}-detail`} className="bg-slate-50/70">
                        <td colSpan={6} className="px-4 py-3">
                          <div className="grid gap-3 lg:grid-cols-3">
                            <div className="lg:col-span-2">
                              <p className="mb-1 text-[11px] font-semibold uppercase tracking-wide text-slate-500">
                                changes (JSONB)
                              </p>
                              <pre className="max-h-72 overflow-auto rounded-lg bg-slate-900 p-3 text-xs text-slate-100">
                                {JSON.stringify(log.changes, null, 2)}
                              </pre>
                            </div>
                            <dl className="space-y-1 text-xs text-slate-600">
                              <div>
                                <dt className="font-medium text-slate-500">IP address</dt>
                                <dd className="font-mono">{log.ip_address ?? '—'}</dd>
                              </div>
                              <div>
                                <dt className="font-medium text-slate-500">User agent</dt>
                                <dd className="break-words">{log.user_agent ?? '—'}</dd>
                              </div>
                              <div>
                                <dt className="font-medium text-slate-500">Actor user ID</dt>
                                <dd className="break-all font-mono">{log.actor_user_id ?? '—'}</dd>
                              </div>
                            </dl>
                          </div>
                        </td>
                      </tr>
                    )}
                  </Fragment>
                ))}
              </tbody>
            </Table>
          </TableWrap>
          {query.data && (
            <Pagination
              page={query.data.meta.page}
              totalPages={query.data.meta.total_pages}
              totalItems={query.data.meta.total_items}
              onPageChange={setPage}
            />
          )}
        </>
      )}
    </div>
  );
}
