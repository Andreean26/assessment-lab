import { downloadFile, portalRequest, request } from './http';
import { API_BASE } from './env';
import type { QueryParams } from './http';
import type {
  AddIdsResponse,
  AgreementAcceptance,
  AssessmentGroup,
  AttemptFlag,
  AttemptQuestionsResponse,
  AuditLogItem,
  Candidate,
  CandidateAttemptDetail,
  CandidateAttemptSummary,
  CandidateDetail,
  Category,
  CodeRun,
  Division,
  ExamAttempt,
  ExtendAttemptResponse,
  ExtendGroupResponse,
  GroupAnalytics,
  GroupCandidateItem,
  GroupQuestionItem,
  Heartbeat,
  MediaObject,
  MonitorResponse,
  Paginated,
  PortalExamsResponse,
  PortalMe,
  PortalRules,
  ProctoringEvent,
  ProctoringEventInput,
  Question,
  QuestionTestCases,
  QuestionWriteInput,
  SaveAnswerResponse,
  ScoreResponse,
  SectionsResponse,
  SectionInput,
  User,
  UserRole,
  UserStatus,
  WebhookResponse,
} from '../types/api';

export interface ListQuery extends QueryParams {
  page?: number;
  page_size?: number;
  q?: string;
  status?: string;
  role?: string;
  type?: string;
  difficulty?: string;
  tag?: string;
  division_id?: string;
  phase?: string;
}

export const api = {
  me: () => request<User>('/me'),

  users: {
    list: (query: ListQuery) => request<Paginated<User>>('/users', { query }),
    invite: (body: { email: string; full_name: string; role: UserRole }) =>
      request<User>('/users/invitations', { method: 'POST', body }),
    update: (
      userId: string,
      body: { full_name?: string; role?: UserRole; status?: Extract<UserStatus, 'ACTIVE' | 'DISABLED'> },
    ) => request<User>(`/users/${userId}`, { method: 'PATCH', body }),
  },

  divisions: {
    list: (query?: QueryParams) => request<{ data: Division[] }>('/divisions', { query }),
    create: (body: { code: string; name: string }) =>
      request<Division>('/divisions', { method: 'POST', body }),
    update: (id: string, body: { name?: string; status?: 'ACTIVE' | 'INACTIVE' }) =>
      request<Division>(`/divisions/${id}`, { method: 'PATCH', body }),
  },

  categories: {
    list: (query?: QueryParams) => request<{ data: Category[] }>('/categories', { query }),
    create: (body: { code: string; name: string }) =>
      request<Category>('/categories', { method: 'POST', body }),
    update: (id: string, body: { name?: string; status?: 'ACTIVE' | 'INACTIVE' }) =>
      request<Category>(`/categories/${id}`, { method: 'PATCH', body }),
  },

  candidates: {
    list: (query: ListQuery) => request<Paginated<Candidate>>('/candidates', { query }),
    get: (id: string) => request<CandidateDetail>(`/candidates/${id}`),
    create: (body: { full_name: string; email: string; phone?: string | null; notes?: string | null }) =>
      request<Candidate>('/candidates', { method: 'POST', body }),
    update: (
      id: string,
      body: {
        version: number;
        full_name?: string;
        email?: string;
        phone?: string | null;
        notes?: string | null;
      },
    ) => request<Candidate>(`/candidates/${id}`, { method: 'PATCH', body }),
    deactivate: (id: string) =>
      request<Candidate>(`/candidates/${id}/deactivate`, { method: 'POST' }),
    activate: (id: string) => request<Candidate>(`/candidates/${id}/activate`, { method: 'POST' }),
    anonymize: (id: string) =>
      request<Candidate>(`/candidates/${id}/anonymize`, { method: 'POST' }),
  },

  questions: {
    list: (query: ListQuery) => request<Paginated<Question>>('/questions', { query }),
    get: (id: string) => request<Question>(`/questions/${id}`),
    create: (body: QuestionWriteInput) =>
      request<Question>('/questions', { method: 'POST', body }),
    update: (id: string, body: QuestionWriteInput & { version: number }) =>
      request<Question>(`/questions/${id}`, { method: 'PUT', body }),
    remove: (id: string) => request<void>(`/questions/${id}`, { method: 'DELETE' }),
    deactivate: (id: string) =>
      request<Question>(`/questions/${id}/deactivate`, { method: 'POST' }),
    activate: (id: string) =>
      request<Question>(`/questions/${id}/activate`, { method: 'POST' }),
    uploadMedia: (file: File) => {
      const form = new FormData();
      form.append('file', file);
      return request<MediaObject>('/media', { method: 'POST', body: form });
    },
    media: (mediaId: string) => request<MediaObject>(`/media/${mediaId}`),
    testCases: (questionId: string) =>
      request<QuestionTestCases>(`/questions/${questionId}/test-cases`),
    replaceTestCases: (
      questionId: string,
      body: { version: number; test_cases: QuestionTestCases['test_cases'] },
    ) => request<QuestionTestCases>(`/questions/${questionId}/test-cases`, { method: 'PUT', body }),
  },

  groups: {
    list: (query: ListQuery) => request<Paginated<AssessmentGroup>>('/groups', { query }),
    get: (id: string) => request<AssessmentGroup>(`/groups/${id}`),
    create: (body: {
      division_id: string;
      name: string;
      description: string | null;
      start_at: string;
      end_at: string;
    }) => request<AssessmentGroup>('/groups', { method: 'POST', body }),
    update: (id: string, body: Record<string, unknown>) =>
      request<AssessmentGroup>(`/groups/${id}`, { method: 'PATCH', body }),
    remove: (id: string) => request<void>(`/groups/${id}`, { method: 'DELETE' }),
    publish: (id: string, version: number) =>
      request<AssessmentGroup>(`/groups/${id}/publish`, { method: 'POST', body: { version } }),
    unpublish: (id: string, version: number) =>
      request<AssessmentGroup>(`/groups/${id}/unpublish`, { method: 'POST', body: { version } }),
    close: (id: string, body: { version: number; reason: string }) =>
      request<AssessmentGroup>(`/groups/${id}/close`, { method: 'POST', body }),
    archive: (id: string, version: number) =>
      request<AssessmentGroup>(`/groups/${id}/archive`, { method: 'POST', body: { version } }),
    candidates: (id: string, query?: QueryParams) =>
      request<{ data: GroupCandidateItem[] }>(`/groups/${id}/candidates`, { query }),
    addCandidates: (id: string, candidateIds: string[]) =>
      request<AddIdsResponse>(`/groups/${id}/candidates`, {
        method: 'POST',
        body: { candidate_ids: candidateIds },
      }),
    removeCandidate: (id: string, candidateId: string) =>
      request<void>(`/groups/${id}/candidates/${candidateId}`, { method: 'DELETE' }),
    questions: (id: string) =>
      request<{ data: GroupQuestionItem[] }>(`/groups/${id}/questions`),
    addQuestions: (id: string, questionIds: string[], points?: number) =>
      request<AddIdsResponse>(`/groups/${id}/questions`, {
        method: 'POST',
        body: { question_ids: questionIds, ...(points === undefined ? {} : { points }) },
      }),
    reorderQuestions: (id: string, questionIds: string[]) =>
      request<{ message: string }>(`/groups/${id}/questions/order`, {
        method: 'PUT',
        body: { question_ids: questionIds },
      }),
    removeQuestion: (id: string, questionId: string) =>
      request<void>(`/groups/${id}/questions/${questionId}`, { method: 'DELETE' }),
    sections: (id: string) => request<SectionsResponse>(`/groups/${id}/sections`),
    replaceSections: (id: string, body: { version: number; sections: SectionInput[] }) =>
      request<SectionsResponse>(`/groups/${id}/sections`, { method: 'PUT', body }),
    attempts: (
      id: string,
      query: QueryParams & { status?: string },
    ) => request<Paginated<CandidateAttemptSummary>>(`/groups/${id}/attempts`, { query }),
    monitor: (id: string, query?: QueryParams) =>
      request<MonitorResponse>(`/groups/${id}/monitor`, { query }),
    analytics: (id: string) => request<GroupAnalytics>(`/groups/${id}/analytics`),
    exportResults: (id: string, includePii: boolean) =>
      downloadFile(`/groups/${id}/results/export`, { include_pii: includePii || undefined }),
    queueWebhook: (id: string) =>
      request<WebhookResponse>(`/groups/${id}/results/webhook`, {
        method: 'POST',
      }),
    extendGroup: (
      id: string,
      body: { minutes: number; reason: string; section_id?: string | null },
    ) =>
      request<ExtendGroupResponse>(`/groups/${id}/time-extensions`, {
        method: 'POST',
        body,
      }),
  },

  attempts: {
    get: (id: string) => request<CandidateAttemptDetail>(`/attempts/${id}`),
    score: (
      attemptId: string,
      questionId: string,
      body: { version: number; points_awarded: number; feedback?: string | null },
    ) =>
      request<ScoreResponse>(`/attempts/${attemptId}/answers/${questionId}/score`, {
        method: 'PUT',
        body,
      }),
    proctoringEvents: (attemptId: string, query: QueryParams) =>
      request<Paginated<ProctoringEvent>>(`/attempts/${attemptId}/proctoring-events`, { query }),
    flags: (attemptId: string) =>
      request<{ data: AttemptFlag[] }>(`/attempts/${attemptId}/flags`),
    addFlag: (attemptId: string, reason: string) =>
      request<AttemptFlag>(`/attempts/${attemptId}/flags`, { method: 'POST', body: { reason } }),
    extend: (attemptId: string, body: { minutes: number; reason: string }) =>
      request<ExtendAttemptResponse>(`/attempts/${attemptId}/time-extensions`, {
        method: 'POST',
        body,
      }),
  },

  auditLogs: {
    list: (query: QueryParams) => request<Paginated<AuditLogItem>>('/audit-logs', { query }),
  },

  portal: {
    me: () => portalRequest<PortalMe>('/portal/me'),
    exams: () => portalRequest<PortalExamsResponse>('/portal/exams'),
    agreement: (groupId: string) =>
      portalRequest<PortalRules>(`/portal/groups/${groupId}/agreement`),
    acceptAgreement: (groupId: string, body: { rules_version_hash: string; is_understood: true }) =>
      portalRequest<AgreementAcceptance>(`/portal/groups/${groupId}/agreement`, {
        method: 'POST',
        body,
      }),
    startAttempt: (sectionId: string) =>
      portalRequest<ExamAttempt>(`/portal/sections/${sectionId}/attempts`, { method: 'POST' }),
    attemptQuestions: (attemptId: string) =>
      portalRequest<AttemptQuestionsResponse>(`/portal/attempts/${attemptId}/questions`),
    saveAnswer: (
      attemptId: string,
      questionId: string,
      body: {
        client_seq: number;
        selected_option_id?: string | null;
        answer_text?: string | null;
        source_code?: string | null;
        is_marked_for_review?: boolean;
      },
    ) =>
      portalRequest<SaveAnswerResponse>(
        `/portal/attempts/${attemptId}/answers/${questionId}`,
        { method: 'PUT', body },
      ),
    submit: (attemptId: string) =>
      portalRequest<ExamAttempt>(`/portal/attempts/${attemptId}/submit`, { method: 'POST' }),
    heartbeat: (attemptId: string) =>
      portalRequest<Heartbeat>(`/portal/attempts/${attemptId}/heartbeat`, { method: 'PUT' }),
    sendProctoringEvents: (attemptId: string, events: ProctoringEventInput[]) =>
      portalRequest<{ accepted: number; attempt_status?: string }>(
        `/portal/attempts/${attemptId}/proctoring-events`,
        { method: 'POST', body: { events } },
      ),
    queueCodeRun: (attemptId: string, questionId: string, sourceCode: string) =>
      portalRequest<CodeRun>(
        `/portal/attempts/${attemptId}/questions/${questionId}/code-runs`,
        { method: 'POST', body: { source_code: sourceCode } },
      ),
    codeRuns: (attemptId: string, questionId: string) =>
      portalRequest<{ data: CodeRun[] }>(
        `/portal/attempts/${attemptId}/questions/${questionId}/code-runs`,
      ),
    logout: () => portalRequest<void>('/portal/auth/logout', { method: 'POST' }),
  },
} as const;

export function AUTH_LOGIN_URL(returnTo: string): string {
  return `${API_BASE}/auth/google/login?return_to=${encodeURIComponent(returnTo)}`;
}

export const PORTAL_LOGIN_URL = `${API_BASE}/portal/auth/google/login`;
