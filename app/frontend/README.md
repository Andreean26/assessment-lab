# AssessmentLab Frontend

SPA React 19 + Vite + TypeScript untuk Back Office dan Portal Ujian AssessmentLab.
UI berbahasa Indonesia; kontrak API memakai nama field `snake_case` sesuai OpenAPI.

## Menjalankan

Prasyarat: Node.js 22+ (Docker memakai `node:24.22.1-alpine`).

```bash
npm ci
npm run dev          # http://localhost:5173
npx tsc --noEmit     # typecheck
npm run build        # typecheck + vite build ke dist/
npm run preview      # menyajikan hasil build
```

Vite dev mem-proxy `/api` dan `/healthz` ke `http://localhost:8080` (backend Go),
sehingga cookie refresh `cap_rt` bersifat same-origin saat pengembangan.

## Konfigurasi

| Variabel | Default | Keterangan |
| --- | --- | --- |
| `VITE_API_BASE_URL` | `/api/v1` | Basis API relatif. Build produksi memakai default relatif agar satu origin dengan static server. |

Tidak ada token atau PII yang disimpan di `localStorage`/`sessionStorage`.

## Struktur

```
src/
  components/       primitives UI (Button, Form, Table, Modal, ProblemAlert, Toast, badges)
  features/
    auth/           login Google, access-denied, akun, sinkronisasi sesi antar-tab
    candidates/     daftar, buat/edit (optimistic version), detail, deactivate, anonymize
    questions/      bank soal, editor MCQ/Essay/Weighted/Coding, test case, gambar
    groups/         daftar, buat, detail + tab ringkasan/kandidat/soal/bagian/pengawasan
    attempts/       detail attempt, penilaian essay, flag, tambahan waktu, linimasa
    users/ divisions/ categories/ audit/
    portal/         gate perangkat, sesi kandidat, daftar ujian, aturan, exam engine
  layouts/          BackOfficeLayout (sidebar) dan PortalLayout
  lib/              env, http (Problem Details), api endpoints, query client, format WIB,
                    permission, matriks operasi grup, error field mapper
  stores/           Zustand auth (access token hanya di memory)
  types/            tipe kontrak API
```

## Autentikasi

- Access token JWT hanya hidup di Zustand dalam memory. Saat aplikasi dimuat, SPA memanggil
  `POST /api/v1/auth/refresh` dengan `credentials: include` dan `X-Requested-With: XMLHttpRequest`.
- Request 401 dengan `AUTH_TOKEN_EXPIRED`/`AUTH_UNAUTHENTICATED` menjalankan satu refresh
  (single-flight) lalu mengulang request sekali. Jika refresh gagal, sesi dibersihkan.
- Logout memanggil `POST /api/v1/auth/logout` lalu membersihkan memory dan menyiarkan
  `BroadcastChannel('cap_auth')` agar tab lain ikut keluar.
- Portal kandidat memakai cookie `cap_portal` lewat request `credentials: include` tanpa header
  `Authorization`; tidak ada refresh portal (cookie 12 jam).

## Asumsi dan catatan kontrak API

1. Semua error dibaca sebagai `application/problem+json` (`code`, `errors[]`, `offending_ids`,
   `request_id`). Percabangan memakai `code`; `detail` hanya ditampilkan sebagai teks teknis.
2. Pagination memakai `page`/`page_size` (default UI 20, maksimum 100). Pencarian `q` hanya dikirim
   bila panjangnya minimal 2 karakter setelah trim.
3. `POST /groups/{id}/questions` menerima satu nilai `points` untuk semua soal pada request.
   Editor menerjemahkannya sebagai satu input poin yang berlaku untuk seluruh pilihan.
4. `POST /groups` hanya menerima `division_id`, `name`, `description`, `start_at`, dan `end_at`.
   Pengaturan lanjutan dibuat lewat `PATCH /groups/{id}` segera setelah grup Draf dibuat. UI
   menampilkan kegagalan PATCH secara terpisah agar grup tidak dibuat dua kali.
5. `GET /groups/{id}/sections` mengembalikan `{"data": SectionDTO[]}` tanpa `version`; UI memakai
   `group.version` untuk `PUT /groups/{id}/sections` dan memakai `data` pada respons. Daftar kosong
   pada grup Draf disiapkan sebagai satu bagian berisi semua soal grup. `description` grup yang
   dikosongkan dikirim sebagai string kosong karena PATCH memperlakukan `null` sebagai "tidak
   berubah".
6. Dokumen menyebut filter audit `start_at`/`end_at` dan `from`/`to`. UI mengirim `from`/`to`
   (rentang waktu) sesuai FEAT-05, dan menampilkan kode error dari server apa adanya bila kontrak
   berbeda.
7. Endpoint media (`POST /media`, `GET /media/{id}`) dapat belum terdaftar pada deployment tertentu.
   UI tetap menampilkan gambar dari presigned URL dan meneruskan error server tanpa fallback palsu.
8. Test case CODING memakai respons `{version, test_cases}` (tanpa `question_id`/`code_language`).
   Saat mengedit soal coding, simpan diblokir bila test case gagal dimuat (selain 404) agar test
   case yang ada tidak tertimpa.
9. Detail attempt admin berbentuk `{attempt, answers, proctoring_counts, shuffle_seed,
   time_extensions, flags}`. Jawaban memuat `attachments`, `answer_guideline`, dan `code_score`;
   status SCORE run coding dipakai untuk menampilkan form penilaian manual hanya saat ERROR.
   Respons penilaian adalah `{answer, attempt}`, jadi UI memuat ulang detail untuk mendapat
   `version` terbaru.
10. `GET /groups/{id}/attempts` mendukung filter `status` dengan pagination. `GET /groups/{id}/monitor`
    mengembalikan `{data, meta, server_now}` dan memakai `candidate_full_name`, `candidate_email`,
    `is_online`, `violation_count`, `extension_minutes`, serta `remaining_seconds` nullable.
    Analitik memakai `graded_attempts`, `score.{mean,median,stddev,min,max}`, `distribution[]`,
    `items[]` (`p_value`, `discrimination_index`), dan `pass_rate` berupa fraksi. Webhook
    mengembalikan `{id, status: "PENDING"}`; tambahan waktu massal mengembalikan
    `{minutes, extended_ids, skipped_ids}`.
11. Portal: `GET /portal/me` mengembalikan `{candidate_id, full_name, email, session_expires_at}`;
    `GET /portal/exams` mengembalikan `{data, server_now}` dengan `section_id`,
    `questions_count`, `effective_duration_seconds`, `can_start`, `blocked_reason`, dan `result`
    berisi `score_points`, `max_points`, `pass_threshold_percent`, `is_passed`, `is_final`.
    Pertanyaan attempt memakai `question_id` dan `visible_test_cases`. Simpan jawaban
    mengembalikan `question_id`, `client_seq`, `applied`, `updated_at`; submit mengembalikan
    `ExamAttempt`; heartbeat menyertakan `attempt_id`. Code run POST mengembalikan objek
    `CodeRun`, dan GET mengembalikan `{data: CodeRun[]}`.
12. Proctoring browser bersifat indikatif. Sinyal dikirim dalam batch maksimal 50 event setiap
    10 detik; isi clipboard tidak pernah dibaca atau dikirim.
13. Portal hanya untuk desktop: viewport < 1024 px atau pointer kasar diblokir di klien, dan
    backend juga menolak `Sec-CH-UA-Mobile: ?1`. Layar penuh diminta saat mulai bagian untuk
    proctoring STANDARD/STRICT.

## Container

```bash
docker build -t assessmentlab-web app/frontend
docker run --rm -p 8080:8080 -e CAP_S3_PUBLIC_ORIGIN=https://storage.googleapis.com assessmentlab-web
```

Image runtime memakai `caddy:2.11.7-alpine`, user non-root `10001:10001`, port `8080`.
`Caddyfile` menyajikan `/assets` immutable satu tahun, fallback SPA tanpa cache untuk `index.html`,
security header, serta CSP yang mengambil origin gambar dari `CAP_S3_PUBLIC_ORIGIN`.
