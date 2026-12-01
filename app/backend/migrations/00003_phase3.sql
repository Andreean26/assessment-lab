-- +goose Up

-- Phase 3 schema: coding test cases and submissions, partitioned browser
-- proctoring signals, and monthly partitioning of audit_logs.

-- ---------------------------------------------------------------------------
-- Partition helpers (used by the migration and by the partition worker).
-- SECURITY DEFINER lets the application role create/drop partitions without
-- DDL rights. search_path is fixed to public, pg_temp so callers cannot
-- redirect the unqualified table names.
-- ---------------------------------------------------------------------------

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION ensure_monthly_partitions(
  p_parent TEXT,
  p_from TIMESTAMPTZ,
  p_months_ahead INTEGER
)
RETURNS INTEGER
LANGUAGE plpgsql
SECURITY DEFINER
SET search_path = public, pg_temp
AS $$
DECLARE
  v_month TIMESTAMP := date_trunc('month', p_from AT TIME ZONE 'UTC');
  v_last TIMESTAMP := date_trunc('month', NOW() AT TIME ZONE 'UTC') + make_interval(months => p_months_ahead);
  v_name TEXT;
  v_created INTEGER := 0;
BEGIN
  IF p_parent IS NULL OR p_parent !~ '^[a-z_][a-z0-9_]*$' THEN
    RAISE EXCEPTION 'invalid partition parent: %', p_parent USING ERRCODE = '22023';
  END IF;
  IF p_months_ahead < 0 OR p_months_ahead > 24 THEN
    RAISE EXCEPTION 'p_months_ahead must be between 0 and 24' USING ERRCODE = '22023';
  END IF;

  IF to_regclass(p_parent || '_default') IS NULL THEN
    EXECUTE format('CREATE TABLE %I PARTITION OF %I DEFAULT', p_parent || '_default', p_parent);
    v_created := v_created + 1;
  END IF;

  WHILE v_month <= v_last LOOP
    v_name := p_parent || '_' || to_char(v_month, 'YYYY_MM');
    IF to_regclass(v_name) IS NULL THEN
      EXECUTE format(
        'CREATE TABLE %I PARTITION OF %I FOR VALUES FROM (%L) TO (%L)',
        v_name,
        p_parent,
        to_char(v_month, 'YYYY-MM-DD') || ' 00:00:00+00',
        to_char(v_month + INTERVAL '1 month', 'YYYY-MM-DD') || ' 00:00:00+00'
      );
      v_created := v_created + 1;
    END IF;
    v_month := v_month + INTERVAL '1 month';
  END LOOP;

  RETURN v_created;
END;
$$;
-- +goose StatementEnd

-- Only proctoring_events may be pruned, and only partitions strictly older
-- than the retention window. audit_logs partitions can never be dropped by
-- the application (they are archived by an operator after five years).
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION drop_expired_partitions(p_parent TEXT)
RETURNS INTEGER
LANGUAGE plpgsql
SECURITY DEFINER
SET search_path = public, pg_temp
AS $$
DECLARE
  v_cutoff TEXT;
  v_rec RECORD;
  v_suffix TEXT;
  v_dropped INTEGER := 0;
BEGIN
  IF p_parent IS DISTINCT FROM 'proctoring_events' THEN
    RAISE EXCEPTION 'drop_expired_partitions is restricted to proctoring_events'
      USING ERRCODE = '42501';
  END IF;

  v_cutoff := to_char(date_trunc('month', NOW() AT TIME ZONE 'UTC') - INTERVAL '12 months', 'YYYY_MM');

  FOR v_rec IN
    SELECT c.relname
    FROM pg_inherits i
    JOIN pg_class c ON c.oid = i.inhrelid
    JOIN pg_class p ON p.oid = i.inhparent
    JOIN pg_namespace n ON n.oid = p.relnamespace
    WHERE p.relname = p_parent
      AND n.nspname = current_schema()
      AND c.relname ~ ('^' || p_parent || '_[0-9]{4}_[0-9]{2}$')
  LOOP
    v_suffix := substring(v_rec.relname FROM char_length(p_parent) + 2);
    IF v_suffix < v_cutoff THEN
      EXECUTE format('DROP TABLE %I', v_rec.relname);
      v_dropped := v_dropped + 1;
    END IF;
  END LOOP;

  RETURN v_dropped;
END;
$$;
-- +goose StatementEnd

COMMENT ON FUNCTION ensure_monthly_partitions(TEXT, TIMESTAMPTZ, INTEGER)
IS 'Creates the DEFAULT partition plus one UTC monthly partition per month from p_from through the current month + p_months_ahead.';
COMMENT ON FUNCTION drop_expired_partitions(TEXT)
IS 'Drops proctoring_events monthly partitions strictly older than 12 months. Never touches audit_logs or the DEFAULT partition.';

-- ---------------------------------------------------------------------------
-- 5.7.14 audit_logs: convert to monthly range partitions in one transaction.
-- The rename takes ACCESS EXCLUSIVE until commit, so no audit insert can be
-- lost between the copy and the swap.
-- ---------------------------------------------------------------------------

ALTER TABLE audit_logs RENAME TO audit_logs_v1;
ALTER TABLE audit_logs_v1 RENAME CONSTRAINT audit_logs_pkey TO audit_logs_v1_pkey;

DROP INDEX idx_audit_logs_created_at;
DROP INDEX idx_audit_logs_entity;
DROP INDEX idx_audit_logs_actor_action;

CREATE TABLE audit_logs (
  id UUID NOT NULL,
  actor_user_id UUID REFERENCES users(id) ON DELETE RESTRICT,
  action TEXT NOT NULL,
  entity_type TEXT NOT NULL,
  entity_id TEXT NOT NULL,
  changes JSONB NOT NULL DEFAULT '{}'::jsonb,
  request_id TEXT NOT NULL,
  ip_address TEXT,
  user_agent TEXT,
  created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  PRIMARY KEY (id, created_at),
  CONSTRAINT chk_audit_logs_action_len CHECK (char_length(btrim(action)) BETWEEN 3 AND 64),
  CONSTRAINT chk_audit_logs_entity_type_len CHECK (char_length(btrim(entity_type)) BETWEEN 2 AND 64),
  CONSTRAINT chk_audit_logs_entity_id_len CHECK (char_length(btrim(entity_id)) BETWEEN 1 AND 128),
  CONSTRAINT chk_audit_logs_changes_obj CHECK (jsonb_typeof(changes) = 'object'),
  CONSTRAINT chk_audit_logs_request_id_len CHECK (char_length(btrim(request_id)) BETWEEN 1 AND 128),
  CONSTRAINT chk_audit_logs_ip_len CHECK (ip_address IS NULL OR char_length(ip_address) <= 64),
  CONSTRAINT chk_audit_logs_ua_len CHECK (user_agent IS NULL OR char_length(user_agent) <= 512)
) PARTITION BY RANGE (created_at);

CREATE INDEX idx_audit_logs_created_at ON audit_logs (created_at DESC, id DESC);
CREATE INDEX idx_audit_logs_entity ON audit_logs (entity_type, entity_id, created_at DESC);
CREATE INDEX idx_audit_logs_actor_action ON audit_logs (actor_user_id, action, created_at DESC);

SELECT ensure_monthly_partitions(
  'audit_logs',
  COALESCE((SELECT min(created_at) FROM audit_logs_v1), NOW()),
  2
);

INSERT INTO audit_logs (
  id, actor_user_id, action, entity_type, entity_id, changes, request_id,
  ip_address, user_agent, created_at, updated_at
)
SELECT
  id, actor_user_id, action, entity_type, entity_id, changes, request_id,
  ip_address, user_agent, created_at, updated_at
FROM audit_logs_v1;

DROP TABLE audit_logs_v1;

CREATE TRIGGER trg_audit_logs_immutable
BEFORE UPDATE OR DELETE ON audit_logs
FOR EACH ROW EXECUTE FUNCTION prevent_audit_log_mutation();

-- The table was recreated, so default privileges may have re-granted writes.
-- Restore least privilege for the Cloud SQL application role when it exists.
-- +goose StatementBegin
DO $$
BEGIN
  IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'assessmentlab_app') THEN
    EXECUTE 'REVOKE UPDATE, DELETE ON audit_logs FROM assessmentlab_app';
  END IF;
END;
$$;
-- +goose StatementEnd

COMMENT ON TABLE audit_logs
IS 'Append-only audit trail, partitioned monthly on created_at. Partitions are retained for at least five years and are archived out-of-band; the application never drops them.';

-- ---------------------------------------------------------------------------
-- 5.7.20 proctoring_events: monthly range partitions on server receive time.
-- ---------------------------------------------------------------------------

CREATE TABLE proctoring_events (
  id UUID NOT NULL,
  attempt_id UUID NOT NULL REFERENCES candidate_attempts(id) ON DELETE RESTRICT,
  event_type TEXT NOT NULL,
  occurred_at TIMESTAMPTZ NOT NULL,
  details JSONB NOT NULL DEFAULT '{}'::jsonb,
  created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  PRIMARY KEY (id, created_at),
  CONSTRAINT chk_proctoring_events_type CHECK (
    event_type IN ('TAB_HIDDEN', 'WINDOW_BLUR', 'FULLSCREEN_EXIT', 'COPY', 'PASTE')
  ),
  CONSTRAINT chk_proctoring_events_details CHECK (
    jsonb_typeof(details) = 'object' AND octet_length(details::text) <= 1024
  )
) PARTITION BY RANGE (created_at);

CREATE INDEX idx_proctoring_events_attempt ON proctoring_events (attempt_id, created_at);

CREATE TRIGGER trg_proctoring_events_set_updated_at
BEFORE UPDATE ON proctoring_events
FOR EACH ROW EXECUTE FUNCTION set_updated_at();

-- SESSION_REPLACED is written by the server when another session claims the
-- attempt; it is included in the parent CHECK, which applies to all partitions.
ALTER TABLE proctoring_events DROP CONSTRAINT chk_proctoring_events_type;
ALTER TABLE proctoring_events
  ADD CONSTRAINT chk_proctoring_events_type CHECK (
    event_type IN ('TAB_HIDDEN', 'WINDOW_BLUR', 'FULLSCREEN_EXIT', 'COPY', 'PASTE', 'SESSION_REPLACED')
  );

SELECT ensure_monthly_partitions('proctoring_events', NOW(), 2);

COMMENT ON TABLE proctoring_events
IS 'Browser integrity signals, partitioned monthly on server receive time (created_at). Retention is 12 months; drop_expired_partitions only drops proctoring_events partitions older than the window.';

-- ---------------------------------------------------------------------------
-- 5.7.18 question_test_cases
-- ---------------------------------------------------------------------------

CREATE TABLE question_test_cases (
  id UUID PRIMARY KEY,
  question_id UUID NOT NULL REFERENCES questions(id) ON DELETE CASCADE,
  position INTEGER NOT NULL,
  input TEXT NOT NULL DEFAULT '',
  expected_output TEXT NOT NULL,
  is_hidden BOOLEAN NOT NULL DEFAULT FALSE,
  created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  CONSTRAINT uq_question_test_cases_position UNIQUE (question_id, position),
  CONSTRAINT chk_question_test_cases_position CHECK (position BETWEEN 1 AND 20),
  CONSTRAINT chk_question_test_cases_io_len CHECK (
    octet_length(input) <= 65536 AND octet_length(expected_output) <= 65536
  )
);

CREATE TRIGGER trg_question_test_cases_set_updated_at
BEFORE UPDATE ON question_test_cases
FOR EACH ROW EXECUTE FUNCTION set_updated_at();

-- ---------------------------------------------------------------------------
-- 5.7.19 code_submissions
-- ---------------------------------------------------------------------------

CREATE TABLE code_submissions (
  id UUID PRIMARY KEY,
  attempt_id UUID NOT NULL REFERENCES candidate_attempts(id) ON DELETE RESTRICT,
  question_id UUID NOT NULL REFERENCES questions(id) ON DELETE RESTRICT,
  kind TEXT NOT NULL,
  code_language TEXT NOT NULL,
  source_code TEXT NOT NULL,
  status TEXT NOT NULL DEFAULT 'QUEUED',
  results JSONB NOT NULL DEFAULT '[]'::jsonb,
  passed_count INTEGER NOT NULL DEFAULT 0,
  total_count INTEGER NOT NULL DEFAULT 0,
  attempt_count INTEGER NOT NULL DEFAULT 0,
  locked_until TIMESTAMPTZ,
  started_at TIMESTAMPTZ,
  finished_at TIMESTAMPTZ,
  error_message TEXT,
  created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  CONSTRAINT chk_code_submissions_kind CHECK (kind IN ('RUN', 'SCORE')),
  CONSTRAINT chk_code_submissions_language CHECK (code_language IN ('PYTHON', 'JAVASCRIPT', 'GO', 'JAVA')),
  CONSTRAINT chk_code_submissions_status CHECK (status IN ('QUEUED', 'RUNNING', 'COMPLETED', 'ERROR')),
  CONSTRAINT chk_code_submissions_source_len CHECK (octet_length(source_code) BETWEEN 1 AND 65536),
  CONSTRAINT chk_code_submissions_results_arr CHECK (jsonb_typeof(results) = 'array'),
  CONSTRAINT chk_code_submissions_counts CHECK (
    passed_count >= 0 AND passed_count <= total_count AND total_count <= 20
  ),
  CONSTRAINT chk_code_submissions_attempt_count CHECK (attempt_count >= 0),
  CONSTRAINT chk_code_submissions_lease_state CHECK ((status = 'RUNNING') = (locked_until IS NOT NULL)),
  CONSTRAINT chk_code_submissions_finished_state CHECK (
    (status IN ('COMPLETED', 'ERROR')) = (finished_at IS NOT NULL)
  ),
  CONSTRAINT chk_code_submissions_error_len CHECK (error_message IS NULL OR char_length(error_message) <= 2000)
);

CREATE INDEX idx_code_submissions_queue ON code_submissions (created_at) WHERE status = 'QUEUED';
CREATE INDEX idx_code_submissions_lease ON code_submissions (locked_until) WHERE status = 'RUNNING';
CREATE INDEX idx_code_submissions_attempt_question ON code_submissions (attempt_id, question_id, created_at DESC);
CREATE UNIQUE INDEX uq_code_submissions_one_score ON code_submissions (attempt_id, question_id) WHERE kind = 'SCORE';

CREATE TRIGGER trg_code_submissions_set_updated_at
BEFORE UPDATE ON code_submissions
FOR EACH ROW EXECUTE FUNCTION set_updated_at();

COMMENT ON TABLE code_submissions
IS 'Runner queue for RUN (visible tests) and SCORE (all tests) evaluations. The runner writes only this table; the API sweeper applies floor(points * passed / total) to candidate_answers.';

-- ---------------------------------------------------------------------------
-- 5.7.7 questions, Phase 3 extension: language and starter code.
-- ---------------------------------------------------------------------------

ALTER TABLE questions ADD COLUMN IF NOT EXISTS code_language TEXT;
ALTER TABLE questions ADD COLUMN IF NOT EXISTS starter_code TEXT;

ALTER TABLE questions
  DROP CONSTRAINT IF EXISTS chk_questions_code_language,
  DROP CONSTRAINT IF EXISTS chk_questions_starter_code;

ALTER TABLE questions
  ADD CONSTRAINT chk_questions_code_language CHECK (
    (type = 'CODING' AND code_language IN ('PYTHON', 'JAVASCRIPT', 'GO', 'JAVA'))
    OR (type <> 'CODING' AND code_language IS NULL)
  );

ALTER TABLE questions
  ADD CONSTRAINT chk_questions_starter_code CHECK (
    starter_code IS NULL OR (type = 'CODING' AND octet_length(starter_code) <= 65536)
  );

-- ---------------------------------------------------------------------------
-- 5.7.17 candidate_answers, Phase 3 extension: source code and the full
-- post-submit immutability trigger.
-- ---------------------------------------------------------------------------

ALTER TABLE candidate_answers ADD COLUMN IF NOT EXISTS source_code TEXT;

ALTER TABLE candidate_answers
  DROP CONSTRAINT IF EXISTS chk_candidate_answers_one_kind,
  DROP CONSTRAINT IF EXISTS chk_candidate_answers_source_len;

ALTER TABLE candidate_answers ADD CONSTRAINT chk_candidate_answers_one_kind CHECK (
  num_nonnulls(selected_option_id, answer_text, source_code) <= 1
);
ALTER TABLE candidate_answers ADD CONSTRAINT chk_candidate_answers_source_len CHECK (
  source_code IS NULL OR octet_length(source_code) <= 65536
);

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
    IF NEW.selected_option_id IS NOT NULL OR NEW.answer_text IS NOT NULL OR NEW.source_code IS NOT NULL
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
     OR (NEW.answer_text IS NOT NULL AND NEW.answer_text IS DISTINCT FROM OLD.answer_text)
     OR (NEW.source_code IS NOT NULL AND NEW.source_code IS DISTINCT FROM OLD.source_code) THEN
    RAISE EXCEPTION 'candidate_answers of a % attempt are immutable: only scoring columns may change', v_status
      USING ERRCODE = '55000';
  END IF;
  RETURN NEW;
END;
$$;
-- +goose StatementEnd

-- +goose Down

-- Development/test rollback only. Production rollback is an image redeploy;
-- this down path exists so the migration can be exercised in CI.

-- Restore the Phase 2 immutability function before dropping source_code.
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
     OR (NEW.answer_text IS NOT NULL AND NEW.answer_text IS DISTINCT FROM OLD.answer_text) THEN
    RAISE EXCEPTION 'candidate_answers of a % attempt are immutable: only scoring columns may change', v_status
      USING ERRCODE = '55000';
  END IF;
  RETURN NEW;
END;
$$;
-- +goose StatementEnd

ALTER TABLE candidate_answers DROP CONSTRAINT IF EXISTS chk_candidate_answers_source_len;
ALTER TABLE candidate_answers DROP CONSTRAINT IF EXISTS chk_candidate_answers_one_kind;
ALTER TABLE candidate_answers DROP COLUMN IF EXISTS source_code;
ALTER TABLE candidate_answers ADD CONSTRAINT chk_candidate_answers_one_kind CHECK (
  num_nonnulls(selected_option_id, answer_text) <= 1
);

ALTER TABLE questions DROP CONSTRAINT IF EXISTS chk_questions_starter_code;
ALTER TABLE questions DROP CONSTRAINT IF EXISTS chk_questions_code_language;
ALTER TABLE questions DROP COLUMN IF EXISTS starter_code;
ALTER TABLE questions DROP COLUMN IF EXISTS code_language;

DROP TABLE IF EXISTS code_submissions;
DROP TABLE IF EXISTS question_test_cases;

DROP TABLE IF EXISTS proctoring_events;

-- Revert audit_logs to a single non-partitioned table, preserving every row.
CREATE TABLE audit_logs_v1 (
  id UUID NOT NULL,
  actor_user_id UUID REFERENCES users(id) ON DELETE RESTRICT,
  action TEXT NOT NULL,
  entity_type TEXT NOT NULL,
  entity_id TEXT NOT NULL,
  changes JSONB NOT NULL DEFAULT '{}'::jsonb,
  request_id TEXT NOT NULL,
  ip_address TEXT,
  user_agent TEXT,
  created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  CONSTRAINT audit_logs_v1_pkey PRIMARY KEY (id),
  CONSTRAINT chk_audit_logs_action_len CHECK (char_length(btrim(action)) BETWEEN 3 AND 64),
  CONSTRAINT chk_audit_logs_entity_type_len CHECK (char_length(btrim(entity_type)) BETWEEN 2 AND 64),
  CONSTRAINT chk_audit_logs_entity_id_len CHECK (char_length(btrim(entity_id)) BETWEEN 1 AND 128),
  CONSTRAINT chk_audit_logs_changes_obj CHECK (jsonb_typeof(changes) = 'object'),
  CONSTRAINT chk_audit_logs_request_id_len CHECK (char_length(btrim(request_id)) BETWEEN 1 AND 128),
  CONSTRAINT chk_audit_logs_ip_len CHECK (ip_address IS NULL OR char_length(ip_address) <= 64),
  CONSTRAINT chk_audit_logs_ua_len CHECK (user_agent IS NULL OR char_length(user_agent) <= 512)
);

INSERT INTO audit_logs_v1 (
  id, actor_user_id, action, entity_type, entity_id, changes, request_id,
  ip_address, user_agent, created_at, updated_at
)
SELECT
  id, actor_user_id, action, entity_type, entity_id, changes, request_id,
  ip_address, user_agent, created_at, updated_at
FROM audit_logs;

DROP TABLE audit_logs;
ALTER TABLE audit_logs_v1 RENAME TO audit_logs;
ALTER TABLE audit_logs RENAME CONSTRAINT audit_logs_v1_pkey TO audit_logs_pkey;

CREATE INDEX idx_audit_logs_created_at ON audit_logs (created_at DESC, id DESC);
CREATE INDEX idx_audit_logs_entity ON audit_logs (entity_type, entity_id, created_at DESC);
CREATE INDEX idx_audit_logs_actor_action ON audit_logs (actor_user_id, action, created_at DESC);

CREATE TRIGGER trg_audit_logs_immutable
BEFORE UPDATE OR DELETE ON audit_logs
FOR EACH ROW EXECUTE FUNCTION prevent_audit_log_mutation();

-- +goose StatementBegin
DO $$
BEGIN
  IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'assessmentlab_app') THEN
    EXECUTE 'REVOKE UPDATE, DELETE ON audit_logs FROM assessmentlab_app';
  END IF;
END;
$$;
-- +goose StatementEnd

DROP FUNCTION IF EXISTS drop_expired_partitions(TEXT);
DROP FUNCTION IF EXISTS ensure_monthly_partitions(TEXT, TIMESTAMPTZ, INTEGER);
