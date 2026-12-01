# Database bootstrap — PostgreSQL 16

`roles.sql` is the one-time bootstrap for a **user-prepared** PostgreSQL 16 server.
It creates the four roles, the `assessmentlab` database, the `pg_trgm` extension,
and the default privileges that split the schema into *owner* (migrations only),
*app* (runtime, no DDL), *backup* (read-only) and an optional *runner* (Phase 3).

It is idempotent and contains **no secrets** — passwords are psql variables.

| Role | Used by | Rights |
| --- | --- | --- |
| `assessmentlab_owner` | migration Job only | owns database + `public` schema, all tables/functions/partitions |
| `assessmentlab_app` | API server (`CAP_DATABASE_URL`) | DML on all tables via default privileges, `USAGE,SELECT` on sequences, `EXECUTE` on functions; no DDL, no `TRUNCATE`; `UPDATE`/`DELETE` revoked on `audit_logs` |
| `assessmentlab_backup` | backup CronJob (`BACKUP_DATABASE_URL`) | `SELECT` on tables and sequences only |
| `cap_runner` (Phase 3, optional) | runner | `SELECT` on `code_submissions`, `candidate_attempts`, `group_questions`; `UPDATE` on `code_submissions` |

## Exact psql sequence (self-hosted and managed PostgreSQL)

Generate the three passwords with something like `openssl rand -base64 32`, store
them in your secret manager, and never write them into Git or shell history
(use `PGPASSWORD`/`.pgpass` or an env file that is git-ignored).

```bash
# 0. Set connection parameters for the admin user (a superuser locally, or
#    Cloud SQL's built-in `postgres` user on Cloud SQL).
export PGHOST=<db-host>
export PGPORT=5432
export PGUSER=<admin-user>
export PGDATABASE=postgres
export PGSSLMODE=verify-ca            # or `require` if you do not have the CA yet
export PGSSLROOTCERT=/path/to/server-ca.pem   # omit for sslmode=require

# 1. Roles + database + CONNECT grants + pg_trgm + schema USAGE + default privileges.
psql -v ON_ERROR_STOP=1 \
     -v owner_password="$OWNER_PASSWORD" \
     -v app_password="$APP_PASSWORD" \
     -v backup_password="$BACKUP_PASSWORD" \
     -v database_name=assessmentlab \
     -f app/deploy/db/roles.sql

# 2. Run the first schema migration as the owner (Kubernetes Job does this in production).
CAP_DATABASE_URL="postgres://assessmentlab_owner:$OWNER_PASSWORD@$PGHOST:5432/assessmentlab?sslmode=verify-ca&sslrootcert=$PGSSLROOTCERT" \
  go run ./cmd/api migrate      # from app/backend

# 3. Audit log becomes append-only for the app role.
#    Re-run the same psql command from step 1 — section 6 now finds audit_logs.
psql -v ON_ERROR_STOP=1 -v owner_password="$OWNER_PASSWORD" \
     -v app_password="$APP_PASSWORD" -v backup_password="$BACKUP_PASSWORD" \
     -f app/deploy/db/roles.sql

# 4. Phase 3 only: create the least-privilege runner role.
psql -v ON_ERROR_STOP=1 -v owner_password="$OWNER_PASSWORD" \
     -v app_password="$APP_PASSWORD" -v backup_password="$BACKUP_PASSWORD" \
     -v runner_password="$RUNNER_PASSWORD" \
     -f app/deploy/db/roles.sql
```

## Local Docker Compose bootstrap

`app/deploy/docker-compose.yml` runs this file automatically on the first boot of
the `postgres` service, on an empty `pgdata` volume:

* `init-local.sql` is mounted into `/docker-entrypoint-initdb.d/`; it reads
  `OWNER_PASSWORD`, `APP_PASSWORD`, `BACKUP_PASSWORD`, and optionally
  `RUNNER_PASSWORD` from the container environment and then `\i`s
  `/opt/bootstrap/roles.sql`.
* `roles.sql` is mounted read-only at `/opt/bootstrap/roles.sql`.
* Compose passwords come from `COMPOSE_DB_*_PASSWORD` (see `.env.example`); they
  are obvious development placeholders, not secrets.

Re-running against an existing volume:

```bash
docker compose -f app/deploy/docker-compose.yml exec postgres \
  psql -U postgres -d postgres -v ON_ERROR_STOP=1 \
       -v owner_password=... -v app_password=... -v backup_password=... \
       -f /opt/bootstrap/roles.sql
```

Then put the passwords into:

| Secret | Role | Key |
| --- | --- | --- |
| `assessmentlab-secrets` | `assessmentlab_app` | `CAP_DATABASE_URL` |
| `assessmentlab-db-owner` | `assessmentlab_owner` | `CAP_DATABASE_URL` |
| `assessmentlab-backup-db` | `assessmentlab_backup` | `BACKUP_DATABASE_URL` |
| `runner-secrets` (Phase 3) | `cap_runner` | `CAP_DATABASE_URL` |

## Connection strings

```
postgres://assessmentlab_app:<password>@<host>:5432/assessmentlab?sslmode=verify-ca&sslrootcert=/etc/cloudsql/server-ca.pem
```

* `sslmode=verify-ca` is the documented production target; the server CA
  certificate is mounted from ConfigMap `assessmentlab-db-ca` at `/etc/cloudsql`.
* `sslmode=require` is the minimum acceptable fallback.
* URL-encode special characters in passwords, or prefer a secret manager key
  that stores the whole DSN.

## Managed PostgreSQL (Cloud SQL, or any managed PG 16)

* Connect as the provider's admin user (`postgres` on Cloud SQL) to the
  `postgres` maintenance database. On Cloud SQL this user is a member of
  `cloudsqlsuperuser`, **not** a superuser, so `roles.sql` grants it membership
  in `assessmentlab_owner` before creating the database (a no-op when the admin
  is a real superuser).
* `CREATE DATABASE` must run outside a transaction — `roles.sql` uses `\gexec`
  so each statement is autocommitted. Do not wrap the file in `--single-transaction`.
* Allow `pg_trgm`: it is a trusted extension and is allowed on Cloud SQL. On
  providers that require a superuser for extensions, ask the provider to install
  it into the `assessmentlab` database and re-run the file (the `CREATE
  EXTENSION IF NOT EXISTS` is then a no-op).
* Enforce SSL at the instance level ("Allow only SSL connections") so no client
  can downgrade. Download the CA and publish it as ConfigMap
  `assessmentlab-db-ca` (see `app/deploy/k8s/README.md`).
* Prefer private IP only; do not open a public authorized network.
* `ALTER DEFAULT PRIVILEGES` is per creating role, which is why section 5 runs
  under `SET ROLE assessmentlab_owner`. Migrations must also run as that role;
  the Kubernetes migration Job uses `assessmentlab-db-owner` for exactly this.
* If the provider does not permit granting `pg_read_all_data`, keep the explicit
  `default privileges` / rescue grants instead.

## Self-hosted PostgreSQL

* The bootstrap user is normally the `postgres` superuser; no membership grant
  is needed and it is skipped automatically.
* Put the database on a private network, force TLS (`ssl = on`, `hostssl` lines
  in `pg_hba.conf`), and restrict `pg_hba.conf` to the application subnet.
* Set `listen_addresses` to the private interface only and use `sslmode=verify-ca`
  with the server's CA (or `verify-full` with a matching hostname).
* If you use pgBouncer, set `default_pool_size` per app pod × pool and remember
  `/readyz` opens a direct connection — do not point it at a transaction-pooling
  port that forbids session state, or use a separate direct connection.

## Troubleshooting

| Symptom | Cause | Fix |
| --- | --- | --- |
| `ERROR: permission denied to create database` | admin is not allowed to create DBs | create the DB out-of-band, then re-run only sections 4–7 |
| `/readyz` returns 503 with a DB error | app role cannot read a table | section 5 ran after the table was created → run the RESCUE block at the bottom of `roles.sql` |
| `app can UPDATE audit_logs` | section 6 not re-run after migration | re-run `roles.sql` after `migrate` |
| `schema "public" permission denied` | database was not owned by the owner role | `ALTER DATABASE assessmentlab OWNER TO assessmentlab_owner;` |
| `pg_trgm` missing | extension not installed in this database | re-run `roles.sql` (section 4) |
