# Kubernetes / GKE deployment

Minimal, dependency-free manifests for the `assessmentlab` namespace. This repo
wires configuration only — you bring the cluster, the database, the bucket, DNS,
TLS and the OAuth client.

Tested reference targets (TRD 7.3): GKE Standard, Gateway API
(`gke-l7-global-external-managed`), PostgreSQL 16 (Cloud SQL or self-hosted),
S3-compatible object storage, Google OIDC, External Secrets Operator.

## Files

| File | Purpose | In kustomization? |
| --- | --- | --- |
| `00-namespace.yaml` | namespace `assessmentlab` | yes |
| `01-configmap.yaml` | non-secret `CAP_*` values | yes |
| `02-secret.example.yaml` | the four app Secrets for manual/first boot | **no** |
| `external-secrets.example.yaml` | SecretStore + ExternalSecrets (production path) | **no** |
| `06-api-migration-job.yaml` | one migration Job per release (`args: ["migrate"]`) | yes |
| `07-api-deployment.yaml` | API Deployment + Service | yes |
| `08-web-deployment.yaml` | web Deployment + Service | yes |
| `09-gateway.yaml` | Gateway, HTTPRoutes, HealthCheckPolicy, GCPBackendPolicy | **no** (apply separately) |
| `10-runner-db-init-job.yaml` | local-only `cap_runner` job | **no** (local only) |
| `11-sandbox-namespace.yaml` | Phase 3 namespace, runner-config, runner secret example | **no** |
| `12-runner-deployment.yaml` | Phase 3 dind + runner | **no** |
| `13-sandbox-networkpolicy.yaml` | Phase 3 deny-all + narrow egress | **no** |
| `14-backup-cronjob.yaml` | encrypted nightly `pg_dump` → rclone crypt | yes |
| `15-pdb.yaml` | `minAvailable: 1` for api + web | yes |

`kustomization.yaml` intentionally excludes the sandbox and the Gateway: the
sandbox lives in its own namespace, and the Gateway needs a platform-provided
GatewayClass and an existing TLS certificate.

## 1. Required placeholders

Replace every `<PLACEHOLDER>` before applying. This is the complete list:

| Placeholder | Where | Example / meaning |
| --- | --- | --- |
| `<APP_HOST>` | `01-configmap.yaml`, `09-gateway.yaml` | `assessment.company.co.id` (DNS A record → static IP) |
| `<BUCKET_REGION>` | `01-configmap.yaml`, secret example | `asia-southeast2` |
| `<BUCKET_MEDIA>` | `01-configmap.yaml`, `08-web-deployment.yaml` | media bucket name |
| `<STATIC_GATEWAY_IP>` | `01-configmap.yaml` | the reserved global IP (also in `CAP_TRUSTED_PROXY_CIDRS`) |
| `<SUPER_ADMIN_EMAIL>` | `01-configmap.yaml` | first Super Admin address |
| `<COMPANY_DOMAIN>` | `01-configmap.yaml` (SMTP From) | `company.co.id` |
| `<IMAGE_REGISTRY>` | `06`, `07`, `08`, `12`, `kustomization.yaml` | e.g. `asia-southeast2-docker.pkg.dev/<project-id>/assessmentlab` |
| `<RELEASE_TAG>` | `06`, `07`, `08`, `12`, `kustomization.yaml` | a version tag — never `latest` |
| `<GATEWAY_CLASS>` | `09-gateway.yaml` | `gke-l7-global-external-managed` (or `-regional-` variant) |
| `<STATIC_IP_NAME>` | `09-gateway.yaml` | named global static address |
| `<TLS_SECRET_NAME>` | `09-gateway.yaml` | `assessmentlab-tls` (cert-manager/Certificate Manager) |
| `<PROJECT_ID>`, `<CLUSTER_NAME>`, `<CLUSTER_LOCATION>` | `external-secrets.example.yaml` | Workload Identity details |
| `<APP_GSA_EMAIL>`, `<RUNNER_GSA_EMAIL>` | `external-secrets.example.yaml` | GCP service accounts for ESO |
| `<DB_HOST>`, `<*_DB_PASSWORD>` | `02-secret.example.yaml`, `11-sandbox-namespace.yaml` | your database |
| `<MEDIA_HMAC_*>` / `<BACKUP_HMAC_*>` | `02-secret.example.yaml` | S3-interop HMAC keys |
| `<RCLONE_OBSCURED_PASSPHRASE>` | `02-secret.example.yaml` | output of `rclone obscure <passphrase>` |
| `<DB_PRIVATE_IP_CIDR>`, `<PRIVATE_GOOGLE_APIS_CIDR>` | `13-sandbox-networkpolicy.yaml` | e.g. `10.0.0.0/24`, `199.36.153.8/30` |

Secrets are never committed: `.env` and `*.pem` are git-ignored.

## 2. Point `CAP_DATABASE_URL` at your own PostgreSQL

The manifests assume nothing about the database host. Choose one option:

**A. Private IP + server CA (recommended).** Put the CA certificate into a
ConfigMap and reference it from the DSN; uncomment the `cloudsql-ca` volume and
volumeMount in `06`, `07`, `14`:

```bash
kubectl -n assessmentlab create configmap assessmentlab-db-ca \
  --from-file=server-ca.pem=/path/to/server-ca.pem
```

```
CAP_DATABASE_URL=postgres://assessmentlab_app:<pw>@<private-ip>:5432/assessmentlab?sslmode=verify-ca&sslrootcert=/etc/cloudsql/server-ca.pem
```

Use `sslmode=require` only if the CA is unavailable; `verify-ca` is the target.

**B. Cloud SQL Auth Proxy sidecar.** Add the proxy container to the API, web is
unaffected, and use `host=127.0.0.1` in the DSN with `sslmode=disable`
(the proxy already provides an encrypted, authenticated tunnel). Keep the CA
option above if you also want a direct connection.

**C. Self-hosted PostgreSQL.** Same DSN shape; ensure the cluster can route to
the private address, and (Phase 3) that `<DB_PRIVATE_IP_CIDR>` in
`13-sandbox-networkpolicy.yaml` covers it.

Whichever you pick, the roles and grants come from `app/deploy/db/roles.sql`
(see `app/deploy/db/README.md`) — run it before the migration Job.

## 3. Images

```bash
REG=<IMAGE_REGISTRY>          # e.g. asia-southeast2-docker.pkg.dev/<project-id>/assessmentlab
TAG=<version>                 # never `latest`

docker build -t "$REG/assessmentlab-api:$TAG" app/backend
docker build -t "$REG/assessmentlab-web:$TAG" app/frontend
docker push "$REG/assessmentlab-api:$TAG"
docker push "$REG/assessmentlab-web:$TAG"
# Phase 3 only:
# docker build -t "$REG/assessmentlab-runner:$TAG" app/runner && docker push ...
```

Mirror the sandbox runtime images (`python`, `node`, `golang`, `eclipse-temurin`,
`docker:29-dind`) into the same registry if your nodes cannot pull from Docker Hub.

## 4. Secrets: External Secrets vs manual

**Production — External Secrets Operator:**

```bash
kubectl apply -f app/deploy/k8s/external-secrets.example.yaml   # after replacing placeholders
kubectl -n assessmentlab wait --for=condition=Ready externalsecret --all --timeout=2m
kubectl -n assessmentlab-sandbox wait --for=condition=Ready externalsecret --all --timeout=2m
```

Five Secret Manager objects: `assessmentlab-secrets`, `assessmentlab-db-owner`,
`assessmentlab-backup-db`, `assessmentlab-backup-secrets`, `runner-secrets`.
One `SecretStore` per namespace — the sandbox reader cannot read app secrets.

**First boot / no operator — manual Secrets:**

```bash
kubectl apply -f app/deploy/k8s/02-secret.example.yaml   # after replacing placeholders
```

Never use the manual file for a real production deployment; it exists for
bootstrapping and for local clusters.

## 5. Apply order

```bash
# 0. Prerequisites (yours): cluster, ESO, GatewayClass, TLS certificate.
kubectl apply -f app/deploy/k8s/00-namespace.yaml
kubectl apply -f app/deploy/k8s/01-configmap.yaml
kubectl -n assessmentlab create configmap assessmentlab-db-ca --from-file=server-ca.pem   # optional (option A)

# 1. Secrets (choose one path from section 4).
kubectl apply -f app/deploy/k8s/external-secrets.example.yaml
kubectl -n assessmentlab wait --for=condition=Ready externalsecret --all --timeout=2m

# 2. Schema. One Job per release; wait for completion.
kubectl apply -f app/deploy/k8s/06-api-migration-job.yaml
kubectl -n assessmentlab wait --for=condition=complete job/assessmentlab-db-migrate-<RELEASE_TAG> --timeout=5m

# 3. Database hardening after the first migration (audit_logs append-only,
#    optional cap_runner). Re-run app/deploy/db/roles.sql as documented.

# 4. Workloads.
kubectl apply -k app/deploy/k8s          # api, web, backup CronJob, PDBs
kubectl apply -f app/deploy/k8s/09-gateway.yaml
kubectl -n assessmentlab rollout status deployment/assessmentlab-api
kubectl -n assessmentlab rollout status deployment/assessmentlab-web
```

Every release: **migration Job first (new name), then rollout**. Rollback =
redeploy the previous image tag; migrations are expand-and-contract, never
`goose down` in production.

Phase 3 (sandbox) afterwards:

```bash
kubectl apply -f app/deploy/k8s/11-sandbox-namespace.yaml
kubectl apply -f app/deploy/k8s/12-runner-deployment.yaml
kubectl apply -f app/deploy/k8s/13-sandbox-networkpolicy.yaml
```

## 6. Verifying probes and edge

```bash
# In-cluster probes (these are NOT exposed on the public host).
kubectl -n assessmentlab port-forward deploy/assessmentlab-api 8080:8080 &
curl -i http://127.0.0.1:8080/healthz     # 200, in-process liveness
curl -i http://127.0.0.1:8080/readyz      # 200: checks.database + checks.object_store = ok

# Edge: one origin, HTTP redirects, HSTS present.
curl -I http://<APP_HOST>                 # 301 -> https
curl -I https://<APP_HOST>                # 200 + Strict-Transport-Security
curl -s https://<APP_HOST>/readyz -o /dev/null -w '%{http_code}\n'   # 404 (not routed)

# Load balancer health check must be /readyz (HealthCheckPolicy), otherwise the
# LB probes `/` and the API answers 404 -> backend considered unhealthy.
kubectl -n assessmentlab get healthcheckpolicy,gcpbackendpolicy
```

`/readyz` returning 503 means the DB or the object store is unreachable within
3 seconds (`checks.database`, `checks.object_store`). `shutting_down` is normal
during a rollout.

## 7. Backup and restore (outline)

Tier 1: the managed database's automatic daily backup + point-in-time recovery
(this repo cannot configure it — do it in your provider console).

Tier 2: `CronJob assessmentlab-backup`, 02:00 Asia/Jakarta, `pg_dump
--no-owner --no-privileges | gzip -9` then `rclone copy --immutable
--s3-no-check-bucket` through a `crypt` remote. Retention (30 days) is a bucket
lifecycle rule in the separate backup project/bucket, never a delete here.

Manual run and restore:

```bash
# Trigger a backup now.
kubectl -n assessmentlab create job --from=cronjob/assessmentlab-backup backup-manual-$(date +%s)

# List and restore the newest dump into an EMPTY, freshly bootstrapped database
# (run app/deploy/db/roles.sql sections 1–2 first so default privileges apply).
rclone lsf backup:
rclone cat "backup:assessmentlab-<UTC>.sql.gz" | gunzip \
  | psql -v ON_ERROR_STOP=1 --single-transaction "<owner DSN to the target DB>"
```

After a restore: re-run the audit-log hardening section of `roles.sql`, then
point `CAP_DATABASE_URL` / `BACKUP_DATABASE_URL` at the restored instance and
roll out. Keep the old instance for investigation; PITR restore creates a new one.

## 8. Deliberately NOT provisioned here

Network (VPC/subnets/Cloud NAT/private services access), the Kubernetes cluster
and node pools, the PostgreSQL instance, the media and backup buckets, DNS
records, TLS certificates, the SMTP relay, the Google OAuth client, the media
service account and its HMAC keys, and Cloud Monitoring alerts. All of these are
created by you in the provider console or your own IaC; these manifests only
consume the resulting names, addresses and secrets.
