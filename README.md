# AssessmentLab

Back office asesmen rekrutmen + portal ujian kandidat + sandbox koding.
Panduan ini cukup untuk clone repo ini dan menjalankannya tanpa membuka TRD.

## Ringkasan & status

**Status implementasi:** Phase 1 (back office), Phase 2 (portal kandidat, exam
engine, pengawasan, penilaian), dan Phase 3 (coding sandbox, analytics,
export/HRIS, partisi) **sudah diimplementasikan di repo ini**. Yang **tidak**
disediakan repo: database server, cluster Kubernetes, bucket S3, OAuth client
Google, SMTP relay, DNS, dan TLS — semuanya *bring-your-own*.

Fakta yang sudah diverifikasi di repo ini: **78 route** aktif (80 bila
`CAP_MEDIA_ENABLED=true`), **23 tabel domain**, migration **00001–00003**, stack
Docker Compose lengkap (postgres + SeaweedFS + Mailpit + mock OIDC + caddy + api
+ web), `go test`/`go build`, build frontend, dan render `kustomize`.
**Belum pernah diuji live**: Google OAuth sungguhan, SMTP relay Workspace, dan
cluster GKE.

---

## 1. Arsitektur & peta repo

Modular monolith Go dengan satu binary API, SPA React, dan satu worker runner
terpisah. Satu request dari browser masuk lewat satu origin HTTPS: `/api/*` ke
API (port 8080), sisanya ke web statis (port 8080); API satu-satunya yang
berbicara ke PostgreSQL, object storage, dan Google OIDC.

| Path | Isi | Dokumentasi |
| --- | --- | --- |
| `app/backend/` | Go API: `cmd/api` (server default, `migrate`, `seed`), `internal/` modul, `migrations/` goose SQL, `Dockerfile` (distroless, port 8080) | `app/backend/README.md` |
| `app/frontend/` | React 19 + Vite + TypeScript, `Caddyfile` produksi, `Dockerfile` (Caddy non-root, user 10001, port 8080) | `app/frontend/README.md` |
| `app/runner/` | Worker Go Phase 3 (modul Go terpisah) yang mengeksekusi kode kandidat via dind | `app/runner/README.md` |
| `app/deploy/db/` | `roles.sql` (bootstrap role/database, idempoten) + `init-local.sql` (wrapper compose) | `app/deploy/db/README.md` |
| `app/deploy/k8s/` | Manifest GKE: ConfigMap, Job migration, Deployment api/web, Gateway, CronJob backup, PDB, sandbox Phase 3 | `app/deploy/k8s/README.md` |
| `app/deploy/docker-compose.yml` | Stack lokal: PostgreSQL, SeaweedFS, Mailpit, mock OIDC, Caddy, api, web | — |
| `app/deploy/Caddyfile` | Reverse proxy lokal (satu origin) | — |
| `app/deploy/seaweedfs/s3.json` | Kredensial dev SeaweedFS (bukan secret nyata) | — |
| `.env.example` | Referensi seluruh variabel `CAP_*` + variabel compose | — |
| `Makefile` | Perintah harian (`dev`, `migrate`, `test`, `docker-up`, …) | — |

---

## 2. Prasyarat

| Alat | Versi | Dipakai untuk |
| --- | --- | --- |
| Go | **1.24.3+** (`GOTOOLCHAIN=auto` boleh) | `make dev`, `make migrate`, `make build`, `make test` |
| Node.js + npm | **24+** (Docker memakai `node:24.22.1-alpine`) | `make dev` (Vite), `make build` |
| Docker + Docker Compose v2 | terbaru | jalur paling mudah (`make docker-up`) |
| `psql` / PostgreSQL 16 client | 16 | bootstrap database manual di §6 |
| `kubectl` | 1.28+ (opsional) | hanya untuk deploy GKE dan `make k8s-validate` |
| `python3` + PyYAML | — | dipakai `make k8s-validate` untuk parse YAML |

Catatan OS:

- **macOS/Windows:** Docker Desktop. `host.docker.internal` sudah tersedia untuk
  mock OIDC.
- **Linux:** tambahkan `host.docker.internal` ke `/etc/hosts` bila memakai
  compose + mock OIDC, atau ganti `CAP_OIDC_ISSUER` ke nama host yang bisa
  diakses browser dan container.
- Port yang dipakai lokal: `8080` (app), `5432` (Postgres), `8333`+`9333`
  (SeaweedFS), `1025`/`8025` (Mailpit), `9090` (mock OIDC), `5173` (Vite).

---

## 3. Quickstart — Docker Compose (paling mudah)

Tidak perlu memasang Go/Node/PostgreSQL.

```bash
# 1. Konfigurasi (dipakai compose DAN make dev/migrate/seed)
cp .env.example .env

# 2. Nyalakan stack (build image api + web)
make docker-up

# 3. Tunggu sehat, lalu cek
docker compose --env-file .env -f app/deploy/docker-compose.yml ps

# 4. Migration + seed (API TIDAK auto-migrate; CAP_MIGRATE_ON_START=false)
docker compose --env-file .env -f app/deploy/docker-compose.yml run --rm api migrate
docker compose --env-file .env -f app/deploy/docker-compose.yml run --rm api seed
```

URL lokal:

| Layanan | URL |
| --- | --- |
| Aplikasi (satu origin, lewat Caddy) | `http://localhost:8080` |
| Mailpit (inbox email) | `http://localhost:8025` |
| SeaweedFS S3 | `http://localhost:8333` |
| Mock OIDC (bukan Google) | `http://localhost:9090/default` |

Log dan berhenti:

```bash
docker compose --env-file .env -f app/deploy/docker-compose.yml logs -f api web caddy   # atau: make docker-logs
make docker-down            # stop + hapus container/jaringan, VOLUME TETAP disimpan
```

Hal penting:

- Compose memakai database `assessmentlab` yang di-bootstrap otomatis oleh
  `app/deploy/db/roles.sql` saat volume `pgdata` masih kosong.
- Nilai default compose adalah placeholder dev yang sudah dikenal (password
  `dev-*`, HMAC SeaweedFS, mock OIDC). Target `make docker-up`,
  `make docker-down`, `make docker-logs`, dan `make compose-config` otomatis
  menambahkan `--env-file .env` bila file itu ada, sehingga nilai di `.env`
  ikut mengisi interpolasi `${VAR}`. Untuk perintah `docker compose` mentah,
  sertakan `--env-file .env` seperti contoh di atas (atau pakai target `make`).
- `.env` **tidak** boleh berisi secret produksi dan sudah di-ignore git.
- Phase 3 lokal (dind + runner) hanya lewat profile `sandbox` dan bersifat
  privileged:
  `docker compose --env-file .env -f app/deploy/docker-compose.yml --profile sandbox up -d`.

---

## 4. Quickstart — lokal (Go + Vite)

Butuh PostgreSQL 16 yang bisa dijangkau dari mesin kamu (§6).

```bash
# 1. Env: make otomatis mengekspor isi .env ke proses anak
cp .env.example .env
#    sesuaikan minimal:
#      CAP_DATABASE_URL            role assessmentlab_app (runtime)
#      CAP_MIGRATION_DATABASE_URL  role assessmentlab_owner (migrate)
#      CAP_JWT_SECRET              >= 32 byte

# 2. Bootstrap database sekali (password tiga role)
psql -h localhost -U postgres -d postgres \
  -v owner_password="$OWNER_PASSWORD" \
  -v app_password="$APP_PASSWORD" \
  -v backup_password="$BACKUP_PASSWORD" \
  -f app/deploy/db/roles.sql

# 3. Migration (owner), seed, lalu jalankan API + Vite
make migrate
make seed
make dev                # API :8080 + Vite :5173 sekaligus
# atau terpisah: make dev-api / make dev-web
```

| Proses | Port | Catatan |
| --- | --- | --- |
| API Go | `8080` | `/healthz`, `/readyz`, seluruh `/api/v1/*` |
| Vite dev server | `5173` | mem-proxy `/api` dan `/healthz` ke `:8080` |
| Aplikasi yang dibuka browser | `5173` | origin browser = `:5173` |

**Kenapa origin berbeda?** Backend memeriksa `Origin` untuk refresh/logout dan
memakai `CAP_APP_PUBLIC_ORIGIN` sebagai acuan callback. Karena `make dev`
menyajikan SPA di `:5173`, target `dev`/`dev-api` menimpa tiga variabel berikut
setelah memuat `.env`:

- `CAP_APP_PUBLIC_ORIGIN=http://localhost:5173`
- `CAP_GOOGLE_REDIRECT_URL=http://localhost:5173/api/v1/auth/google/callback`
- `CAP_PORTAL_GOOGLE_REDIRECT_URL=http://localhost:5173/api/v1/portal/auth/google/callback`

Jalur Docker Compose/Caddy tetap satu origin di `:8080`, jadi memakai redirect
URI `:8080` seperti di `.env.example`. Compose dan ConfigMap produksi tidak
mewarisi override `:5173`.

---

## 5. Menyiapkan database sendiri

`app/deploy/db/roles.sql` idempoten: aman dijalankan berulang, tanpa secret di
dalam file (password lewat `psql -v`). Detail lengkap: `app/deploy/db/README.md`.

```bash
psql -v ON_ERROR_STOP=1 \
  -h <db-host> -U <admin-user> -d postgres \
  -v owner_password="$OWNER_PASSWORD" \
  -v app_password="$APP_PASSWORD" \
  -v backup_password="$BACKUP_PASSWORD" \
  -v database_name=assessmentlab \
  -f app/deploy/db/roles.sql
```

| Role | Dipakai oleh | Hak |
| --- | --- | --- |
| `assessmentlab_owner` | Job `migrate` saja | Pemilik database/schema, DDL penuh, semua tabel/fungsi/partisi |
| `assessmentlab_app` | API runtime (`CAP_DATABASE_URL`) | DML via default privileges; tanpa DDL; `UPDATE`/`DELETE` di `audit_logs` dicabut |
| `assessmentlab_backup` | CronJob backup (`BACKUP_DATABASE_URL`) | `SELECT` tabel + sequence saja |
| `cap_runner` (Phase 3, opsional) | runner | `SELECT` `code_submissions`/`candidate_attempts`/`group_questions`; `UPDATE` `code_submissions` |

Setelah migration pertama, jalankan `roles.sql` sekali lagi supaya bagian
"audit_logs append-only" aktif (script mendeteksi tabel yang sudah ada).

DSN:

```text
# lokal
postgres://assessmentlab_app:<pw>@localhost:5432/assessmentlab?sslmode=disable
# produksi (sertifikat server diperiksa)
postgres://assessmentlab_app:<pw>@<db-private-ip>:5432/assessmentlab?sslmode=verify-ca&sslrootcert=/etc/cloudsql/server-ca.pem
```

Dua DSN, dua peran:

- `CAP_DATABASE_URL` → role `assessmentlab_app`, dipakai server/seed/readiness.
- `CAP_MIGRATION_DATABASE_URL` → role `assessmentlab_owner`, dipakai
  `make migrate` dan Job migration Kubernetes. Bila kosong, `migrate` jatuh
  kembali ke `CAP_DATABASE_URL` (tidak disarankan).

Migration berjalan sebagai owner (advisory lock, `lock_timeout` 5 detik).
Seed idempoten dan aman diulang.

### Sudah punya PostgreSQL?

Lewati Docker Postgres: cukup jalankan `roles.sql` di server kamu, isi dua DSN
di `.env`, lalu `make migrate && make seed`. Bila server memakai TLS dengan CA
sendiri, pakai `sslmode=verify-ca` + `sslrootcert=<path>`.

### Hanya ingin PostgreSQL dari Docker?

```bash
# dengan .env dari quickstart (paling umum):
docker compose --env-file .env -f app/deploy/docker-compose.yml up -d postgres
# tanpa .env: hilangkan flag --env-file .env; compose memakai default dev
# Volume kosong => roles.sql otomatis dijalankan dengan password dev compose:
#   assessmentlab_app / dev-app-password
#   assessmentlab_owner / dev-owner-password
#   assessmentlab_backup / dev-backup-password
make migrate
make seed
```

---

## 6. Google OAuth

Login satu-satunya untuk back office dan portal adalah Google OpenID Connect,
dengan **satu** OAuth client dan **dua** redirect URI.

### Langkah di Google Cloud Console

1. Buat/pilih project Google Cloud.
2. **APIs & Services → OAuth consent screen**: pilih Audience (Internal untuk
   staf saja, atau External bila kandidat memakai akun Google pribadi). Scope
   cukup `openid`, `email`, `profile`.
3. **Credentials → Create credentials → OAuth client ID → Web application**.
4. Tambahkan **Authorized redirect URIs** persis (tanpa trailing slash):
   - Compose: `http://localhost:8080/api/v1/auth/google/callback`
   - Compose (portal): `http://localhost:8080/api/v1/portal/auth/google/callback`
   - Dev Vite: `http://localhost:5173/api/v1/auth/google/callback`
   - Dev Vite (portal): `http://localhost:5173/api/v1/portal/auth/google/callback`
   - Produksi: `https://<host>/api/v1/auth/google/callback` dan
     `https://<host>/api/v1/portal/auth/google/callback`
5. Salin Client ID + Client secret ke `.env`:

```bash
CAP_OIDC_ISSUER=https://accounts.google.com
CAP_GOOGLE_CLIENT_ID=<client-id>.apps.googleusercontent.com
CAP_GOOGLE_CLIENT_SECRET=<client-secret>
CAP_GOOGLE_REDIRECT_URL=http://localhost:5173/api/v1/auth/google/callback
CAP_PORTAL_GOOGLE_REDIRECT_URL=http://localhost:5173/api/v1/portal/auth/google/callback
CAP_BOOTSTRAP_SUPER_ADMIN_EMAIL=<email-kamu>@company.co.id
```

### Perilaku login pertama

- Saat startup, `CAP_BOOTSTRAP_SUPER_ADMIN_EMAIL` membuat satu `SUPER_ADMIN`
  berstatus **INVITED** bila belum ada Super Admin (idempoten). Login Google
  pertama mengaktifkannya menjadi **ACTIVE**.
- Pengguna internal lain harus diundang lebih dulu (menu Users) — email di luar
  whitelist ditolak dengan `AUTH_NOT_WHITELISTED` dan diarahkan ke
  `/access-denied`.
- Kandidat login lewat portal dengan akun Google yang emailnya terdaftar sebagai
  kandidat aktif pada group `PUBLISHED`. Penolakan menuju `/portal/denied`.
- Bila akun Google dibuat ulang (Google `sub` baru untuk email sama), sistem
  menolak login (`sub_mismatch`) sampai binding di-reset oleh admin database.

**Mock OIDC lokal:** stack compose memakai `ghcr.io/navikt/mock-oauth2-server`
di `:9090`, bukan Google. Jangan memakai nilai `mock-client`/`mock-secret` di
production.

Troubleshooting cepat: `redirect_uri_mismatch` = URI di console tidak sama
persis dengan env; login ditolak = email belum diundang/`DISABLED`; cookie tidak
terpasang = origin browser tidak cocok dengan `CAP_APP_PUBLIC_ORIGIN`.

---

## 7. Object storage S3

| Kebutuhan | Lokal (compose) | Produksi |
| --- | --- | --- |
| Endpoint | `http://localhost:8333` (SeaweedFS) | endpoint S3-compatible, mis. `https://storage.googleapis.com` |
| Bucket | `cap-media` (dibuat otomatis) | bucket privat milikmu |
| Kredensial | `assessmentlab-local` / `assessmentlab-local-secret` | pasangan kunci HMAC service account media |
| Path-style | `true` | `true` (Cloud Storage menerimanya) |

- `CAP_S3_FORCE_PATH_STYLE=true` dipakai untuk kompatibilitas.
- `CAP_S3_PUBLIC_ORIGIN` adalah origin untuk presigned URL (API) dan, di
  container web, menyempitkan `img-src` CSP ke path bucket.
- `CAP_S3_AUTO_CREATE_BUCKET=true` **hanya untuk lokal**; di produksi bucket
  dibuat saat setup dan nilainya `false`.
- `CAP_MEDIA_ENABLED` mengatur registrasi endpoint media: `false` berarti
  `POST /api/v1/media` dan `GET /api/v1/media/{id}` tidak terdaftar (404).
  `<PLACEHOLDER>` compose lokal menyetel `true`; ConfigMap produksi `false`
  sampai milestone media diaktifkan.
- `/readyz` memanggil `HeadBucket`; kredensial yang tidak boleh membaca metadata
  bucket membuat readiness 503.

---

## 8. SMTP

- **Lokal:** Mailpit menerima semua email (SMTP `localhost:1025`, UI
  `http://localhost:8025`, tanpa TLS/auth). Compose mengarahkan
  `CAP_SMTP_HOST=mailpit`.
- **Produksi:** Google Workspace SMTP relay, mis. `smtp-relay.gmail.com:587`
  dengan `CAP_SMTP_TLS_MODE=starttls` dan `CAP_SMTP_FROM` di domain perusahaan.
  `none` ditolak saat `CAP_ENV=production`.
- Autentikasi opsional: kosongkan `CAP_SMTP_USERNAME`/`CAP_SMTP_AUTH_SECRET`
  bila relay mengenali alamat NAT statis; isi keduanya bila relay memakai auth.
- Bila SMTP tidak dikonfigurasi, email hasil ujian tidak terkirim: pesan outbox
  tertahan `PENDING` dan bisa menjadi `DEAD` setelah percobaan maksimum.

---

## 9. Environment variables

Referensi lengkap ada di `.env.example` (komentar produksi per baris).

### Core

| Variabel | Produksi | Secret | Default | Arti |
| --- | --- | --- | --- | --- |
| `CAP_ENV` | wajib `production` | tidak | `local` | `production` mengaktifkan validasi ketat |
| `CAP_HTTP_PORT` | tidak | tidak | `8080` | port HTTP API |
| `CAP_LOG_LEVEL` | tidak | tidak | `debug` (prod `info`) | level `zap` |
| `CAP_APP_PUBLIC_ORIGIN` | wajib | tidak | `http://localhost:8080` | origin publik; cek Origin + callback |
| `CAP_TRUSTED_PROXY_CIDRS` | wajib diisi sesuai LB | tidak | loopback+privat | CIDR proxy yang boleh mengisi X-Forwarded-For |

### Database

| Variabel | Produksi | Secret | Default | Arti |
| --- | --- | --- | --- | --- |
| `CAP_DATABASE_URL` | wajib | ya | DSN lokal app | runtime, role `assessmentlab_app` |
| `CAP_MIGRATION_DATABASE_URL` | wajib (Job) | ya | DSN lokal owner | `migrate`, role `assessmentlab_owner` |
| `CAP_MIGRATE_ON_START` | `false` | tidak | `false` | migrasi saat startup (lokal saja) |
| `CAP_ANALYTICS_DATABASE_URL` | opsional | ya | kosong | read replica analytics (Phase 3) |

### Object storage

| Variabel | Produksi | Secret | Default | Arti |
| --- | --- | --- | --- | --- |
| `CAP_S3_ENDPOINT` | wajib | tidak | `http://localhost:8333` | endpoint S3-compatible |
| `CAP_S3_REGION` | tidak | tidak | `us-east-1` | region untuk SigV4 |
| `CAP_S3_BUCKET` | tidak | tidak | `cap-media` | bucket media |
| `CAP_S3_ACCESS_KEY` / `CAP_S3_SECRET_KEY` | wajib | ya | kredensial dev | pasangan HMAC |
| `CAP_S3_FORCE_PATH_STYLE` | tidak | tidak | `true` | URL path-style |
| `CAP_S3_PUBLIC_ORIGIN` | tidak | tidak | `http://localhost:8333` | origin presigned URL / CSP |
| `CAP_S3_AUTO_CREATE_BUCKET` | `false` | tidak | `true` lokal | buat bucket otomatis |
| `CAP_MEDIA_ENABLED` | `false` sampai milestone | tidak | `true` lokal | registrasi endpoint media |
| `CAP_MEDIA_MAX_BYTES` | tidak | tidak | `2097152` | batas upload (2 MiB) |

### Auth / OIDC / portal

| Variabel | Produksi | Secret | Default | Arti |
| --- | --- | --- | --- | --- |
| `CAP_OIDC_ISSUER` | tidak | tidak | mock lokal | issuer OIDC (`https://accounts.google.com`) |
| `CAP_GOOGLE_CLIENT_ID` | wajib | ya | `mock-client` | OAuth client id |
| `CAP_GOOGLE_CLIENT_SECRET` | wajib | ya | `mock-secret` | OAuth client secret |
| `CAP_GOOGLE_REDIRECT_URL` | wajib | tidak | `:8080` callback | callback back office |
| `CAP_PORTAL_GOOGLE_REDIRECT_URL` | wajib | tidak | `:8080` callback | callback portal |
| `CAP_JWT_SECRET` | wajib (>=32 byte) | ya | dev placeholder | tanda tangan JWT + kunci cookie `cap_oauth` |
| `CAP_BOOTSTRAP_SUPER_ADMIN_EMAIL` | opsional | tidak | kosong | Super Admin awal (INVITED) |

### Email

| Variabel | Produksi | Secret | Default | Arti |
| --- | --- | --- | --- | --- |
| `CAP_SMTP_HOST` / `CAP_SMTP_PORT` | tidak | tidak | `localhost`/`1025` | host & port relay |
| `CAP_SMTP_TLS_MODE` | wajib `starttls`/`tls` | tidak | `none` | mode TLS SMTP |
| `CAP_SMTP_FROM` | tidak | tidak | contoh lokal | header From |
| `CAP_SMTP_USERNAME` / `CAP_SMTP_AUTH_SECRET` | hanya bila relay auth | ya | kosong | kredensial SMTP |

### Phase 3 / runner / HRIS

| Variabel | Produksi | Secret | Default | Arti |
| --- | --- | --- | --- | --- |
| `CAP_HRIS_WEBHOOK_URL` | opsional | tidak | kosong | endpoint webhook hasil (wajib https di prod) |
| `CAP_HRIS_WEBHOOK_SECRET` | wajib bila URL diisi | ya | kosong | shared secret `X-CAP-Signature` |
| `CAP_RUNNER_DRIVER` | `docker` | tidak | `docker` | hanya driver docker |
| `CAP_RUNNER_DOCKER_HOST` | — | tidak | `tcp://dind:2376` | endpoint dind (bukan socket host) |
| `CAP_RUNNER_CONCURRENCY` | tidak | tidak | `2` | eksekusi paralel per replika |

### Test-only

`CAP_TEST_REFRESH_REUSE_GRACE`, `CAP_TEST_AUTH_RATE_LIMIT_PER_MIN`,
`CAP_TEST_EXAM_MINUTE_SECONDS` — hanya berlaku bila `CAP_ENV=test`.

### Compose-only

`COMPOSE_POSTGRES_PORT`, `COMPOSE_POSTGRES_ADMIN_PASSWORD`,
`COMPOSE_DB_{OWNER,APP,BACKUP,RUNNER}_PASSWORD`, port SeaweedFS/Mailpit/mock
OIDC, dan `COMPOSE_HTTP_PORT` tidak dibaca aplikasi; hanya untuk compose lokal.
`VITE_API_BASE_URL=/api/v1` adalah build-arg relatif (satu origin).
`BACKUP_DATABASE_URL` + `RCLONE_CONFIG_*` hanya untuk backup, tidak dibaca API.

---

## 10. Menjalankan & verifikasi

Cek cepat tanpa login (semua ini memang publik/semi-publik di lokal):

```bash
curl -i http://localhost:8080/healthz    # 200, liveness in-process
curl -i http://localhost:8080/readyz     # 200, database + object store dicek (<=3s)
curl -i http://localhost:8080/api/v1/candidates   # 401 application/problem+json
```

Checklist manual:

1. `/healthz` dan `/readyz` menjawab 200 (`/readyz` 503 = DB atau bucket).
2. Login Super Admin dengan akun `CAP_BOOTSTRAP_SUPER_ADMIN_EMAIL`.
3. Users: undang satu pengguna baru (status `INVITED`), login → `ACTIVE`.
4. Divisi & kategori: buat satu divisi dan kategori.
5. Kandidat: buat, edit (optimistic lock), deactivate, lalu anonymize (PII).
6. Bank soal: buat soal MCQ/Essay/Weighted/Coding; upload gambar bila
   `CAP_MEDIA_ENABLED=true`.
7. Assessment group: tambah kandidat + soal, atur bagian, publish (snapshot),
   cek fase `UPCOMING/ONGOING/ENDED`.
8. Portal: login kandidat, setujui aturan, mulai attempt, simpan jawaban,
   submit; cek monitor dan penilaian essay di back office.
9. Analytics/export (Phase 3): lihat agregat group, unduh CSV, cek outbox email
   (Mailpit lokal).
10. Coding (Phase 3): butuh runner; lihat `app/runner/README.md` dan §11.

---

## 11. Produksi Kubernetes

Panduan detail (placeholder, urutan apply, restore backup) ada di
`app/deploy/k8s/README.md`. Ringkasan:

```bash
# 1. Image (tag versi, jangan `latest`)
REG=<registry>; TAG=<versi>
docker build -t "$REG/assessmentlab-api:$TAG" app/backend
docker build -t "$REG/assessmentlab-web:$TAG" app/frontend
docker push "$REG/assessmentlab-api:$TAG"
docker push "$REG/assessmentlab-web:$TAG"
# Phase 3:
# docker build -t "$REG/assessmentlab-runner:$TAG" app/runner && docker push ...

# 2. Ganti semua <PLACEHOLDER> di app/deploy/k8s/01-configmap.yaml dan isi Secret
#    (External Secrets di production, 02-secret.example.yaml hanya boot pertama).

# 3. Migration Job dulu, tunggu selesai
kubectl apply -f app/deploy/k8s/06-api-migration-job.yaml
kubectl -n assessmentlab wait --for=condition=complete job/assessmentlab-db-migrate-<TAG> --timeout=5m

# 4. Workload + edge
kubectl apply -k app/deploy/k8s
kubectl apply -f app/deploy/k8s/09-gateway.yaml

# 5. Verifikasi (probe TIDAK publik)
kubectl -n assessmentlab port-forward deploy/assessmentlab-api 8080:8080
curl -i http://127.0.0.1:8080/healthz
curl -i http://127.0.0.1:8080/readyz
```

- Arahkan `CAP_DATABASE_URL` (Secret `assessmentlab-secrets`) dan
  `CAP_MIGRATION_DATABASE_URL`/`CAP_DATABASE_URL` owner (Secret
  `assessmentlab-db-owner`) ke database kamu. Opsi: private IP +
  `sslmode=verify-ca` dengan ConfigMap CA, atau Cloud SQL Auth Proxy.
- Gateway hanya me-route `/api` dan `/`; `/healthz` dan `/readyz` tidak pernah
  diekspos ke internet (load balancer memakai `HealthCheckPolicy` ke `/readyz`).
- `CronJob assessmentlab-backup` berjalan 02:00 `Asia/Jakarta`: `pg_dump` role
  backup → gzip → rclone crypt, dengan `--s3-no-check-bucket`.
- Phase 3 (sandbox) **tidak** ikut `kustomization.yaml`: apply
  `11-sandbox-namespace.yaml`, `12-runner-deployment.yaml`,
  `13-sandbox-networkpolicy.yaml` terpisah. Butuh node pool ber-taint,
  Dataplane V2, dan isolasi kernel (gVisor/microVM) sebelum soal coding dipakai
  di ujian nyata.
- Rollback = deploy ulang tag image sebelumnya; migration bersifat
  expand-and-contract (bukan `goose down`).

---

## 12. Troubleshooting

| Gejala | Penyebab | Solusi |
| --- | --- | --- |
| API tidak mau start, log `... is required in production` | variabel wajib kosong saat `CAP_ENV=production` | isi ConfigMap/Secret sesuai §9, rollout ulang |
| `CAP_JWT_SECRET must be at least 32 bytes` | secret terlalu pendek | `openssl rand -base64 48` |
| `/readyz` 503 `checks.database` gagal | DSN salah, CA tidak terpasang, DB tidak terjangkau | cek `CAP_DATABASE_URL`, file CA di `/etc/cloudsql`, status DB |
| `/readyz` 503 `checks.object_store` gagal | kredensial/bucket salah, `HeadBucket` ditolak | cek `CAP_S3_*`, izin baca metadata bucket |
| `make migrate` permission denied / tidak bisa DDL | memakai role app | isi `CAP_MIGRATION_DATABASE_URL` dengan role owner |
| `audit_logs` masih bisa UPDATE/DELETE | bagian pasca-migration belum dijalankan | jalankan `roles.sql` lagi setelah migrate |
| Login ditolak `AUTH_NOT_WHITELISTED` | email belum diundang | undang lewat menu Users, lalu login ulang |
| `redirect_uri_mismatch` | URI di Google Console ≠ env | samakan persis (skema, host, port, path) |
| Refresh/logout 403 | `Origin` browser ≠ `CAP_APP_PUBLIC_ORIGIN` | pakai origin yang benar; `make dev` sudah menimpa ke `:5173` |
| Cookie `cap_rt` tidak tersimpan | beda origin/port, atau `Secure` di HTTP | akses lewat satu origin (`:8080` compose, `:5173` dev) |
| Presigned URL 403 | HMAC salah/rotasi, bucket salah | perbarui kunci, cek bucket dan `CAP_S3_PUBLIC_ORIGIN` |
| Endpoint media 404 | `CAP_MEDIA_ENABLED=false` | set `true` (lokal) setelah bucket siap |
| `port is already allocated` | port lokal dipakai | hentikan proses lain atau ubah `COMPOSE_*_PORT` |
| `go: module requires Go 1.24` | Go terlalu lama | pasang Go 1.24.3+ atau `GOTOOLCHAIN=auto` |
| Vite/`npm ci` gagal | Node terlalu lama | pakai Node 24+ |
| Ingin reset total data lokal | state ada di volume | `make docker-down && docker volume rm assessmentlab_pgdata assessmentlab_seaweedfs-data` (hapus permanen) |

---

## 13. Perintah Make

| Perintah | Fungsi |
| --- | --- |
| `make help` | daftar perintah |
| `make dev` | API `:8080` + Vite `:5173` (memuat `.env`, origin `:5173`) |
| `make dev-api` | hanya API Go (memuat `.env`, origin `:5173`) |
| `make dev-web` | hanya Vite dev server |
| `make build` | `go build ./...` + `npm run build` (tsc + vite) |
| `make test` | `go test ./...` + `npm run test --if-present` |
| `make lint` | `go vet ./...` + `npm run lint --if-present` |
| `make migrate` | sub-command `migrate` (owner DSN) |
| `make seed` | sub-command `seed` (idempoten) |
| `make docker-up` | compose up + build (api, web, postgres, S3, mailpit, OIDC, caddy) |
| `make docker-down` | compose down (volume tetap) |
| `make docker-logs` | log `api web caddy` |
| `make compose-config` | validasi `docker-compose.yml` |
| `make k8s-validate` | `kubectl kustomize` + parse semua YAML manifest |

---

## 14. Keamanan & batasan

- **Tidak ada secret di Git.** `.env`, `*.pem`, `*.key`, dan dump database
  di-ignore; produksi memakai Secret Manager + External Secrets Operator.
- **Satu origin** (Caddy lokal / Gateway produksi): tanpa CORS, cookie
  same-site; HTTP dialihkan 301 ke HTTPS dengan HSTS di edge.
- **Probe tidak publik**; health check load balancer memakai `/readyz`.
- **Audit append-only**: role app tidak bisa `UPDATE`/`DELETE` `audit_logs`.
- **PII**: masking untuk role `VIEWER`, anonymization permanen untuk UU PDP;
  log tidak memuat email/nomor telepon/jawaban/source code.
- **Container non-root**, root filesystem read-only, capability di-drop,
  `seccompProfile: RuntimeDefault`; sandbox di namespace terpisah.
- **Belum diuji live**: Google OAuth, SMTP relay Workspace, dan GKE. Repo hanya
  menyiapkan manifest/konfigurasi; resource cloud tetap milikmu.
- **Kode kandidat** tidak boleh dijalankan di produksi tanpa isolasi kernel
  (gVisor/microVM) dan kebijakan NetworkPolicy yang sudah diterapkan.
- Repo tidak membuat VPC, cluster, instance DB, bucket, DNS, TLS, relay email,
  OAuth client, maupun alerting.
