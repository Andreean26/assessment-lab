# AssessmentLab runner (Phase 3)

Standalone Go worker that executes untrusted candidate code for
`code_submissions` and stores verdicts. It is deliberately separate from the API
binary: the API never runs candidate code, and this service holds only the
`cap_runner` database role.

## What it does

1. Claims one `QUEUED` row from `code_submissions` with
   `FOR UPDATE SKIP LOCKED`, prioritising `SCORE` over `RUN`, and leases it for
   2 minutes (`attempt_count` is incremented on each claim).
2. Reads the frozen `group_questions.snapshot` for the attempt's question.
   `RUN` executes visible test cases only; `SCORE` executes all of them.
3. Creates one disposable container per test case through the official `docker`
   CLI against the dind endpoint.
4. Compiles `GO` and `JAVA` once per submission in an isolated build container.
   A build failure stores `COMPILATION_ERROR` for every test case.
5. Stores `results`, `passed_count`, `total_count`, `COMPLETED` or `ERROR`.
   It never changes `candidate_answers`; the API sweeper applies
   `floor(points * passed / total)` later.
6. Requeues infrastructure failures. After the third failed claim the row is
   marked `ERROR`, and a failed `SCORE` is graded manually by an Admin.

## Configuration

| Variable | Default | Meaning |
| --- | --- | --- |
| `CAP_DATABASE_URL` | required | PostgreSQL DSN for the `cap_runner` role (`sslmode=verify-ca` in production) |
| `CAP_RUNNER_DRIVER` | `docker` | Only `docker`; `kubernetes` is rejected at startup |
| `CAP_RUNNER_DOCKER_HOST` | `tcp://dind:2376` | dind endpoint. Must be `tcp://` or `http(s)://`; unix/host sockets are rejected |
| `CAP_RUNNER_DOCKER_TLS_VERIFY` | `true` | Verify the dind TLS certificate |
| `CAP_RUNNER_DOCKER_CERT_PATH` | `/certs` | Directory containing `ca.pem`, `cert.pem`, `key.pem` |
| `CAP_RUNNER_CONCURRENCY` | `2` | Parallel submissions per replica (1–32) |
| `CAP_RUNNER_LEASE_SECONDS` | `120` | Claim lease; renewed before every test case |

The runner logs JSON through `zap`. Logged fields are identifiers, kind,
language, attempt, passed/total, duration, and status. Candidate source code and
container stdout/stderr are **never** logged; previews are stored only in
`code_submissions.results`.

## Test-case execution profile

```
--network none
--cap-drop ALL
--security-opt no-new-privileges
--read-only
--tmpfs /tmp:rw,noexec,nosuid,size=16m
--memory 256m --memory-swap 256m
--cpus 0.5
--pids-limit 64
--user 65534:65534
```

Each test gets a fresh container, receives the test input on stdin, and has a
5-second wall-clock budget. The container is force-removed afterwards, including
after a timeout. `docker inspect` records `State.OOMKilled` so a 137 exit can be
reported as `MEMORY_LIMIT_EXCEEDED` instead of a generic runtime error.

Interpreted languages (`PYTHON`, `JAVASCRIPT`) receive source through a
read-only volume at `/work`; this keeps stdin free for the test input.

`GO` and `JAVA` are built once in a separate container (`--network none`,
10-second timeout, read-only root, 512 MiB, 1 CPU, 128 PIDs). The artifact is
written to a Docker volume mounted read-only at `/out` for every test container:
`/out/program` for Go, `/out/Main.class` for Java with
`-XX:+UseSerialGC -Xms32m -Xmx128m -XX:ActiveProcessorCount=1
-XX:CICompilerCount=1`.

Build and source-writer containers run as root **only** because they must write
a root-owned Docker volume; they still run with `--cap-drop ALL`,
`no-new-privileges`, no network, and a read-only root filesystem. Execution
containers always run as `65534:65534`. The runner never mounts the host Docker
socket.

## Verdicts and output handling

Order of precedence: `TIME_LIMIT_EXCEEDED`, `MEMORY_LIMIT_EXCEEDED`,
`RUNTIME_ERROR`, `WRONG_ANSWER` (stdout exceeded 64 KiB), then exact comparison.

stdout is compared after end-of-line normalization only: CRLF and lone CR become
LF, and trailing LF characters are ignored. Leading and internal whitespace
remain significant, so `5\n` equals `5` but `5 ` does not. Both streams are
capped at 64 KiB; previews stored in JSON are at most 4 KiB.

## Images

| Language | Image |
| --- | --- |
| `PYTHON` | `python:3.14-slim` |
| `JAVASCRIPT` | `node:24-alpine` |
| `GO` | `golang:1.26-alpine` |
| `JAVA` | `eclipse-temurin:21-jdk-alpine` |

Mirror these into Artifact Registry and pin them by digest for production. Only
the standard library of each language is available.

## Database role

```sql
GRANT CONNECT ON DATABASE assessmentlab TO cap_runner;
GRANT USAGE ON SCHEMA public TO cap_runner;
GRANT SELECT ON code_submissions, candidate_attempts, group_questions TO cap_runner;
GRANT UPDATE ON code_submissions TO cap_runner;
```

No DDL, no `candidate_answers` access, no audit-log access.

## Local run against dind

```bash
# 1. Dedicated dind daemon; never the host socket. For a local loop the TLS
#    directory is left empty, which exposes plain TCP on 2376.
docker run -d --name cap-dind --privileged -p 2376:2376 \
  -e DOCKER_TLS_CERTDIR= \
  docker:29-dind

# 2. Runner.
go build -o bin/runner ./cmd/runner
CAP_DATABASE_URL='postgres://cap_runner:...@localhost:5432/assessmentlab?sslmode=disable' \
CAP_RUNNER_DOCKER_HOST='tcp://127.0.0.1:2376' \
CAP_RUNNER_DOCKER_TLS_VERIFY=false \
CAP_RUNNER_CONCURRENCY=2 \
./bin/runner
```

For a TLS dind, drop `DOCKER_TLS_CERTDIR=` and instead mount a certificate
volume at `/certs`. The generated client files live in `/certs/client`, so set
`CAP_RUNNER_DOCKER_CERT_PATH=/certs/client` and keep TLS verification enabled.

In Kubernetes the runner and `docker:29-dind` share a pod; the certificate
directory is an `emptyDir`/secret mounted into both containers, and the pod has
`automountServiceAccountToken: false`. Production must use gVisor (GKE Sandbox)
or the sandbox node pool until the Kubernetes driver exists.

## Build and test

```bash
gofmt -l .
go vet ./...
go build ./...
go test ./...
```
