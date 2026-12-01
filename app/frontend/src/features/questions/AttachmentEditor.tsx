import { useRef, useState } from 'react';
import { api } from '../../lib/api';
import { ApiError } from '../../lib/problem';
import { Button, Spinner } from '../../components/Button';
import { ProblemAlert } from '../../components/ProblemAlert';
import type { MediaAttachmentView } from '../../types/api';

export interface PendingAttachment {
  media_id: string;
  url: string;
  original_filename: string;
  content_type: string;
  size_bytes: number;
}

const ACCEPTED = ['image/png', 'image/jpeg', 'image/webp'];
const MAX_BYTES = 2 * 1024 * 1024;

export function AttachmentEditor({
  items,
  onChange,
  canUpload,
}: {
  items: PendingAttachment[];
  onChange: (items: PendingAttachment[]) => void;
  canUpload: boolean;
}) {
  const inputRef = useRef<HTMLInputElement>(null);
  const [uploading, setUploading] = useState(false);
  const [error, setError] = useState<unknown>(null);
  const [clientError, setClientError] = useState<string | null>(null);

  const handleFiles = async (files: FileList | null) => {
    if (!files || files.length === 0) return;
    const remaining = 3 - items.length;
    if (remaining <= 0) return;
    setError(null);
    setClientError(null);
    const accepted: File[] = [];
    for (const file of Array.from(files).slice(0, remaining)) {
      if (!ACCEPTED.includes(file.type)) {
        setClientError('Hanya PNG, JPEG, atau WEBP yang diperbolehkan.');
        continue;
      }
      if (file.size > MAX_BYTES) {
        setClientError('Ukuran gambar maksimal 2 MiB.');
        continue;
      }
      accepted.push(file);
    }
    if (accepted.length === 0) return;
    setUploading(true);
    const uploaded: PendingAttachment[] = [];
    for (const file of accepted) {
      try {
        const media = await api.questions.uploadMedia(file);
        uploaded.push({
          media_id: media.id,
          url: media.url,
          original_filename: media.original_filename,
          content_type: media.content_type,
          size_bytes: media.size_bytes,
        });
      } catch (uploadError) {
        setError(uploadError);
      }
    }
    setUploading(false);
    if (uploaded.length > 0) {
      onChange([...items, ...uploaded].slice(0, 3));
    }
    if (inputRef.current) inputRef.current.value = '';
  };

  return (
    <div className="space-y-3">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <div>
          <h3 className="text-sm font-semibold text-slate-900">Gambar soal</h3>
          <p className="text-xs text-slate-500">Maksimal 3 gambar, masing-masing ≤ 2 MiB (PNG/JPEG/WEBP).</p>
        </div>
        {canUpload && (
          <Button
            size="sm"
            variant="secondary"
            onClick={() => inputRef.current?.click()}
            disabled={uploading || items.length >= 3}
          >
            {uploading ? (
              <>
                <Spinner className="h-3 w-3" /> Mengunggah…
              </>
            ) : (
              'Unggah gambar'
            )}
          </Button>
        )}
        <input
          ref={inputRef}
          type="file"
          accept="image/png,image/jpeg,image/webp"
          multiple
          className="hidden"
          onChange={(event) => void handleFiles(event.target.files)}
        />
      </div>

      {clientError && <p className="text-xs font-medium text-red-600">{clientError}</p>}
      {error ? <ProblemAlert error={error} compact /> : null}
      {error instanceof ApiError && error.problem.code === 'NOT_FOUND' && (
        <p className="text-xs text-slate-500">
          Endpoint unggah media belum tersedia pada backend ini. Simpan soal tanpa gambar atau
          hubungi tim backend.
        </p>
      )}

      {items.length === 0 ? (
        <p className="rounded-lg border border-dashed border-slate-300 px-3 py-4 text-xs text-slate-500">
          Belum ada gambar. Gambar ditampilkan lewat presigned URL yang berlaku 10 menit.
        </p>
      ) : (
        <ul className="grid gap-3 sm:grid-cols-3">
          {items.map((item) => (
            <li key={item.media_id} className="overflow-hidden rounded-lg border border-slate-200 bg-white">
              <img
                src={item.url}
                alt={item.original_filename}
                className="h-32 w-full object-cover"
                loading="lazy"
              />
              <div className="space-y-1 px-2 py-2">
                <p className="truncate text-xs font-medium text-slate-700" title={item.original_filename}>
                  {item.original_filename}
                </p>
                <p className="text-[10px] text-slate-500">
                  {(item.size_bytes / 1024).toFixed(0)} KiB · {item.content_type}
                </p>
                <button
                  type="button"
                  className="text-xs font-medium text-red-600 hover:text-red-800"
                  onClick={() => onChange(items.filter((row) => row.media_id !== item.media_id))}
                >
                  Lepas gambar
                </button>
              </div>
            </li>
          ))}
        </ul>
      )}
      {uploading && (
        <p className="text-xs text-slate-500">
          Presigned URL diperbarui otomatis saat halaman dimuat ulang setelah 10 menit.
        </p>
      )}
    </div>
  );
}

export function attachmentViewsToPending(attachments: MediaAttachmentView[]): PendingAttachment[] {
  return attachments.map((attachment) => ({
    media_id: attachment.media_id,
    url: attachment.url,
    original_filename: attachment.original_filename,
    content_type: attachment.content_type,
    size_bytes: attachment.size_bytes,
  }));
}
