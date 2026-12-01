// Kontrak API AssessmentLab. Nama field mengikuti backend (snake_case).

export type UserRole = 'SUPER_ADMIN' | 'ADMIN' | 'VIEWER';
export type UserStatus = 'INVITED' | 'ACTIVE' | 'DISABLED';
export type EntityStatus = 'ACTIVE' | 'INACTIVE';
export type GroupStatus = 'DRAFT' | 'PUBLISHED' | 'ARCHIVED';
export type GroupPhase = 'UPCOMING' | 'ONGOING' | 'ENDED';
export type QuestionType = 'MULTIPLE_CHOICE' | 'ESSAY' | 'WEIGHTED_CHOICE' | 'CODING';
export type QuestionDifficulty = 'EASY' | 'MEDIUM' | 'HARD';
export type CodeLanguage = 'PYTHON' | 'JAVASCRIPT' | 'GO' | 'JAVA';
export type AttemptStatus = 'IN_PROGRESS' | 'SUBMITTED' | 'AUTO_SUBMITTED' | 'GRADED';
export type ProctoringLevel = 'BASIC' | 'STANDARD' | 'STRICT';
export type ViolationAction = 'FLAG_ONLY' | 'AUTO_SUBMIT';
export type ScoreVisibility = 'NEVER' | 'AFTER_SUBMIT' | 'AFTER_GRADED';
export type ProctoringEventType =
  | 'TAB_HIDDEN'
  | 'WINDOW_BLUR'
  | 'FULLSCREEN_EXIT'
  | 'COPY'
  | 'PASTE'
  | 'SESSION_REPLACED';
export type CodeRunStatus = 'QUEUED' | 'RUNNING' | 'COMPLETED' | 'ERROR';
export type CodeVerdict =
  | 'PASSED'
  | 'WRONG_ANSWER'
  | 'COMPILATION_ERROR'
  | 'RUNTIME_ERROR'
  | 'TIME_LIMIT_EXCEEDED'
  | 'MEMORY_LIMIT_EXCEEDED';
export type MonitorStatus = 'NOT_STARTED' | AttemptStatus;

export type Permission =
  | 'users.manage'
  | 'divisions.read'
  | 'divisions.manage'
  | 'candidates.read'
  | 'candidates.read_pii'
  | 'candidates.write'
  | 'candidates.anonymize'
  | 'questions.read'
  | 'questions.read_answer_key'
  | 'questions.write'
  | 'media.write'
  | 'groups.read'
  | 'groups.write'
  | 'groups.publish'
  | 'audit.read'
  | 'attempts.read'
  | 'attempts.grade'
  | 'attempts.manage'
  | 'analytics.read'
  | 'exports.run'
  | 'categories.manage';

export interface ProblemFieldError {
  field: string;
  code: string;
  message: string;
}

export interface ProblemDetails {
  type: string;
  title: string;
  status: number;
  detail?: string;
  instance?: string;
  code: string;
  request_id: string;
  offending_ids?: string[];
  errors?: ProblemFieldError[];
}

export interface PageMeta {
  page: number;
  page_size: number;
  total_items: number;
  total_pages: number;
}

export interface Paginated<T> {
  data: T[];
  meta: PageMeta;
}

export interface User {
  id: string;
  email: string;
  full_name: string;
  avatar_url: string | null;
  role: UserRole;
  status: UserStatus;
  permissions?: Permission[] | string[];
  invited_by?: string | null;
  last_login_at?: string | null;
  created_at: string;
  updated_at: string;
}

export interface AuthSessionResponse {
  access_token: string;
  token_type: 'Bearer';
  expires_in: number;
  user: User;
}

export interface Division {
  id: string;
  code: string;
  name: string;
  status: EntityStatus;
  created_at: string;
  updated_at: string;
}

export interface Category {
  id: string;
  code: string;
  name: string;
  status: EntityStatus;
  created_at: string;
  updated_at: string;
}

export interface Candidate {
  id: string;
  full_name: string;
  email: string;
  phone: string | null;
  notes: string | null;
  status: EntityStatus;
  version: number;
  anonymized_at: string | null;
  pii_masked: boolean;
  created_at: string;
  updated_at: string;
}

export interface CandidateGroupSummary {
  group_id: string;
  group_name: string;
  division_code: string;
  division_name: string;
  status: GroupStatus;
  phase: GroupPhase | null;
  start_at: string | null;
  end_at: string | null;
  added_at: string;
}

export interface CandidateDetail extends Candidate {
  groups: CandidateGroupSummary[];
}

export interface MediaAttachmentView {
  media_id: string;
  position: number;
  content_type: 'image/png' | 'image/jpeg' | 'image/webp';
  size_bytes: number;
  original_filename: string;
  url: string;
  expires_at: string;
}

export interface MediaObject {
  id: string;
  content_type: 'image/png' | 'image/jpeg' | 'image/webp';
  size_bytes: number;
  checksum_sha256: string;
  original_filename: string;
  status: 'PENDING' | 'ATTACHED';
  url: string;
  expires_at: string;
  created_at: string;
}

export interface QuestionOption {
  id: string;
  position: number;
  body: string;
  is_correct: boolean | null;
  weight?: number | null;
}

export interface Question {
  id: string;
  type: QuestionType;
  body: string;
  difficulty: QuestionDifficulty;
  tags: string[];
  answer_guideline: string | null;
  code_language: CodeLanguage | null;
  starter_code: string | null;
  status: EntityStatus;
  version: number;
  options: QuestionOption[];
  attachments: MediaAttachmentView[];
  test_cases?: TestCase[];
  used_in_groups_count: number;
  created_at: string;
  updated_at: string;
  deleted_at: string | null;
}

export interface TestCase {
  position: number;
  input: string;
  expected_output: string;
  is_hidden: boolean;
}

export interface QuestionTestCases {
  version: number;
  test_cases: TestCase[];
}

export interface QuestionOptionInput {
  position: number;
  body: string;
  is_correct: boolean;
  weight?: number | null;
}

export interface QuestionWriteInput {
  type: QuestionType;
  body: string;
  difficulty: QuestionDifficulty;
  tags: string[];
  answer_guideline: string | null;
  code_language: CodeLanguage | null;
  starter_code: string | null;
  options?: QuestionOptionInput[];
  attachment_media_ids?: string[];
}

export interface AssessmentGroup {
  id: string;
  division_id: string;
  division_code: string;
  division_name: string;
  name: string;
  description: string | null;
  status: GroupStatus;
  phase: GroupPhase | null;
  start_at: string | null;
  end_at: string | null;
  duration_minutes: number | null;
  pass_threshold_percent: number | null;
  score_visibility: ScoreVisibility;
  latest_start_at: string | null;
  proctoring_level: ProctoringLevel;
  violation_threshold: number | null;
  violation_action: ViolationAction;
  published_at: string | null;
  published_by: string | null;
  closed_reason: string | null;
  archived_at: string | null;
  version: number;
  candidates_count: number;
  questions_count: number;
  total_points: number;
  created_by: string;
  updated_by: string;
  created_at: string;
  updated_at: string;
}

export interface GroupCandidateItem {
  candidate_id: string;
  full_name: string;
  email: string;
  phone: string | null;
  status: EntityStatus;
  added_at: string;
  pii_masked: boolean;
}

export interface GroupQuestionOptionItem {
  id: string;
  position: number;
  body: string;
  is_correct?: boolean | null;
  weight?: number | null;
}

export interface GroupQuestionItem {
  question_id: string;
  position: number;
  points: number;
  type: QuestionType;
  body: string;
  difficulty: QuestionDifficulty;
  tags: string[];
  answer_guideline: string | null;
  options: GroupQuestionOptionItem[];
  attachments: MediaAttachmentView[];
  is_snapshot: boolean;
  question_version: number | null;
  captured_at: string | null;
}

export interface GroupSection {
  id: string;
  position: number;
  title: string;
  category_id: string | null;
  category_code: string | null;
  duration_minutes: number | null;
  is_shuffled: boolean;
  question_ids: string[];
}

export interface SectionsResponse {
  data: GroupSection[];
}

export interface SectionInput {
  id?: string | null;
  title: string;
  category_id: string | null;
  duration_minutes: number | null;
  is_shuffled: boolean;
  question_ids: string[];
}

export interface AuditLogItem {
  id: string;
  actor_user_id: string | null;
  actor_email: string | null;
  action: string;
  entity_type: string;
  entity_id: string;
  changes: Record<string, unknown>;
  request_id: string;
  ip_address: string | null;
  user_agent: string | null;
  created_at: string;
}

export interface CandidateAttemptSummary {
  id: string;
  group_id: string;
  candidate_id: string;
  candidate_full_name: string;
  candidate_email: string;
  pii_masked: boolean;
  status: AttemptStatus;
  is_auto_submitted: boolean;
  started_at: string;
  deadline_at: string;
  submitted_at: string | null;
  graded_at: string | null;
  score_points: number | null;
  max_points: number;
  version: number;
  proctoring_event_count: number;
  section_id: string;
  section_title: string;
  extension_minutes: number;
  flags_count: number;
  last_heartbeat_at: string | null;
}

export interface CodeScore {
  status: string;
  passed_count: number;
  total_count: number;
}

export interface AttemptAnswerItem {
  question_id: string;
  position: number;
  type: QuestionType;
  body: string;
  points: number;
  answer_guideline: string | null;
  options: GroupQuestionOptionItem[];
  attachments: MediaAttachmentView[];
  selected_option_id: string | null;
  answer_text: string | null;
  source_code: string | null;
  points_awarded: number | null;
  feedback: string | null;
  scored_by: string | null;
  scored_at: string | null;
  code_score: CodeScore | null;
}

export interface AttemptFlag {
  id: string;
  attempt_id: string;
  source: 'ADMIN' | 'SYSTEM';
  reason: string;
  created_by: string | null;
  created_at: string;
}

export interface TimeExtension {
  id: string;
  attempt_id: string;
  minutes: number;
  reason: string;
  created_by: string;
  created_at: string;
}

export interface CandidateAttemptDetail {
  attempt: CandidateAttemptSummary;
  answers: AttemptAnswerItem[];
  proctoring_counts: Record<string, number>;
  shuffle_seed: number | null;
  time_extensions: TimeExtension[];
  flags: AttemptFlag[];
}

export interface ProctoringEvent {
  id: string;
  event_type: ProctoringEventType;
  occurred_at: string;
  created_at: string;
  details: Record<string, unknown>;
}

export interface ProctoringEventInput {
  id: string;
  event_type: ProctoringEventType;
  occurred_at: string;
  details: Record<string, unknown>;
}

export interface GroupAnalytics {
  group_id: string;
  as_of: string;
  graded_attempts: number;
  max_points: number;
  pass_threshold_percent: number | null;
  pass_rate: number | null;
  score: {
    mean: number | null;
    median: number | null;
    stddev: number | null;
    min: number | null;
    max: number | null;
  };
  distribution: {
    bucket_start_percent: number;
    bucket_end_percent: number;
    count: number;
  }[];
  items: {
    question_id: string;
    position: number;
    type: QuestionType;
    points: number;
    p_value: number | null;
    discrimination_index: number | null;
  }[];
}

export interface MonitorRow {
  candidate_id: string;
  candidate_full_name: string;
  candidate_email: string;
  pii_masked: boolean;
  section_id: string | null;
  section_title: string | null;
  attempt_id: string | null;
  status: MonitorStatus;
  deadline_at: string | null;
  remaining_seconds: number | null;
  extension_minutes: number;
  last_heartbeat_at: string | null;
  is_online: boolean;
  violation_count: number;
  flags_count: number;
}

export interface MonitorResponse {
  data: MonitorRow[];
  meta: PageMeta;
  server_now: string;
}

export interface ExamAttempt {
  id: string;
  section_id: string;
  status: AttemptStatus;
  started_at: string;
  deadline_at: string;
  extension_minutes: number;
  submitted_at: string | null;
  last_client_seq: number;
  server_now: string;
}

export interface ExamQuestionOption {
  id: string;
  position: number;
  body: string;
}

export interface VisibleTestCase {
  position: number;
  input: string;
  expected_output: string;
}

export interface ExamAnswerState {
  selected_option_id: string | null;
  answer_text: string | null;
  source_code: string | null;
  client_seq: number;
  is_marked_for_review: boolean;
}

export interface ExamQuestion {
  question_id: string;
  position: number;
  type: QuestionType;
  body: string;
  points: number;
  options: ExamQuestionOption[];
  code_language: CodeLanguage | null;
  starter_code: string | null;
  visible_test_cases: VisibleTestCase[];
  answer: ExamAnswerState | null;
}

export interface AttemptQuestionsResponse {
  attempt: ExamAttempt;
  questions: ExamQuestion[];
}

export interface PortalSection {
  section_id: string;
  position: number;
  title: string;
  category_code: string | null;
  category_name: string | null;
  questions_count: number;
  duration_minutes: number | null;
  effective_duration_seconds: number | null;
  can_start: boolean;
  blocked_reason:
    | 'EXAM_NOT_OPEN'
    | 'EXAM_CLOSED'
    | 'EXAM_LATEST_START_PASSED'
    | 'EXAM_SECTION_LOCKED'
    | 'EXAM_AGREEMENT_REQUIRED'
    | 'ATTEMPT_ALREADY_SUBMITTED'
    | null;
  attempt: ExamAttempt | null;
}

export interface ExamResult {
  score_points: number;
  max_points: number;
  pass_threshold_percent: number | null;
  is_passed: boolean | null;
  is_final: boolean;
}

export interface PortalExam {
  group_id: string;
  name: string;
  division_name: string;
  start_at: string | null;
  end_at: string | null;
  latest_start_at: string | null;
  phase: GroupPhase;
  proctoring_level: ProctoringLevel;
  agreement: {
    rules_version_hash: string;
    accepted_at: string | null;
  };
  sections: PortalSection[];
  result: ExamResult | null;
}

export interface PortalExamsResponse {
  data: PortalExam[];
  server_now: string;
}

export interface PortalMe {
  candidate_id: string;
  full_name: string;
  email: string;
  session_expires_at: string;
}

export interface PortalRules {
  group_id: string;
  rules_template_version: string;
  rules_version_hash: string;
  rules_text: string;
  proctoring_level: ProctoringLevel;
  violation_threshold: number | null;
  violation_action: ViolationAction;
  accepted_at: string | null;
}

export interface AgreementAcceptance {
  group_id: string;
  rules_version_hash: string;
  accepted_at: string | null;
}

export interface Heartbeat {
  attempt_id: string;
  status: AttemptStatus;
  deadline_at: string;
  extension_minutes: number;
  server_now: string;
}

export interface SaveAnswerResponse {
  question_id: string;
  client_seq: number;
  applied: boolean;
  updated_at: string;
}

export interface CodeRunResult {
  position: number;
  verdict: CodeVerdict;
  stdout_preview: string;
  stderr_preview: string;
  duration_ms: number;
}

export interface CodeRun {
  id: string;
  status: CodeRunStatus;
  passed_count: number;
  total_count: number;
  results: CodeRunResult[];
  created_at: string;
  finished_at: string | null;
}

export interface ScoreResponse {
  answer: AttemptAnswerItem;
  attempt: CandidateAttemptSummary;
}

export interface ExtendAttemptResponse {
  extension: TimeExtension;
  deadline_at: string;
  extension_minutes: number;
}

export interface ExtendGroupResponse {
  minutes: number;
  extended_ids: string[];
  skipped_ids: string[];
}

export interface WebhookResponse {
  id: string;
  status: 'PENDING';
}

export interface AddIdsResponse {
  added_ids: string[];
  already_member_ids: string[];
}
