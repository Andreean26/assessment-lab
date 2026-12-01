import { create } from 'zustand';
import type { AuthSessionResponse, User } from '../types/api';

export type AuthStatus = 'loading' | 'authenticated' | 'anonymous';

interface AuthState {
  status: AuthStatus;
  accessToken: string | null;
  user: User | null;
  setSession: (session: AuthSessionResponse) => void;
  setUser: (user: User) => void;
  setAnonymous: () => void;
}

/**
 * Access token hanya hidup di memory runtime (Zustand). Tidak pernah ditulis
 * ke localStorage, sessionStorage, cookie, atau log.
 */
export const useAuthStore = create<AuthState>((set) => ({
  status: 'loading',
  accessToken: null,
  user: null,
  setSession: (session) =>
    set({
      status: 'authenticated',
      accessToken: session.access_token,
      user: session.user,
    }),
  setUser: (user) => set({ user }),
  setAnonymous: () => set({ status: 'anonymous', accessToken: null, user: null }),
}));
