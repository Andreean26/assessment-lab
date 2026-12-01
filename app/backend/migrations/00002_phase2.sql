-- +goose Up

-- Phase 2 schema: exam categories, ordered group sections, candidate portal
-- attempts/answers, supervision tables, and the transactional outbox.
--
-- Assumes 00001_init.sql provides the V1 schema from the specification:
-- set_updated_at(), prevent_audit_log_mutation(), and the tables users,
-- divisions, candidates, questions, question_options, assessment_groups,
-- group_candidates, group_questions, and audit_logs.

-- ---------------------------------------------------------------------------
-- 5.7.21 categories
-- ---------------------------------------------------------------------------

CREATE TABLE categories (
  id UUID PRIMARY KEY,
  code TEXT NOT NULL,
  name TEXT NOT NULL,
  status TEXT NOT NULL DEFAULT 'ACTIVE',
  created_by UUID REFERENCES users(id) ON DELETE RESTRICT,
  updated_by UUID REFERENCES users(id) ON DELETE RESTRICT,
  created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  CONSTRAINT uq_categories_code UNIQUE (code),
  CONSTRAINT chk_categories_code_format CHECK (code ~ '^[A-Z][A-Z0-9_]{1,29}$'),
  CONSTRAINT chk_categories_name_len CHECK (char_length(btrim(name)) BETWEEN 2 AND 100),
  CONSTRAINT chk_categories_status CHECK (status IN ('ACTIVE', 'INACTIVE'))
);

CREATE TRIGGER trg_categories_set_updated_at
BEFORE UPDATE ON categories
FOR EACH ROW EXECUTE FUNCTION set_updated_at();

-- TECH and PSIKOTES are seeded here (not only by the seed subcommand) so a
-- fresh deployment can create sections immediately. Fixed UUIDv7-shaped
-- identifiers keep the seed idempotent.
INSERT INTO categories (id, code, name, status) VALUES
  ('01929b10-0000-7000-8000-00000000ca01', 'TECH', 'Tech', 'ACTIVE'),
  ('01929b10-0000-7000-8000-00000000ca02', 'PSIKOTES', 'Psikotes', 'ACTIVE')
ON CONFLICT DO NOTHING;

-- ---------------------------------------------------------------------------
-- 5.7.22 group_sections
-- ---------------------------------------------------------------------------

CREATE TABLE group_sections (
  id UUID PRIMARY KEY,
  group_id UUID NOT NULL REFERENCES assessment_groups(id) ON DELETE CASCADE,
  position INTEGER NOT NULL,
  title TEXT NOT NULL,
  category_id UUID REFERENCES categories(id) ON DELETE RESTRICT,
  duration_minutes INTEGER,
  is_shuffled BOOLEAN NOT NULL DEFAULT FALSE,
  created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  CONSTRAINT uq_group_sections_id_group UNIQUE (id, group_id),
  CONSTRAINT uq_group_sections_position UNIQUE (group_id, position) DEFERRABLE INITIALLY DEFERRED,
  CONSTRAINT chk_group_sections_position CHECK (position BETWEEN 1 AND 10),
  CONSTRAINT chk_group_sections_title_len CHECK (char_length(btrim(title)) BETWEEN 1 AND 100),
  CONSTRAINT chk_group_sections_duration_range CHECK (
    duration_minutes IS NULL OR duration_minutes BETWEEN 5 AND 600
  )
);

CREATE INDEX idx_group_sections_category_id ON group_sections (category_id);

CREATE TRIGGER trg_group_sections_set_updated_at
BEFORE UPDATE ON group_sections
FOR EACH ROW EXECUTE FUNCTION set_updated_at();

-- Every pre-existing group gets one default section whose identifier reuses
-- the group identifier; the API creates the same row for new groups.
INSERT INTO group_sections (id, group_id, position, title)
SELECT id, id, 1, 'Bagian 1' FROM assessment_groups
ON CONFLICT DO NOTHING;

-- ---------------------------------------------------------------------------
-- 5.7.11 assessment_groups, Phase 2 extension
-- ---------------------------------------------------------------------------

ALTER TABLE assessment_groups
  ADD COLUMN IF NOT EXISTS duration_minutes INTEGER,
  ADD COLUMN IF NOT EXISTS pass_threshold_percent SMALLINT,
  ADD COLUMN IF NOT EXISTS score_visibility TEXT NOT NULL DEFAULT 'NEVER',
  ADD COLUMN IF NOT EXISTS latest_start_at TIMESTAMPTZ,
  ADD COLUMN IF NOT EXISTS proctoring_level TEXT NOT NULL DEFAULT 'STANDARD',
  ADD COLUMN IF NOT EXISTS violation_threshold SMALLINT,
  ADD COLUMN IF NOT EXISTS violation_action TEXT NOT NULL DEFAULT 'FLAG_ONLY';

ALTER TABLE assessment_groups
  DROP CONSTRAINT IF EXISTS chk_assessment_groups_duration_range,
  DROP CONSTRAINT IF EXISTS chk_assessment_groups_pass_threshold,
  DROP CONSTRAINT IF EXISTS chk_assessment_groups_score_visibility,
  DROP CONSTRAINT IF EXISTS chk_assessment_groups_latest_start,
  DROP CONSTRAINT IF EXISTS chk_assessment_groups_proctoring_level,
  DROP CONSTRAINT IF EXISTS chk_assessment_groups_violation_threshold,
  DROP CONSTRAINT IF EXISTS chk_assessment_groups_violation_action;

ALTER TABLE assessment_groups
  ADD CONSTRAINT chk_assessment_groups_duration_range CHECK (
    duration_minutes IS NULL OR duration_minutes BETWEEN 5 AND 600
  ),
  ADD CONSTRAINT chk_assessment_groups_pass_threshold CHECK (
    pass_threshold_percent IS NULL OR pass_threshold_percent BETWEEN 1 AND 100
  ),
  ADD CONSTRAINT chk_assessment_groups_score_visibility CHECK (
    score_visibility IN ('NEVER', 'AFTER_SUBMIT', 'AFTER_GRADED')
  ),
  ADD CONSTRAINT chk_assessment_groups_latest_start CHECK (
    latest_start_at IS NULL OR
    (start_at IS NOT NULL AND end_at IS NOT NULL AND latest_start_at > start_at AND latest_start_at < end_at)
  ),
  ADD CONSTRAINT chk_assessment_groups_proctoring_level CHECK (
    proctoring_level IN ('BASIC', 'STANDARD', 'STRICT')
  ),
  ADD CONSTRAINT chk_assessment_groups_violation_threshold CHECK (
    violation_threshold IS NULL OR violation_threshold BETWEEN 1 AND 50
  ),
  ADD CONSTRAINT chk_assessment_groups_violation_action CHECK (
    violation_action IN ('FLAG_ONLY', 'AUTO_SUBMIT')
    AND (violation_action = 'FLAG_ONLY' OR violation_threshold IS NOT NULL)
  );

-- ---------------------------------------------------------------------------
-- 5.7.23 exam_agreements
-- ---------------------------------------------------------------------------

CREATE TABLE exam_agreements (
  id UUID PRIMARY KEY,
  group_id UUID NOT NULL,
  candidate_id UUID NOT NULL,
  rules_version_hash TEXT NOT NULL,
  accepted_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  ip_address TEXT,
  user_agent TEXT,
  created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  CONSTRAINT fk_exam_agreements_member FOREIGN KEY (group_id, candidate_id)
    REFERENCES group_candidates (group_id, candidate_id) ON DELETE CASCADE,
  CONSTRAINT uq_exam_agreements_member_rules UNIQUE (group_id, candidate_id, rules_version_hash),
  CONSTRAINT chk_exam_agreements_hash_format CHECK (rules_version_hash ~ '^[0-9a-f]{64}$'),
  CONSTRAINT chk_exam_agreements_ip_len CHECK (ip_address IS NULL OR char_length(ip_address) <= 64),
  CONSTRAINT chk_exam_agreements_ua_len CHECK (user_agent IS NULL OR char_length(user_agent) <= 512)
);

CREATE TRIGGER trg_exam_agreements_set_updated_at
BEFORE UPDATE ON exam_agreements
FOR EACH ROW EXECUTE FUNCTION set_updated_at();

-- ---------------------------------------------------------------------------
-- 5.7.16 candidate_attempts
-- ---------------------------------------------------------------------------

CREATE TABLE candidate_attempts (
  id UUID PRIMARY KEY,
  group_id UUID NOT NULL,
  section_id UUID NOT NULL,
  candidate_id UUID NOT NULL,
  status TEXT NOT NULL DEFAULT 'IN_PROGRESS',
  is_auto_submitted BOOLEAN NOT NULL DEFAULT false,
  started_at TIMESTAMPTZ NOT NULL,
  deadline_at TIMESTAMPTZ NOT NULL,
  extension_minutes INTEGER NOT NULL DEFAULT 0,
  submitted_at TIMESTAMPTZ,
  graded_at TIMESTAMPTZ,
  score_points INTEGER,
  max_points INTEGER NOT NULL,
  shuffle_seed BIGINT,
  active_session_id UUID,
  last_heartbeat_at TIMESTAMPTZ,
  version INTEGER NOT NULL DEFAULT 1,
  result_notified_at TIMESTAMPTZ,
  result_notified_points INTEGER,
  result_notified_passed BOOLEAN,
  ip_address TEXT,
  user_agent TEXT,
  created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  CONSTRAINT fk_candidate_attempts_member FOREIGN KEY (group_id, candidate_id)
    REFERENCES group_candidates (group_id, candidate_id) ON DELETE RESTRICT,
  CONSTRAINT fk_candidate_attempts_section FOREIGN KEY (section_id, group_id)
    REFERENCES group_sections (id, group_id) ON DELETE RESTRICT,
  CONSTRAINT uq_candidate_attempts_section_member UNIQUE (section_id, candidate_id),
  CONSTRAINT uq_candidate_attempts_id_group UNIQUE (id, group_id),
  CONSTRAINT chk_candidate_attempts_status CHECK (status IN ('IN_PROGRESS', 'SUBMITTED', 'AUTO_SUBMITTED', 'GRADED')),
  CONSTRAINT chk_candidate_attempts_auto_submitted_state CHECK (
    CASE status
      WHEN 'AUTO_SUBMITTED' THEN is_auto_submitted
      WHEN 'GRADED' THEN true
      ELSE NOT is_auto_submitted
    END
  ),
  CONSTRAINT chk_candidate_attempts_extension_range CHECK (extension_minutes BETWEEN 0 AND 600),
  CONSTRAINT chk_candidate_attempts_deadline_order CHECK (deadline_at >= started_at),
  CONSTRAINT chk_candidate_attempts_submitted_state CHECK ((status = 'IN_PROGRESS') = (submitted_at IS NULL)),
  CONSTRAINT chk_candidate_attempts_graded_state CHECK ((status = 'GRADED') = (graded_at IS NOT NULL)),
  CONSTRAINT chk_candidate_attempts_score_range CHECK (
    max_points >= 1 AND (score_points IS NULL OR score_points BETWEEN 0 AND max_points)
  ),
  CONSTRAINT chk_candidate_attempts_version_pos CHECK (version >= 1),
  CONSTRAINT chk_candidate_attempts_result_notified_state CHECK (
    result_notified_at IS NOT NULL OR (result_notified_points IS NULL AND result_notified_passed IS NULL)
  ),
  CONSTRAINT chk_candidate_attempts_heartbeat_session CHECK (
    last_heartbeat_at IS NULL OR active_session_id IS NOT NULL
  ),
  CONSTRAINT chk_candidate_attempts_ip_len CHECK (ip_address IS NULL OR char_length(ip_address) <= 64),
  CONSTRAINT chk_candidate_attempts_ua_len CHECK (user_agent IS NULL OR char_length(user_agent) <= 512)
);

CREATE INDEX idx_candidate_attempts_open_deadline ON candidate_attempts (deadline_at) WHERE status = 'IN_PROGRESS';
CREATE INDEX idx_candidate_attempts_group_heartbeat ON candidate_attempts (group_id, last_heartbeat_at) WHERE status = 'IN_PROGRESS';
CREATE INDEX idx_candidate_attempts_member ON candidate_attempts (group_id, candidate_id);

CREATE TRIGGER trg_candidate_attempts_set_updated_at
BEFORE UPDATE ON candidate_attempts
FOR EACH ROW EXECUTE FUNCTION set_updated_at();

-- ---------------------------------------------------------------------------
-- 5.7.17 candidate_answers
-- ---------------------------------------------------------------------------

CREATE TABLE candidate_answers (
  attempt_id UUID NOT NULL,
  group_id UUID NOT NULL,
  question_id UUID NOT NULL,
  selected_option_id UUID,
  answer_text TEXT,
  client_seq BIGINT NOT NULL,
  is_marked_for_review BOOLEAN NOT NULL DEFAULT FALSE,
  points_awarded INTEGER,
  feedback TEXT,
  scored_by UUID REFERENCES users(id) ON DELETE RESTRICT,
  scored_at TIMESTAMPTZ,
  created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  PRIMARY KEY (attempt_id, question_id),
  CONSTRAINT fk_candidate_answers_attempt FOREIGN KEY (attempt_id, group_id)
    REFERENCES candidate_attempts (id, group_id) ON DELETE RESTRICT,
  CONSTRAINT fk_candidate_answers_group_question FOREIGN KEY (group_id, question_id)
    REFERENCES group_questions (group_id, question_id) ON DELETE RESTRICT,
  CONSTRAINT chk_candidate_answers_one_kind CHECK (num_nonnulls(selected_option_id, answer_text) <= 1),
  CONSTRAINT chk_candidate_answers_text_len CHECK (answer_text IS NULL OR char_length(answer_text) <= 20000),
  CONSTRAINT chk_candidate_answers_client_seq CHECK (client_seq >= 0),
  CONSTRAINT chk_candidate_answers_points_range CHECK (points_awarded IS NULL OR points_awarded BETWEEN 0 AND 100),
  CONSTRAINT chk_candidate_answers_scored_state CHECK ((points_awarded IS NULL) = (scored_at IS NULL)),
  CONSTRAINT chk_candidate_answers_feedback_len CHECK (feedback IS NULL OR char_length(feedback) <= 2000)
);

CREATE INDEX idx_candidate_answers_group_question ON candidate_answers (group_id, question_id);
CREATE INDEX idx_candidate_answers_unscored ON candidate_answers (attempt_id) WHERE points_awarded IS NULL;

CREATE TRIGGER trg_candidate_answers_set_updated_at
BEFORE UPDATE ON candidate_answers
FOR EACH ROW EXECUTE FUNCTION set_updated_at();

-- Answers freeze once the attempt leaves IN_PROGRESS. The Phase 3 migration
-- replaces this function to also cover candidate_answers.source_code.
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION prevent_submitted_answer_change()
RETURNS TRIGGER
LANGUAGE plpgsql
AS $$
DECLARE
  v_status TEXT;
BEGIN
  SELECT status INTO v_status
  FROM candidate_attempts
  WHERE id = CASE WHEN TG_OP = 'DELETE' THEN OLD.attempt_id ELSE NEW.attempt_id END;

  IF v_status IS NULL OR v_status = 'IN_PROGRESS' THEN
    IF TG_OP = 'DELETE' THEN
      RETURN OLD;
    END IF;
    RETURN NEW;
  END IF;

  IF TG_OP = 'DELETE' THEN
    RAISE EXCEPTION 'candidate_answers of a % attempt are immutable: DELETE is not allowed', v_status
      USING ERRCODE = '55000';
  ELSIF TG_OP = 'INSERT' THEN
    -- Finalize may still add an empty zero-point row for an unanswered question.
    IF NEW.selected_option_id IS NOT NULL OR NEW.answer_text IS NOT NULL
       OR NEW.is_marked_for_review THEN
      RAISE EXCEPTION 'candidate_answers of a % attempt are immutable: INSERT with an answer is not allowed', v_status
        USING ERRCODE = '55000';
    END IF;
  ELSIF NEW.attempt_id IS DISTINCT FROM OLD.attempt_id
     OR NEW.group_id IS DISTINCT FROM OLD.group_id
     OR NEW.question_id IS DISTINCT FROM OLD.question_id
     OR NEW.selected_option_id IS DISTINCT FROM OLD.selected_option_id
     OR NEW.client_seq IS DISTINCT FROM OLD.client_seq
     OR NEW.is_marked_for_review IS DISTINCT FROM OLD.is_marked_for_review
     -- Anonymize may only clear written content to NULL.
     OR (NEW.answer_text IS NOT NULL AND NEW.answer_text IS DISTINCT FROM OLD.answer_text) THEN
    RAISE EXCEPTION 'candidate_answers of a % attempt are immutable: only scoring columns may change', v_status
      USING ERRCODE = '55000';
  END IF;
  RETURN NEW;
END;
$$;
-- +goose StatementEnd

CREATE TRIGGER trg_candidate_answers_immutable_after_submit
BEFORE INSERT OR UPDATE OR DELETE ON candidate_answers
FOR EACH ROW EXECUTE FUNCTION prevent_submitted_answer_change();

-- ---------------------------------------------------------------------------
-- 5.7.12 group_candidates has no Phase 2 column additions; the attempt and
-- agreement foreign keys above reference its existing composite primary key.
-- ---------------------------------------------------------------------------

-- ---------------------------------------------------------------------------
-- 5.7.7 questions, Phase 2 extension (WEIGHTED_CHOICE; CODING arrives with the
-- Phase 3 language/test-case columns in 00003).
-- ---------------------------------------------------------------------------

ALTER TABLE questions DROP CONSTRAINT IF EXISTS chk_questions_type;
ALTER TABLE questions
  ADD CONSTRAINT chk_questions_type CHECK (
    type IN ('MULTIPLE_CHOICE', 'ESSAY', 'CODING', 'WEIGHTED_CHOICE')
  );

-- ---------------------------------------------------------------------------
-- 5.7.8 question_options, Phase 2 extension
-- ---------------------------------------------------------------------------

ALTER TABLE question_options ADD COLUMN IF NOT EXISTS weight SMALLINT;
ALTER TABLE question_options DROP CONSTRAINT IF EXISTS chk_question_options_weight;
ALTER TABLE question_options
  ADD CONSTRAINT chk_question_options_weight CHECK (
    weight IS NULL OR (weight BETWEEN 0 AND 100 AND is_correct = FALSE)
  );

-- ---------------------------------------------------------------------------
-- 5.7.13 group_questions, Phase 2 extension
-- ---------------------------------------------------------------------------

ALTER TABLE group_questions ADD COLUMN IF NOT EXISTS section_id UUID;

-- Every existing group question moves to the group's default section, whose
-- identifier equals the group identifier (backfilled above).
UPDATE group_questions SET section_id = group_id WHERE section_id IS NULL;

ALTER TABLE group_questions ALTER COLUMN section_id SET NOT NULL;

ALTER TABLE group_questions DROP CONSTRAINT IF EXISTS fk_group_questions_section;
ALTER TABLE group_questions
  ADD CONSTRAINT fk_group_questions_section FOREIGN KEY (section_id, group_id)
    REFERENCES group_sections (id, group_id) ON DELETE RESTRICT;

CREATE INDEX idx_group_questions_section_id ON group_questions (section_id, position);

-- ---------------------------------------------------------------------------
-- 5.7.24 attempt_time_extensions
-- ---------------------------------------------------------------------------

CREATE TABLE attempt_time_extensions (
  id UUID PRIMARY KEY,
  attempt_id UUID NOT NULL REFERENCES candidate_attempts(id) ON DELETE RESTRICT,
  minutes INTEGER NOT NULL,
  reason TEXT NOT NULL,
  created_by UUID NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
  created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  CONSTRAINT chk_attempt_time_extensions_minutes CHECK (minutes BETWEEN 1 AND 120),
  CONSTRAINT chk_attempt_time_extensions_reason_len CHECK (char_length(btrim(reason)) BETWEEN 5 AND 500)
);

CREATE INDEX idx_attempt_time_extensions_attempt ON attempt_time_extensions (attempt_id, created_at);

CREATE TRIGGER trg_attempt_time_extensions_set_updated_at
BEFORE UPDATE ON attempt_time_extensions
FOR EACH ROW EXECUTE FUNCTION set_updated_at();

-- ---------------------------------------------------------------------------
-- 5.7.25 attempt_flags
-- ---------------------------------------------------------------------------

CREATE TABLE attempt_flags (
  id UUID PRIMARY KEY,
  attempt_id UUID NOT NULL REFERENCES candidate_attempts(id) ON DELETE RESTRICT,
  source TEXT NOT NULL,
  reason TEXT NOT NULL,
  created_by UUID REFERENCES users(id) ON DELETE RESTRICT,
  created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  CONSTRAINT chk_attempt_flags_source CHECK (source IN ('ADMIN', 'SYSTEM')),
  CONSTRAINT chk_attempt_flags_actor CHECK ((source = 'ADMIN') = (created_by IS NOT NULL)),
  CONSTRAINT chk_attempt_flags_reason_len CHECK (char_length(btrim(reason)) BETWEEN 5 AND 500)
);

CREATE INDEX idx_attempt_flags_attempt ON attempt_flags (attempt_id, created_at);
CREATE UNIQUE INDEX uq_attempt_flags_one_system ON attempt_flags (attempt_id) WHERE source = 'SYSTEM';

CREATE TRIGGER trg_attempt_flags_set_updated_at
BEFORE UPDATE ON attempt_flags
FOR EACH ROW EXECUTE FUNCTION set_updated_at();

-- ---------------------------------------------------------------------------
-- 5.7.15 outbox_messages
-- ---------------------------------------------------------------------------

CREATE TABLE outbox_messages (
  id UUID PRIMARY KEY,
  topic TEXT NOT NULL,
  aggregate_type TEXT NOT NULL,
  aggregate_id TEXT NOT NULL,
  payload JSONB NOT NULL,
  status TEXT NOT NULL DEFAULT 'PENDING',
  attempt_count INTEGER NOT NULL DEFAULT 0,
  available_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  locked_until TIMESTAMPTZ,
  last_error TEXT,
  sent_at TIMESTAMPTZ,
  created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  CONSTRAINT chk_outbox_messages_topic CHECK (topic IN ('HRIS_RESULTS_WEBHOOK', 'EXAM_RESULT_EMAIL')),
  CONSTRAINT chk_outbox_messages_status CHECK (status IN ('PENDING', 'PROCESSING', 'SENT', 'DEAD')),
  CONSTRAINT chk_outbox_messages_aggregate_len CHECK (
    char_length(btrim(aggregate_type)) BETWEEN 2 AND 64 AND char_length(btrim(aggregate_id)) BETWEEN 1 AND 128
  ),
  CONSTRAINT chk_outbox_messages_payload_obj CHECK (jsonb_typeof(payload) = 'object'),
  CONSTRAINT chk_outbox_messages_attempt_count CHECK (attempt_count >= 0),
  CONSTRAINT chk_outbox_messages_lease_state CHECK ((status = 'PROCESSING') = (locked_until IS NOT NULL)),
  CONSTRAINT chk_outbox_messages_sent_state CHECK ((status = 'SENT') = (sent_at IS NOT NULL)),
  CONSTRAINT chk_outbox_messages_error_len CHECK (last_error IS NULL OR char_length(last_error) <= 2000)
);

CREATE INDEX idx_outbox_messages_due ON outbox_messages (available_at) WHERE status = 'PENDING';
CREATE INDEX idx_outbox_messages_lease ON outbox_messages (locked_until) WHERE status = 'PROCESSING';
CREATE INDEX idx_outbox_messages_aggregate ON outbox_messages (aggregate_type, aggregate_id, created_at DESC);
CREATE INDEX idx_outbox_messages_finished ON outbox_messages (updated_at) WHERE status IN ('SENT', 'DEAD');

CREATE TRIGGER trg_outbox_messages_set_updated_at
BEFORE UPDATE ON outbox_messages
FOR EACH ROW EXECUTE FUNCTION set_updated_at();

-- ---------------------------------------------------------------------------
-- 5.7.6 candidates, Phase 2 portal binding
-- ---------------------------------------------------------------------------

ALTER TABLE candidates
  ADD COLUMN IF NOT EXISTS google_sub TEXT,
  ADD COLUMN IF NOT EXISTS last_login_at TIMESTAMPTZ;

ALTER TABLE candidates
  DROP CONSTRAINT IF EXISTS uq_candidates_google_sub,
  DROP CONSTRAINT IF EXISTS chk_candidates_google_sub_len,
  DROP CONSTRAINT IF EXISTS chk_candidates_anonymized_unbound;

ALTER TABLE candidates
  ADD CONSTRAINT uq_candidates_google_sub UNIQUE (google_sub),
  ADD CONSTRAINT chk_candidates_google_sub_len CHECK (
    google_sub IS NULL OR char_length(google_sub) BETWEEN 1 AND 255
  ),
  ADD CONSTRAINT chk_candidates_anonymized_unbound CHECK (
    anonymized_at IS NULL OR (google_sub IS NULL AND last_login_at IS NULL)
  );

-- +goose Down

DROP TABLE IF EXISTS outbox_messages;
DROP TABLE IF EXISTS attempt_flags;
DROP TABLE IF EXISTS attempt_time_extensions;

DROP TRIGGER IF EXISTS trg_candidate_answers_immutable_after_submit ON candidate_answers;
DROP FUNCTION IF EXISTS prevent_submitted_answer_change();
DROP TABLE IF EXISTS candidate_answers;
DROP TABLE IF EXISTS candidate_attempts;
DROP TABLE IF EXISTS exam_agreements;

ALTER TABLE group_questions DROP CONSTRAINT IF EXISTS fk_group_questions_section;
DROP INDEX IF EXISTS idx_group_questions_section_id;
ALTER TABLE group_questions DROP COLUMN IF EXISTS section_id;

ALTER TABLE question_options DROP CONSTRAINT IF EXISTS chk_question_options_weight;
ALTER TABLE question_options DROP COLUMN IF EXISTS weight;

ALTER TABLE questions DROP CONSTRAINT IF EXISTS chk_questions_type;
ALTER TABLE questions
  ADD CONSTRAINT chk_questions_type CHECK (type IN ('MULTIPLE_CHOICE', 'ESSAY'));

ALTER TABLE candidates DROP CONSTRAINT IF EXISTS chk_candidates_anonymized_unbound;
ALTER TABLE candidates DROP CONSTRAINT IF EXISTS chk_candidates_google_sub_len;
ALTER TABLE candidates DROP CONSTRAINT IF EXISTS uq_candidates_google_sub;
ALTER TABLE candidates DROP COLUMN IF EXISTS last_login_at;
ALTER TABLE candidates DROP COLUMN IF EXISTS google_sub;

ALTER TABLE assessment_groups DROP CONSTRAINT IF EXISTS chk_assessment_groups_violation_action;
ALTER TABLE assessment_groups DROP CONSTRAINT IF EXISTS chk_assessment_groups_violation_threshold;
ALTER TABLE assessment_groups DROP CONSTRAINT IF EXISTS chk_assessment_groups_proctoring_level;
ALTER TABLE assessment_groups DROP CONSTRAINT IF EXISTS chk_assessment_groups_latest_start;
ALTER TABLE assessment_groups DROP CONSTRAINT IF EXISTS chk_assessment_groups_score_visibility;
ALTER TABLE assessment_groups DROP CONSTRAINT IF EXISTS chk_assessment_groups_pass_threshold;
ALTER TABLE assessment_groups DROP CONSTRAINT IF EXISTS chk_assessment_groups_duration_range;
ALTER TABLE assessment_groups
  DROP COLUMN IF EXISTS violation_action,
  DROP COLUMN IF EXISTS violation_threshold,
  DROP COLUMN IF EXISTS proctoring_level,
  DROP COLUMN IF EXISTS latest_start_at,
  DROP COLUMN IF EXISTS score_visibility,
  DROP COLUMN IF EXISTS pass_threshold_percent,
  DROP COLUMN IF EXISTS duration_minutes;

DROP TABLE IF EXISTS group_sections;
DROP TABLE IF EXISTS categories;
