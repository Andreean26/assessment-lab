import { useCallback, useEffect, useRef } from 'react';
import { api } from '../../lib/api';
import { ApiError } from '../../lib/problem';
import { uuidv7 } from '../../lib/uuid';
import type { ProctoringEventInput, ProctoringEventType } from '../../types/api';

interface ProctoringOptions {
  attemptId: string;
  enabled: boolean;
  onAutoSubmitted: () => void;
  onSessionReplaced: () => void;
  onError: (error: unknown | null) => void;
}

/**
 * Kumpulan sinyal browser dikirim per batch maksimal 50 event setiap 10 detik.
 * Clipboard hanya dicatat jenis kejadiannya, isi clipboard tidak pernah dibaca.
 */
export function useProctoring({
  attemptId,
  enabled,
  onAutoSubmitted,
  onSessionReplaced,
  onError,
}: ProctoringOptions): () => Promise<void> {
  const queueRef = useRef<ProctoringEventInput[]>([]);
  const flushingRef = useRef(false);
  const lastSignalRef = useRef<Partial<Record<ProctoringEventType, number>>>({});
  const autoSubmittedRef = useRef(onAutoSubmitted);
  const sessionReplacedRef = useRef(onSessionReplaced);
  const errorRef = useRef(onError);
  const flushRef = useRef<() => Promise<void>>(async () => undefined);

  useEffect(() => {
    autoSubmittedRef.current = onAutoSubmitted;
    sessionReplacedRef.current = onSessionReplaced;
    errorRef.current = onError;
  }, [onAutoSubmitted, onSessionReplaced, onError]);

  useEffect(() => {
    if (!enabled) return;
    let disposed = false;

    const flush = async () => {
      if (disposed || flushingRef.current || queueRef.current.length === 0) return;
      const batch = queueRef.current.splice(0, 50);
      flushingRef.current = true;
      try {
        const result = await api.portal.sendProctoringEvents(attemptId, batch);
        errorRef.current(null);
        if (result.attempt_status === 'AUTO_SUBMITTED') autoSubmittedRef.current();
      } catch (error) {
        if (disposed) return;
        if (error instanceof ApiError) {
          if (
            error.problem.code === 'ATTEMPT_ALREADY_SUBMITTED' ||
            error.problem.code === 'EXAM_DEADLINE_PASSED'
          ) {
            autoSubmittedRef.current();
            return;
          }
          if (
            error.problem.code === 'ATTEMPT_SESSION_REPLACED' ||
            error.problem.code === 'ATTEMPT_SESSION_ACTIVE_ELSEWHERE' ||
            error.problem.code === 'EXAM_SESSION_INVALID'
          ) {
            sessionReplacedRef.current();
            return;
          }
          // Error validasi (mis. id/occurred_at ditolak) tidak akan berhasil bila diulang
          // dengan id yang sama; tampilkan ke kandidat lalu buang batch agar tidak macet.
          if (error.status >= 400 && error.status < 500 && error.status !== 429) {
            errorRef.current(error);
            return;
          }
        }
        // Simpan kembali untuk percobaan berikutnya, dengan id yang sama agar server dapat
        // melakukan deduplikasi bila batch sebelumnya ternyata sudah sempat diproses.
        queueRef.current = [...batch, ...queueRef.current].slice(-100);
      } finally {
        flushingRef.current = false;
      }
    };

    const push = (eventType: ProctoringEventType, details: Record<string, unknown> = {}) => {
      const now = Date.now();
      const last = lastSignalRef.current[eventType] ?? 0;
      if (now - last < 1000) return;
      lastSignalRef.current[eventType] = now;
      queueRef.current.push({
        id: uuidv7(),
        event_type: eventType,
        occurred_at: new Date(now).toISOString(),
        details,
      });
      if (queueRef.current.length >= 50) void flush();
    };

    const onVisibilityChange = () => {
      if (document.visibilityState === 'hidden') push('TAB_HIDDEN');
    };
    const onBlur = () => push('WINDOW_BLUR');
    const onFullscreenChange = () => {
      if (!document.fullscreenElement) push('FULLSCREEN_EXIT');
    };
    const onCopy = () => push('COPY');
    const onPaste = () => push('PASTE');
    const onPageHide = () => void flush();

    document.addEventListener('visibilitychange', onVisibilityChange);
    window.addEventListener('blur', onBlur);
    document.addEventListener('fullscreenchange', onFullscreenChange);
    document.addEventListener('copy', onCopy);
    document.addEventListener('paste', onPaste);
    window.addEventListener('pagehide', onPageHide);
    const interval = window.setInterval(() => void flush(), 10_000);
    flushRef.current = flush;

    return () => {
      document.removeEventListener('visibilitychange', onVisibilityChange);
      window.removeEventListener('blur', onBlur);
      document.removeEventListener('fullscreenchange', onFullscreenChange);
      document.removeEventListener('copy', onCopy);
      document.removeEventListener('paste', onPaste);
      window.removeEventListener('pagehide', onPageHide);
      window.clearInterval(interval);
      flushRef.current = async () => undefined;
      disposed = true;
    };
  }, [attemptId, enabled]);

  return useCallback(() => flushRef.current(), []);
}
