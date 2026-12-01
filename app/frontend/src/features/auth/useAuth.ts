import { useEffect } from 'react';
import { useNavigate } from 'react-router-dom';
import { useAuthStore } from '../../stores/auth';
import { logoutSession, refreshAccessToken } from '../../lib/http';
import { api } from '../../lib/api';
import { ApiError } from '../../lib/problem';

/** Sinkronisasi login/logout antar tab; token tetap hanya di memory tiap tab. */
function announceAuth(type: 'login' | 'logout' | 'expired'): void {
  if (typeof BroadcastChannel === 'undefined') return;
  const channel = new BroadcastChannel('cap_auth');
  channel.postMessage({ type });
  channel.close();
}

export function useLogout(): () => Promise<void> {
  const navigate = useNavigate();
  const setAnonymous = useAuthStore((state) => state.setAnonymous);
  return async () => {
    await logoutSession();
    setAnonymous();
    announceAuth('logout');
    navigate('/login', { replace: true });
  };
}

export function useSessionProfileSync(): void {
  const setUser = useAuthStore((state) => state.setUser);
  const setSession = useAuthStore((state) => state.setSession);
  const setAnonymous = useAuthStore((state) => state.setAnonymous);

  useEffect(() => {
    let disposed = false;
    void (async () => {
      const session = await refreshAccessToken();
      if (disposed) return;
      if (!session) {
        setAnonymous();
        return;
      }
      setSession(session);
      announceAuth('login');
      try {
        const me = await api.me();
        if (!disposed) setUser(me);
      } catch (error) {
        if (!disposed && error instanceof ApiError && error.status === 401) setAnonymous();
      }
    })();

    const channel = typeof BroadcastChannel === 'undefined' ? null : new BroadcastChannel('cap_auth');
    if (channel) {
      channel.onmessage = (event: MessageEvent<{ type?: string }>) => {
        const type = event.data?.type;
        if (type === 'logout' || type === 'expired') setAnonymous();
        if (type === 'login' && useAuthStore.getState().status === 'anonymous') {
          void refreshAccessToken().then((session) => {
            if (session) setSession(session);
          });
        }
      };
    }

    return () => {
      disposed = true;
      channel?.close();
    };
  }, [setAnonymous, setSession, setUser]);
}

export function broadcastSessionExpired(): void {
  announceAuth('expired');
}
