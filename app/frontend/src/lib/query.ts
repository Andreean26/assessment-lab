import { QueryClient } from '@tanstack/react-query';
import { ApiError } from './problem';

export const queryClient = new QueryClient({
  defaultOptions: {
    queries: {
      staleTime: 30_000,
      refetchOnWindowFocus: false,
      retry: (failureCount, error) => {
        if (error instanceof ApiError && error.status >= 400 && error.status < 500) return false;
        return failureCount < 2;
      },
    },
    mutations: {
      retry: false,
    },
  },
});

export const queryKeys = {
  me: ['me'] as const,
  users: (params: unknown) => ['users', params] as const,
  divisions: (params?: unknown) => ['divisions', params ?? {}] as const,
  categories: (params?: unknown) => ['categories', params ?? {}] as const,
  candidates: (params: unknown) => ['candidates', params] as const,
  candidate: (id: string) => ['candidate', id] as const,
  questions: (params: unknown) => ['questions', params] as const,
  question: (id: string) => ['question', id] as const,
  questionTestCases: (id: string) => ['question', id, 'test-cases'] as const,
  groups: (params: unknown) => ['groups', params] as const,
  group: (id: string) => ['group', id] as const,
  groupCandidates: (id: string, q?: string) => ['group', id, 'candidates', q ?? ''] as const,
  groupQuestions: (id: string) => ['group', id, 'questions'] as const,
  groupSections: (id: string) => ['group', id, 'sections'] as const,
  groupAttempts: (id: string, params: unknown) => ['group', id, 'attempts', params] as const,
  groupMonitor: (id: string) => ['group', id, 'monitor'] as const,
  groupAnalytics: (id: string) => ['group', id, 'analytics'] as const,
  auditLogs: (params: unknown) => ['audit-logs', params] as const,
  attempt: (id: string) => ['attempt', id] as const,
  attemptFlags: (id: string) => ['attempt', id, 'flags'] as const,
  attemptEvents: (id: string, params: unknown) => ['attempt', id, 'events', params] as const,
  portalMe: ['portal', 'me'] as const,
  portalExams: ['portal', 'exams'] as const,
  portalAgreement: (groupId: string) => ['portal', 'agreement', groupId] as const,
  portalAttempt: (attemptId: string) => ['portal', 'attempt', attemptId] as const,
  portalCodeRuns: (attemptId: string, questionId: string) =>
    ['portal', 'attempt', attemptId, 'code-runs', questionId] as const,
};
