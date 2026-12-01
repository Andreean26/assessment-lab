-- =============================================================================
-- AssessmentLab — PostgreSQL 16 bootstrap (roles, database, extension, grants)
-- =============================================================================
-- Reference: TRD 7.2.3 (role per task, least privilege).
--
-- THIS SCRIPT IS IDEMPOTENT. Run it any time; it converges to the same state.
-- It contains NO secrets: every password is a psql variable supplied at run time.
--
--   psql -h <host> -U <admin> -d postgres \
--        -v owner_password='...' \
--        -v app_password='...' \
--        -v backup_password='...' \
--        [-v database_name=assessmentlab] \
--        -f roles.sql
--
-- Sections:
--   1. Roles (owner, app, backup)                     — run as a database admin
--   2. Role membership for the admin                  — so the admin can SET ROLE
--   3. Database, CONNECT grants                        — run against `postgres`
--   4. Extension + schema USAGE                        — run against the app DB
--   5. Default privileges (BEFORE the first migration) — run as the owner
--   6. AFTER MIGRATION: audit_logs is append-only      — run as the owner
--   7. Phase 3 (optional): cap_runner role             — run as the owner
--
-- Section 6 is deliberately last and is safe to re-run: it does nothing until
-- the audit_logs table exists (i.e. after `migrate` has run once).
-- =============================================================================

\set ON_ERROR_STOP on

-- The database name is optional; default to assessmentlab.
\if :{?database_name}
\else
  \set database_name assessmentlab
\endif

-- Fail fast with a readable message if a password variable is missing.
\if :{?owner_password}
\else
  \echo 'ERROR: -v owner_password=... is required'
  \q 1
\endif
\if :{?app_password}
\else
  \echo 'ERROR: -v app_password=... is required'
  \q 1
\endif
\if :{?backup_password}
\else
  \echo 'ERROR: -v backup_password=... is required'
  \q 1
\endif

-- -----------------------------------------------------------------------------
-- 1. Roles
--    Created only when missing, then the password is reset so re-runs rotate
--    to the value supplied on the command line. `LOGIN` is required; no role is
--    a superuser, and no role may create databases, create roles, or bypass RLS.
-- -----------------------------------------------------------------------------
SELECT format('CREATE ROLE assessmentlab_owner LOGIN PASSWORD %L', :'owner_password')
WHERE NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'assessmentlab_owner')
\gexec
ALTER ROLE assessmentlab_owner WITH LOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOREPLICATION PASSWORD :'owner_password';

SELECT format('CREATE ROLE assessmentlab_app LOGIN PASSWORD %L', :'app_password')
WHERE NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'assessmentlab_app')
\gexec
ALTER ROLE assessmentlab_app WITH LOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOREPLICATION PASSWORD :'app_password';

SELECT format('CREATE ROLE assessmentlab_backup LOGIN PASSWORD %L', :'backup_password')
WHERE NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'assessmentlab_backup')
\gexec
ALTER ROLE assessmentlab_backup WITH LOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOREPLICATION PASSWORD :'backup_password';

-- -----------------------------------------------------------------------------
-- 2. Admin must be able to SET ROLE assessmentlab_owner.
--    On Cloud SQL the built-in `postgres` user is a member of cloudsqlsuperuser,
--    not a superuser, so it needs an explicit membership before it can create a
--    database owned by assessmentlab_owner. Locally the admin is a superuser and
--    this is a harmless no-op.
-- -----------------------------------------------------------------------------
DO $$
BEGIN
  IF current_user NOT IN ('assessmentlab_owner', 'assessmentlab_app', 'assessmentlab_backup')
     AND NOT pg_has_role(current_user, 'assessmentlab_owner', 'MEMBER') THEN
    EXECUTE format('GRANT assessmentlab_owner TO %I', current_user);
  END IF;
END
$$;

-- -----------------------------------------------------------------------------
-- 3. Database (must be outside a transaction: CREATE DATABASE cannot run in one)
--    This block assumes the connection is to the `postgres` maintenance database.
-- -----------------------------------------------------------------------------
SELECT format('CREATE DATABASE %I OWNER assessmentlab_owner ENCODING %L TEMPLATE template0',
              :'database_name', 'UTF8')
WHERE NOT EXISTS (SELECT 1 FROM pg_database WHERE datname = :'database_name')
\gexec

REVOKE ALL ON DATABASE :"database_name" FROM PUBLIC;
GRANT CONNECT, TEMPORARY ON DATABASE :"database_name" TO assessmentlab_app;
GRANT CONNECT ON DATABASE :"database_name" TO assessmentlab_backup;

-- -----------------------------------------------------------------------------
-- 4. Extension and schema USAGE inside the application database.
--    pg_trgm backs the candidate/name trigram search (GIN indexes).
-- -----------------------------------------------------------------------------
\connect :"database_name"

CREATE EXTENSION IF NOT EXISTS pg_trgm;

GRANT USAGE ON SCHEMA public TO assessmentlab_app, assessmentlab_backup;

-- -----------------------------------------------------------------------------
-- 5. Default privileges — MUST run before the first migration.
--    Default privileges only apply to objects created AFTER they are set, and
--    they are per-creating-role, hence SET ROLE assessmentlab_owner below.
--    If this section is ever skipped, run the RESCUE statements at the bottom
--    of the file to grant the same rights on existing objects.
-- -----------------------------------------------------------------------------
SET ROLE assessmentlab_owner;

ALTER DEFAULT PRIVILEGES IN SCHEMA public
  GRANT SELECT, INSERT, UPDATE, DELETE ON TABLES TO assessmentlab_app;
ALTER DEFAULT PRIVILEGES IN SCHEMA public
  GRANT USAGE, SELECT ON SEQUENCES TO assessmentlab_app;
ALTER DEFAULT PRIVILEGES IN SCHEMA public
  GRANT EXECUTE ON FUNCTIONS TO assessmentlab_app;

ALTER DEFAULT PRIVILEGES IN SCHEMA public
  GRANT SELECT ON TABLES TO assessmentlab_backup;
ALTER DEFAULT PRIVILEGES IN SCHEMA public
  GRANT SELECT ON SEQUENCES TO assessmentlab_backup;

RESET ROLE;

-- -----------------------------------------------------------------------------
-- 6. AFTER THE FIRST MIGRATION: audit log is append-only for the app role.
--    Run this section (the whole file is safe to re-run) once `migrate` has
--    created `audit_logs`. It is a no-op before that. Repeat only if a future
--    migration recreates the audit_logs table.
-- -----------------------------------------------------------------------------
SET ROLE assessmentlab_owner;

DO $$
BEGIN
  IF to_regclass('public.audit_logs') IS NOT NULL THEN
    REVOKE UPDATE, DELETE ON audit_logs FROM assessmentlab_app;
    RAISE NOTICE 'audit_logs is now append-only for assessmentlab_app';
  ELSE
    RAISE NOTICE 'audit_logs does not exist yet — run this file again after the first migrate';
  END IF;
END
$$;

RESET ROLE;

-- -----------------------------------------------------------------------------
-- 7. Phase 3 (optional): least-privilege role for the code runner.
--    Pass -v runner_password='...' to create/enable it. Without that variable
--    this section is skipped, so V1/V2 runs are unaffected.
-- -----------------------------------------------------------------------------
\if :{?runner_password}

-- CREATE ROLE needs the CREATEROLE attribute, which the owner deliberately does
-- NOT have: create the role as the connecting admin first.
SELECT format('CREATE ROLE cap_runner LOGIN PASSWORD %L', :'runner_password')
WHERE NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'cap_runner')
\gexec
ALTER ROLE cap_runner WITH LOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOREPLICATION PASSWORD :'runner_password';

-- Grants on the owner's objects are issued as the owner.
SET ROLE assessmentlab_owner;

GRANT CONNECT ON DATABASE :"database_name" TO cap_runner;
GRANT USAGE ON SCHEMA public TO cap_runner;

-- Table-specific grants: the runner must not read the whole database.
DO $$
BEGIN
  IF to_regclass('public.code_submissions') IS NOT NULL THEN
    GRANT SELECT ON code_submissions, candidate_attempts, group_questions TO cap_runner;
    GRANT UPDATE ON code_submissions TO cap_runner;
    RAISE NOTICE 'cap_runner granted SELECT/UPDATE on its Phase 3 tables';
  ELSE
    RAISE NOTICE 'Phase 3 tables do not exist yet — re-run this section after Phase 3 migrate';
  END IF;
END
$$;

RESET ROLE;

\else
  \echo 'Skipping Phase 3 role cap_runner (no -v runner_password given).'
\endif

-- -----------------------------------------------------------------------------
-- RESCUE (only if section 5 was run too late, i.e. after some tables existed):
-- as assessmentlab_owner, grant the same rights on objects that already exist.
-- -----------------------------------------------------------------------------
-- SET ROLE assessmentlab_owner;
-- GRANT SELECT, INSERT, UPDATE, DELETE ON ALL TABLES IN SCHEMA public TO assessmentlab_app;
-- GRANT USAGE, SELECT ON ALL SEQUENCES IN SCHEMA public TO assessmentlab_app;
-- GRANT EXECUTE ON ALL FUNCTIONS IN SCHEMA public TO assessmentlab_app;
-- GRANT SELECT ON ALL TABLES IN SCHEMA public TO assessmentlab_backup;
-- GRANT SELECT ON ALL SEQUENCES IN SCHEMA public TO assessmentlab_backup;
-- RESET ROLE;

-- Optional, only if the managed PostgreSQL permits it (Cloud SQL: verify).
-- GRANT pg_read_all_data TO assessmentlab_backup;

-- -----------------------------------------------------------------------------
-- Verification (optional): role attributes, DB owner, default ACLs.
-- -----------------------------------------------------------------------------
-- SELECT rolname, rolsuper, rolcreatedb, rolcreaterole, rolcanlogin
--   FROM pg_roles WHERE rolname LIKE 'assessmentlab%' OR rolname = 'cap_runner';
-- SELECT d.datname, pg_get_userbyid(d.datdba) AS owner FROM pg_database d
--   WHERE d.datname = current_database();
-- SELECT defaclrole::regrole, defaclobjtype, defaclacl FROM pg_default_acl;
-- SELECT has_table_privilege('assessmentlab_app', 'audit_logs', 'UPDATE') AS app_can_update_audit;
