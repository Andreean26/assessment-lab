-- +goose Up
-- AssessmentLab V1 schema: 12 tables from the feature docs. Phase 2 tables
-- (categories, group_sections, attempts, outbox, ...) are added by later
-- migrations and are intentionally absent here.

CREATE EXTENSION IF NOT EXISTS pg_trgm;

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION set_updated_at() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
  NEW.updated_at = NOW();
  RETURN NEW;
END;
$$;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION prevent_audit_log_mutation() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
  RAISE EXCEPTION 'audit_logs is append-only' USING ERRCODE = '55000';
END;
$$;
-- +goose StatementEnd

-- 1. users
CREATE TABLE users (
  id UUID PRIMARY KEY,
  email TEXT NOT NULL,
  full_name TEXT NOT NULL,
  avatar_url TEXT,
  google_sub TEXT,
  role TEXT NOT NULL,
  status TEXT NOT NULL DEFAULT 'INVITED',
  invited_by UUID REFERENCES users(id) ON DELETE RESTRICT,
  last_login_at TIMESTAMPTZ,
  created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  CONSTRAINT uq_users_email UNIQUE (email),
  CONSTRAINT uq_users_google_sub UNIQUE (google_sub),
  CONSTRAINT chk_users_email_normalized CHECK (email = lower(btrim(email)) AND char_length(email) BETWEEN 3 AND 254),
  CONSTRAINT chk_users_full_name_len CHECK (char_length(btrim(full_name)) BETWEEN 1 AND 150),
  CONSTRAINT chk_users_avatar_url_len CHECK (avatar_url IS NULL OR char_length(avatar_url) <= 2048),
  CONSTRAINT chk_users_role CHECK (role IN ('SUPER_ADMIN', 'ADMIN', 'VIEWER')),
  CONSTRAINT chk_users_status CHECK (status IN ('INVITED', 'ACTIVE', 'DISABLED')),
  CONSTRAINT chk_users_status_google_sub CHECK (
    (status = 'INVITED' AND google_sub IS NULL) OR
    (status = 'ACTIVE' AND google_sub IS NOT NULL) OR
    (status = 'DISABLED')
  )
);

CREATE INDEX idx_users_role_status ON users (role, status);

CREATE TRIGGER trg_users_set_updated_at
BEFORE UPDATE ON users
FOR EACH ROW EXECUTE FUNCTION set_updated_at();

-- 2. refresh_tokens
CREATE TABLE refresh_tokens (
  id UUID PRIMARY KEY,
  family_id UUID NOT NULL,
  user_id UUID NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
  token_hash TEXT NOT NULL,
  replaced_by_id UUID REFERENCES refresh_tokens(id) ON DELETE SET NULL,
  user_agent TEXT,
  ip_address TEXT,
  expires_at TIMESTAMPTZ NOT NULL,
  absolute_expires_at TIMESTAMPTZ NOT NULL,
  last_used_at TIMESTAMPTZ,
  revoked_at TIMESTAMPTZ,
  revoked_reason TEXT,
  created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  CONSTRAINT uq_refresh_tokens_token_hash UNIQUE (token_hash),
  CONSTRAINT chk_refresh_tokens_hash_len CHECK (char_length(token_hash) = 64),
  CONSTRAINT chk_refresh_tokens_ua_len CHECK (user_agent IS NULL OR char_length(user_agent) <= 512),
  CONSTRAINT chk_refresh_tokens_ip_len CHECK (ip_address IS NULL OR char_length(ip_address) <= 64),
  CONSTRAINT chk_refresh_tokens_expiry_order CHECK (absolute_expires_at >= expires_at),
  CONSTRAINT chk_refresh_tokens_revoked_reason CHECK (
    (revoked_reason IS NULL) = (revoked_at IS NULL) AND
    (revoked_reason IS NULL OR revoked_reason IN ('LOGOUT', 'ROTATED', 'REUSE_DETECTED', 'USER_DISABLED'))
  )
);

CREATE INDEX idx_refresh_tokens_family_id ON refresh_tokens (family_id);
CREATE INDEX idx_refresh_tokens_user_active ON refresh_tokens (user_id) WHERE revoked_at IS NULL;

CREATE TRIGGER trg_refresh_tokens_set_updated_at
BEFORE UPDATE ON refresh_tokens
FOR EACH ROW EXECUTE FUNCTION set_updated_at();

-- 3. divisions
CREATE TABLE divisions (
  id UUID PRIMARY KEY,
  code TEXT NOT NULL,
  name TEXT NOT NULL,
  status TEXT NOT NULL DEFAULT 'ACTIVE',
  created_by UUID REFERENCES users(id) ON DELETE RESTRICT,
  updated_by UUID REFERENCES users(id) ON DELETE RESTRICT,
  created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  CONSTRAINT uq_divisions_code UNIQUE (code),
  CONSTRAINT chk_divisions_code_format CHECK (code ~ '^[A-Z0-9_]{2,32}$'),
  CONSTRAINT chk_divisions_name_len CHECK (char_length(btrim(name)) BETWEEN 2 AND 100),
  CONSTRAINT chk_divisions_status CHECK (status IN ('ACTIVE', 'INACTIVE'))
);

CREATE TRIGGER trg_divisions_set_updated_at
BEFORE UPDATE ON divisions
FOR EACH ROW EXECUTE FUNCTION set_updated_at();

-- 4. candidates
CREATE TABLE candidates (
  id UUID PRIMARY KEY,
  full_name TEXT NOT NULL,
  email TEXT NOT NULL,
  phone TEXT,
  notes TEXT,
  status TEXT NOT NULL DEFAULT 'ACTIVE',
  version INTEGER NOT NULL DEFAULT 1,
  anonymized_at TIMESTAMPTZ,
  created_by UUID NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
  updated_by UUID NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
  created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  CONSTRAINT uq_candidates_email UNIQUE (email),
  CONSTRAINT chk_candidates_full_name_len CHECK (char_length(btrim(full_name)) BETWEEN 2 AND 150),
  CONSTRAINT chk_candidates_email_normalized CHECK (email = lower(btrim(email)) AND char_length(email) BETWEEN 3 AND 254),
  CONSTRAINT chk_candidates_phone_e164 CHECK (phone IS NULL OR phone ~ '^\+[1-9][0-9]{6,14}$'),
  CONSTRAINT chk_candidates_notes_len CHECK (notes IS NULL OR char_length(notes) <= 2000),
  CONSTRAINT chk_candidates_status CHECK (status IN ('ACTIVE', 'INACTIVE')),
  CONSTRAINT chk_candidates_version_pos CHECK (version >= 1),
  CONSTRAINT chk_candidates_anonymized_state CHECK (
    anonymized_at IS NULL OR (status = 'INACTIVE' AND phone IS NULL AND notes IS NULL)
  )
);

CREATE INDEX idx_candidates_status_created_at ON candidates (status, created_at DESC, id DESC);
CREATE INDEX idx_candidates_full_name_trgm ON candidates USING GIN (full_name gin_trgm_ops);
CREATE INDEX idx_candidates_email_trgm ON candidates USING GIN (email gin_trgm_ops);

CREATE TRIGGER trg_candidates_set_updated_at
BEFORE UPDATE ON candidates
FOR EACH ROW EXECUTE FUNCTION set_updated_at();

-- 5. questions
CREATE TABLE questions (
  id UUID PRIMARY KEY,
  type TEXT NOT NULL,
  body TEXT NOT NULL,
  difficulty TEXT NOT NULL DEFAULT 'MEDIUM',
  tags TEXT[] NOT NULL DEFAULT '{}',
  answer_guideline TEXT,
  status TEXT NOT NULL DEFAULT 'ACTIVE',
  version INTEGER NOT NULL DEFAULT 1,
  created_by UUID NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
  updated_by UUID NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
  created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  deleted_at TIMESTAMPTZ,
  CONSTRAINT chk_questions_type CHECK (type IN ('MULTIPLE_CHOICE', 'ESSAY')),
  CONSTRAINT chk_questions_body_len CHECK (char_length(btrim(body)) BETWEEN 10 AND 5000),
  CONSTRAINT chk_questions_difficulty CHECK (difficulty IN ('EASY', 'MEDIUM', 'HARD')),
  CONSTRAINT chk_questions_tags_max CHECK (cardinality(tags) <= 10),
  CONSTRAINT chk_questions_guideline_len CHECK (answer_guideline IS NULL OR char_length(answer_guideline) <= 5000),
  CONSTRAINT chk_questions_status CHECK (status IN ('ACTIVE', 'INACTIVE')),
  CONSTRAINT chk_questions_version_pos CHECK (version >= 1)
);

CREATE INDEX idx_questions_active_list ON questions (status, type, difficulty, created_at DESC, id DESC) WHERE deleted_at IS NULL;
CREATE INDEX idx_questions_body_trgm ON questions USING GIN (body gin_trgm_ops) WHERE deleted_at IS NULL;
CREATE INDEX idx_questions_tags_gin ON questions USING GIN (tags) WHERE deleted_at IS NULL;

CREATE TRIGGER trg_questions_set_updated_at
BEFORE UPDATE ON questions
FOR EACH ROW EXECUTE FUNCTION set_updated_at();

-- 6. question_options
CREATE TABLE question_options (
  id UUID PRIMARY KEY,
  question_id UUID NOT NULL REFERENCES questions(id) ON DELETE CASCADE,
  position INTEGER NOT NULL,
  body TEXT NOT NULL,
  is_correct BOOLEAN NOT NULL DEFAULT FALSE,
  created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  CONSTRAINT uq_question_options_question_pos UNIQUE (question_id, position),
  CONSTRAINT chk_question_options_position CHECK (position BETWEEN 1 AND 6),
  CONSTRAINT chk_question_options_body_len CHECK (char_length(btrim(body)) BETWEEN 1 AND 1000)
);

CREATE UNIQUE INDEX uq_question_options_one_correct
ON question_options (question_id)
WHERE is_correct = TRUE;

CREATE TRIGGER trg_question_options_set_updated_at
BEFORE UPDATE ON question_options
FOR EACH ROW EXECUTE FUNCTION set_updated_at();

-- 7. media_objects
CREATE TABLE media_objects (
  id UUID PRIMARY KEY,
  bucket TEXT NOT NULL,
  object_key TEXT NOT NULL,
  content_type TEXT NOT NULL,
  size_bytes BIGINT NOT NULL,
  checksum_sha256 TEXT NOT NULL,
  original_filename TEXT NOT NULL,
  status TEXT NOT NULL DEFAULT 'PENDING',
  uploaded_by UUID NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
  created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  deleted_at TIMESTAMPTZ,
  CONSTRAINT uq_media_objects_object_key UNIQUE (object_key),
  CONSTRAINT chk_media_objects_bucket_len CHECK (char_length(btrim(bucket)) BETWEEN 1 AND 128),
  CONSTRAINT chk_media_objects_key_len CHECK (char_length(btrim(object_key)) BETWEEN 1 AND 512),
  CONSTRAINT chk_media_objects_content_type CHECK (content_type IN ('image/png', 'image/jpeg', 'image/webp')),
  CONSTRAINT chk_media_objects_size_bytes CHECK (size_bytes > 0 AND size_bytes <= 2097152),
  CONSTRAINT chk_media_objects_checksum_len CHECK (char_length(checksum_sha256) = 64),
  CONSTRAINT chk_media_objects_filename_len CHECK (char_length(btrim(original_filename)) BETWEEN 1 AND 255),
  CONSTRAINT chk_media_objects_status CHECK (status IN ('PENDING', 'ATTACHED'))
);

CREATE INDEX idx_media_objects_orphan_cleanup
ON media_objects (created_at)
WHERE status = 'PENDING' AND deleted_at IS NULL;

CREATE TRIGGER trg_media_objects_set_updated_at
BEFORE UPDATE ON media_objects
FOR EACH ROW EXECUTE FUNCTION set_updated_at();

-- 8. question_attachments
CREATE TABLE question_attachments (
  question_id UUID NOT NULL REFERENCES questions(id) ON DELETE CASCADE,
  media_id UUID NOT NULL REFERENCES media_objects(id) ON DELETE RESTRICT,
  position INTEGER NOT NULL,
  created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  PRIMARY KEY (question_id, media_id),
  CONSTRAINT uq_question_attachments_pos UNIQUE (question_id, position),
  CONSTRAINT chk_question_attachments_pos CHECK (position BETWEEN 1 AND 3)
);

CREATE INDEX idx_question_attachments_media_id ON question_attachments (media_id);

CREATE TRIGGER trg_question_attachments_set_updated_at
BEFORE UPDATE ON question_attachments
FOR EACH ROW EXECUTE FUNCTION set_updated_at();

-- 9. assessment_groups
CREATE TABLE assessment_groups (
  id UUID PRIMARY KEY,
  division_id UUID NOT NULL REFERENCES divisions(id) ON DELETE RESTRICT,
  name TEXT NOT NULL,
  description TEXT,
  status TEXT NOT NULL DEFAULT 'DRAFT',
  start_at TIMESTAMPTZ,
  end_at TIMESTAMPTZ,
  published_at TIMESTAMPTZ,
  published_by UUID REFERENCES users(id) ON DELETE RESTRICT,
  closed_reason TEXT,
  archived_at TIMESTAMPTZ,
  version INTEGER NOT NULL DEFAULT 1,
  created_by UUID NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
  updated_by UUID NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
  created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  deleted_at TIMESTAMPTZ,
  CONSTRAINT chk_assessment_groups_name_len CHECK (char_length(btrim(name)) BETWEEN 3 AND 150),
  CONSTRAINT chk_assessment_groups_desc_len CHECK (description IS NULL OR char_length(description) <= 2000),
  CONSTRAINT chk_assessment_groups_status CHECK (status IN ('DRAFT', 'PUBLISHED', 'ARCHIVED')),
  CONSTRAINT chk_assessment_groups_dates_when_published CHECK (
    status = 'DRAFT' OR (start_at IS NOT NULL AND end_at IS NOT NULL AND published_at IS NOT NULL AND published_by IS NOT NULL)
  ),
  CONSTRAINT chk_assessment_groups_date_range CHECK (
    end_at IS NULL OR start_at IS NULL OR end_at > start_at
  ),
  CONSTRAINT chk_assessment_groups_closed_reason_len CHECK (
    closed_reason IS NULL OR char_length(btrim(closed_reason)) BETWEEN 5 AND 500
  ),
  CONSTRAINT chk_assessment_groups_archived_state CHECK (
    (status = 'ARCHIVED' AND archived_at IS NOT NULL) OR (status <> 'ARCHIVED' AND archived_at IS NULL)
  ),
  CONSTRAINT chk_assessment_groups_soft_delete_draft_only CHECK (
    deleted_at IS NULL OR status = 'DRAFT'
  ),
  CONSTRAINT chk_assessment_groups_version_pos CHECK (version >= 1)
);

CREATE UNIQUE INDEX uq_assessment_groups_division_name
ON assessment_groups (division_id, lower(btrim(name)))
WHERE deleted_at IS NULL;

CREATE INDEX idx_assessment_groups_filter
ON assessment_groups (division_id, status, start_at, end_at, created_at DESC)
WHERE deleted_at IS NULL;

CREATE INDEX idx_assessment_groups_name_trgm
ON assessment_groups USING GIN (name gin_trgm_ops)
WHERE deleted_at IS NULL;

CREATE TRIGGER trg_assessment_groups_set_updated_at
BEFORE UPDATE ON assessment_groups
FOR EACH ROW EXECUTE FUNCTION set_updated_at();

-- 10. group_candidates
CREATE TABLE group_candidates (
  group_id UUID NOT NULL REFERENCES assessment_groups(id) ON DELETE CASCADE,
  candidate_id UUID NOT NULL REFERENCES candidates(id) ON DELETE RESTRICT,
  added_by UUID NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
  created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  PRIMARY KEY (group_id, candidate_id)
);

CREATE INDEX idx_group_candidates_candidate_id ON group_candidates (candidate_id);

CREATE TRIGGER trg_group_candidates_set_updated_at
BEFORE UPDATE ON group_candidates
FOR EACH ROW EXECUTE FUNCTION set_updated_at();

-- 11. group_questions
CREATE TABLE group_questions (
  group_id UUID NOT NULL REFERENCES assessment_groups(id) ON DELETE CASCADE,
  question_id UUID NOT NULL REFERENCES questions(id) ON DELETE RESTRICT,
  position INTEGER NOT NULL,
  points INTEGER NOT NULL DEFAULT 1,
  question_version INTEGER,
  snapshot JSONB,
  added_by UUID NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
  created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  PRIMARY KEY (group_id, question_id),
  CONSTRAINT uq_group_questions_position UNIQUE (group_id, position) DEFERRABLE INITIALLY DEFERRED,
  CONSTRAINT chk_group_questions_position_pos CHECK (position >= 1),
  CONSTRAINT chk_group_questions_points_range CHECK (points BETWEEN 1 AND 100),
  CONSTRAINT chk_group_questions_snapshot_consistency CHECK (
    (snapshot IS NULL AND question_version IS NULL) OR
    (snapshot IS NOT NULL AND question_version IS NOT NULL AND question_version >= 1 AND jsonb_typeof(snapshot) = 'object')
  )
);

CREATE INDEX idx_group_questions_question_id ON group_questions (question_id);

CREATE TRIGGER trg_group_questions_set_updated_at
BEFORE UPDATE ON group_questions
FOR EACH ROW EXECUTE FUNCTION set_updated_at();

-- 12. audit_logs (append-only; monthly partitioning arrives in Phase 3)
CREATE TABLE audit_logs (
  id UUID PRIMARY KEY,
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
  CONSTRAINT chk_audit_logs_action_len CHECK (char_length(btrim(action)) BETWEEN 3 AND 64),
  CONSTRAINT chk_audit_logs_entity_type_len CHECK (char_length(btrim(entity_type)) BETWEEN 2 AND 64),
  CONSTRAINT chk_audit_logs_entity_id_len CHECK (char_length(btrim(entity_id)) BETWEEN 1 AND 128),
  CONSTRAINT chk_audit_logs_changes_obj CHECK (jsonb_typeof(changes) = 'object'),
  CONSTRAINT chk_audit_logs_request_id_len CHECK (char_length(btrim(request_id)) BETWEEN 1 AND 128),
  CONSTRAINT chk_audit_logs_ip_len CHECK (ip_address IS NULL OR char_length(ip_address) <= 64),
  CONSTRAINT chk_audit_logs_ua_len CHECK (user_agent IS NULL OR char_length(user_agent) <= 512)
);

CREATE INDEX idx_audit_logs_created_at ON audit_logs (created_at DESC, id DESC);
CREATE INDEX idx_audit_logs_entity ON audit_logs (entity_type, entity_id, created_at DESC);
CREATE INDEX idx_audit_logs_actor_action ON audit_logs (actor_user_id, action, created_at DESC);

CREATE TRIGGER trg_audit_logs_immutable
BEFORE UPDATE OR DELETE ON audit_logs
FOR EACH ROW EXECUTE FUNCTION prevent_audit_log_mutation();

-- +goose Down

DROP TRIGGER IF EXISTS trg_audit_logs_immutable ON audit_logs;
DROP TABLE IF EXISTS audit_logs;

DROP TRIGGER IF EXISTS trg_group_questions_set_updated_at ON group_questions;
DROP TABLE IF EXISTS group_questions;

DROP TRIGGER IF EXISTS trg_group_candidates_set_updated_at ON group_candidates;
DROP TABLE IF EXISTS group_candidates;

DROP TRIGGER IF EXISTS trg_assessment_groups_set_updated_at ON assessment_groups;
DROP TABLE IF EXISTS assessment_groups;

DROP TRIGGER IF EXISTS trg_question_attachments_set_updated_at ON question_attachments;
DROP TABLE IF EXISTS question_attachments;

DROP TRIGGER IF EXISTS trg_media_objects_set_updated_at ON media_objects;
DROP TABLE IF EXISTS media_objects;

DROP TRIGGER IF EXISTS trg_question_options_set_updated_at ON question_options;
DROP TABLE IF EXISTS question_options;

DROP TRIGGER IF EXISTS trg_questions_set_updated_at ON questions;
DROP TABLE IF EXISTS questions;

DROP TRIGGER IF EXISTS trg_candidates_set_updated_at ON candidates;
DROP TABLE IF EXISTS candidates;

DROP TRIGGER IF EXISTS trg_divisions_set_updated_at ON divisions;
DROP TABLE IF EXISTS divisions;

DROP TRIGGER IF EXISTS trg_refresh_tokens_set_updated_at ON refresh_tokens;
DROP TABLE IF EXISTS refresh_tokens;

DROP TRIGGER IF EXISTS trg_users_set_updated_at ON users;
DROP TABLE IF EXISTS users;

DROP FUNCTION IF EXISTS prevent_audit_log_mutation();
DROP FUNCTION IF EXISTS set_updated_at();
