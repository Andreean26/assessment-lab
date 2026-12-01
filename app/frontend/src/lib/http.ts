import { API_BASE } from './env';
import { useAuthStore } from '../stores/auth';
import { ApiError } from './problem';
import type { AuthSessionResponse, ProblemDetails } from '../types/api';

export type QueryParams = Record<string, string | number | boolean | null | undefined>;

interface RequestOptions {
  method?: 'GET' | 'POST' | 'PUT' | 'PATCH' | 'DELETE';
  body?: unknown;
  query?: QueryParams;
  headers?: Record<string, string>;
  /** Portal memakai cookie cap_portal, bukan header Authorization. */
  portal?: boolean;
  retryOn401?: boolean;
}

export function buildQuery(params?: QueryParams): string {
  if (!params) return '';
  const search = new URLSearchParams();
  for (const [key, value] of Object.entries(params)) {
    if (value === undefined || value === null || value === '') continue;
    search.set(key, String(value));
  }
  const serialized = search.toString();
  return serialized ? `?${serialized}` : '';
}

function networkProblem(): ProblemDetails {
  return {
    type: 'about:blank',
    title: 'Network Error',
    status: 0,
    detail: 'Tidak dapat menghubungi server.',
    code: 'INTERNAL_ERROR',
    request_id: '',
  };
}

async function readProblem(response: Response): Promise<ProblemDetails> {
  const requestId = response.headers.get('X-Request-ID') ?? '';
  const contentType = response.headers.get('Content-Type') ?? '';
  if (contentType.includes('json')) {
    try {
      const body = (await response.json()) as Partial<ProblemDetails>;
      return {
        type: body.type ?? 'about:blank',
        title: body.title ?? response.statusText,
        status: body.status ?? response.status,
        detail: body.detail,
        instance: body.instance,
        code: body.code ?? 'INTERNAL_ERROR',
        request_id: body.request_id ?? requestId,
        offending_ids: body.offending_ids,
        errors: body.errors,
      };
    } catch {
      // Jatuh ke fallback di bawah.
    }
  }
  return {
    type: 'about:blank',
    title: response.statusText || 'Error',
    status: response.status,
    detail: response.status === 0 ? 'Tidak dapat menghubungi server.' : undefined,
    code: response.status === 404 ? 'NOT_FOUND' : 'INTERNAL_ERROR',
    request_id: requestId,
  };
}

async function send(
  path: string,
  options: RequestOptions,
  accessToken: string | null,
): Promise<Response> {
  const headers: Record<string, string> = {
    Accept: 'application/json',
    'X-Requested-With': 'XMLHttpRequest',
    ...options.headers,
  };
  const isFormData = options.body instanceof FormData;
  if (options.body !== undefined && !isFormData) {
    headers['Content-Type'] = 'application/json';
  }
  if (!options.portal && accessToken) {
    headers.Authorization = `Bearer ${accessToken}`;
  }
  try {
    return await fetch(`${API_BASE}${path}${buildQuery(options.query)}`, {
      method: options.method ?? 'GET',
      headers,
      credentials: 'include',
      body:
        options.body === undefined
          ? undefined
          : isFormData
            ? (options.body as FormData)
            : JSON.stringify(options.body),
    });
  } catch {
    throw new ApiError(networkProblem(), 0);
  }
}

let refreshPromise: Promise<AuthSessionResponse | null> | null = null;

/** Single-flight refresh: banyak request 401 berbagi satu rotasi cookie. */
export function refreshAccessToken(): Promise<AuthSessionResponse | null> {
  if (!refreshPromise) {
    refreshPromise = (async () => {
      try {
        const response = await fetch(`${API_BASE}/auth/refresh`, {
          method: 'POST',
          headers: { 'X-Requested-With': 'XMLHttpRequest', Accept: 'application/json' },
          credentials: 'include',
        });
        if (!response.ok) return null;
        return (await response.json()) as AuthSessionResponse;
      } catch {
        return null;
      } finally {
        refreshPromise = null;
      }
    })();
  }
  return refreshPromise;
}

export async function logoutSession(): Promise<void> {
  try {
    await fetch(`${API_BASE}/auth/logout`, {
      method: 'POST',
      headers: { 'X-Requested-With': 'XMLHttpRequest', Accept: 'application/json' },
      credentials: 'include',
    });
  } catch {
    // Logout lokal tetap dilakukan walau jaringan gagal.
  }
}

export async function request<T>(path: string, options: RequestOptions = {}): Promise<T> {
  const accessToken = options.portal ? null : useAuthStore.getState().accessToken;
  let response = await send(path, options, accessToken);

  if (!options.portal && response.status === 401 && options.retryOn401 !== false) {
    const problem = await readProblem(response);
    const retryable = problem.code === 'AUTH_TOKEN_EXPIRED' || problem.code === 'AUTH_UNAUTHENTICATED';
    if (retryable) {
      const session = await refreshAccessToken();
      if (!session) {
        useAuthStore.getState().setAnonymous();
        throw new ApiError(problem, response.status);
      }
      useAuthStore.getState().setSession(session);
      response = await send(path, options, session.access_token);
    }
  }

  if (!response.ok) {
    throw new ApiError(await readProblem(response), response.status);
  }
  if (response.status === 204) {
    return undefined as T;
  }
  const contentType = response.headers.get('Content-Type') ?? '';
  if (contentType.includes('json')) {
    return (await response.json()) as T;
  }
  return (await response.text()) as T;
}

export interface DownloadedFile {
  blob: Blob;
  filename: string;
}

export async function downloadFile(path: string, query?: QueryParams): Promise<DownloadedFile> {
  const accessToken = useAuthStore.getState().accessToken;
  const response = await send(path, { query }, accessToken);
  if (!response.ok) {
    if (response.status === 401) {
      const session = await refreshAccessToken();
      if (session) {
        useAuthStore.getState().setSession(session);
        const retried = await send(path, { query }, session.access_token);
        if (!retried.ok) throw new ApiError(await readProblem(retried), retried.status);
        return extractDownload(retried, path);
      }
      useAuthStore.getState().setAnonymous();
    }
    throw new ApiError(await readProblem(response), response.status);
  }
  return extractDownload(response, path);
}

async function extractDownload(response: Response, path: string): Promise<DownloadedFile> {
  const disposition = response.headers.get('Content-Disposition') ?? '';
  const match = /filename="?([^";]+)"?/.exec(disposition);
  const filename = match?.[1] ?? path.split('/').filter(Boolean).pop() ?? 'unduhan.csv';
  return { blob: await response.blob(), filename };
}

/** Portal selalu memakai cookie; helper ini hanya menegaskan realm-nya. */
export function portalRequest<T>(path: string, options: Omit<RequestOptions, 'portal'> = {}): Promise<T> {
  return request<T>(path, { ...options, portal: true });
}
