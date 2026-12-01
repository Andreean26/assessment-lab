-- Local-only wrapper for docker-compose: feeds the compose passwords into
-- roles.sql as psql variables. This file is NOT used in production.
--
-- Requires psql 15+ for \getenv (the postgres:16 image ships psql 16).
\set ON_ERROR_STOP on

\getenv owner_password OWNER_PASSWORD
\getenv app_password APP_PASSWORD
\getenv backup_password BACKUP_PASSWORD
-- Optional: only set when the sandbox profile is used; roles.sql then creates cap_runner.
\getenv runner_password RUNNER_PASSWORD

\if :{?database_name}
\else
  \set database_name assessmentlab
\endif

\i /opt/bootstrap/roles.sql
