import type { ProblemDetails } from '../types/api';

/**
 * Pesan bahasa Indonesia per kode problem. Frontend selalu bercabang pada
 * `code`, bukan pada teks `detail` yang berbahasa Inggris.
 */
export const PROBLEM_MESSAGES: Record<string, string> = {
  MALFORMED_REQUEST: 'Format permintaan tidak valid.',
  VALIDATION_FAILED: 'Ada isian yang belum sesuai. Periksa kembali field yang ditandai.',
  NOT_FOUND: 'Data atau halaman tidak ditemukan. Muat ulang daftar.',
  METHOD_NOT_ALLOWED: 'Metode permintaan tidak didukung.',
  CONCURRENCY_CONFLICT: 'Data sudah diubah oleh pengguna lain. Muat ulang sebelum menyimpan lagi.',
  RATE_LIMITED: 'Terlalu banyak permintaan. Tunggu sebentar lalu coba lagi.',
  INTERNAL_ERROR: 'Terjadi kesalahan pada server. Laporkan nomor request di bawah.',
  AUTH_UNAUTHENTICATED: 'Sesi tidak ditemukan. Silakan masuk kembali.',
  AUTH_TOKEN_EXPIRED: 'Sesi Anda berakhir. Silakan masuk kembali.',
  AUTH_REFRESH_INVALID: 'Sesi Anda sudah tidak berlaku. Silakan masuk kembali.',
  AUTH_REFRESH_REUSE_DETECTED: 'Sesi dicabut karena token dipakai ulang. Silakan masuk kembali.',
  AUTH_OAUTH_STATE_INVALID: 'Proses login kedaluwarsa. Mulai login dari awal.',
  AUTH_EMAIL_NOT_VERIFIED: 'Email Google Anda belum terverifikasi.',
  AUTH_NOT_WHITELISTED: 'Akun Google Anda tidak terdaftar pada whitelist AssessmentLab.',
  AUTH_USER_DISABLED: 'Akun Anda dinonaktifkan. Hubungi Super Admin.',
  AUTH_FORBIDDEN: 'Anda tidak memiliki akses untuk tindakan ini.',
  USER_ALREADY_EXISTS: 'Email pengguna sudah terdaftar.',
  USER_LAST_SUPER_ADMIN: 'Tindakan ini akan menghilangkan Super Admin aktif terakhir.',
  DIVISION_CODE_ALREADY_EXISTS: 'Kode divisi sudah dipakai.',
  DIVISION_INACTIVE: 'Divisi yang dipilih sedang nonaktif.',
  CANDIDATE_EMAIL_ALREADY_EXISTS: 'Email kandidat sudah terdaftar.',
  CANDIDATE_ANONYMIZED_READ_ONLY: 'Kandidat sudah dianonimisasi dan bersifat hanya-baca.',
  QUESTION_INVALID_OPTIONS: 'Jumlah atau posisi opsi tidak valid.',
  QUESTION_CORRECT_ANSWER_REQUIRED: 'Pilih tepat satu jawaban benar.',
  QUESTION_ESSAY_OPTIONS_NOT_ALLOWED: 'Soal essay tidak boleh memiliki opsi jawaban.',
  QUESTION_TYPE_IMMUTABLE: 'Tipe soal tidak dapat diubah.',
  MEDIA_UNSUPPORTED_TYPE: 'Tipe berkas tidak didukung. Gunakan PNG, JPEG, atau WEBP.',
  MEDIA_TOO_LARGE: 'Berkas melebihi batas 2 MiB.',
  MEDIA_LIMIT_EXCEEDED: 'Maksimal 3 gambar per soal.',
  GROUP_NAME_ALREADY_EXISTS: 'Nama grup sudah dipakai pada divisi yang sama.',
  GROUP_INVALID_DATE_RANGE: 'Rentang waktu grup tidak valid.',
  GROUP_INVALID_STATE_TRANSITION: 'Transisi status grup tidak diizinkan pada kondisi saat ini.',
  GROUP_OPERATION_NOT_ALLOWED: 'Operasi tidak diizinkan untuk status dan fase grup saat ini.',
  GROUP_PUBLISH_PRECONDITION_FAILED: 'Prasyarat publish belum terpenuhi.',
  GROUP_MEMBER_INACTIVE: 'Ada kandidat atau soal nonaktif/terhapus yang ikut dikirim.',
  GROUP_BULK_LIMIT_EXCEEDED: 'Jumlah identifier melebihi batas 100 per permintaan.',
  QUESTION_CODE_LANGUAGE_REQUIRED: 'Bahasa kode wajib diisi untuk soal coding.',
  QUESTION_TEST_CASES_INVALID: 'Test case tidak valid. Perlu 1–20 test dengan minimal satu terlihat dan satu tersembunyi.',
  EXAM_SESSION_INVALID: 'Sesi portal ujian tidak valid. Silakan masuk kembali.',
  EXAM_NOT_OPEN: 'Ujian belum dimulai.',
  EXAM_CLOSED: 'Ujian sudah ditutup.',
  EXAM_DEADLINE_PASSED: 'Waktu ujian sudah habis. Attempt telah dikumpulkan.',
  ATTEMPT_ALREADY_SUBMITTED: 'Attempt sudah dikumpulkan.',
  ATTEMPT_NOT_SUBMITTED: 'Attempt masih berjalan; penilaian menunggu sampai attempt selesai.',
  ATTEMPT_ANSWER_INVALID: 'Jawaban tidak sesuai dengan tipe soal.',
  ATTEMPT_SCORE_OUT_OF_RANGE: 'Poin di luar rentang 0 sampai poin soal.',
  SUBMISSION_NOT_CODING_QUESTION: 'Eksekusi kode hanya untuk soal coding.',
  EXPORT_WEBHOOK_NOT_CONFIGURED: 'Webhook HRIS belum dikonfigurasi pada environment ini.',
  EXAM_NOT_ELIGIBLE: 'Anda tidak memenuhi syarat untuk mengikuti ujian ini.',
  EXAM_AGREEMENT_REQUIRED: 'Anda harus menyetujui aturan ujian terlebih dahulu.',
  EXAM_AGREEMENT_OUTDATED: 'Aturan ujian berubah. Muat ulang dan setujui aturan terbaru.',
  EXAM_LATEST_START_PASSED: 'Batas waktu mulai ujian sudah terlewat.',
  EXAM_SECTION_LOCKED: 'Selesaikan bagian sebelumnya terlebih dahulu.',
  EXAM_DEVICE_NOT_SUPPORTED: 'Gunakan laptop atau komputer.',
  ATTEMPT_SESSION_REPLACED: 'Ujian dilanjutkan di perangkat lain. Sesi ini berhenti.',
  ATTEMPT_SESSION_ACTIVE_ELSEWHERE: 'Attempt sedang aktif di perangkat lain. Coba lagi setelah 45 detik.',
  ATTEMPT_EXTENSION_NOT_ALLOWED: 'Tambahan waktu hanya untuk attempt yang masih berjalan.',
  GROUP_SECTIONS_INVALID: 'Susunan bagian tidak valid.',
  CATEGORY_CODE_ALREADY_EXISTS: 'Kode kategori sudah dipakai.',
  CATEGORY_INACTIVE: 'Kategori yang dipilih sedang nonaktif.',
  QUESTION_WEIGHTS_INVALID: 'Bobot pilihan tidak valid. Isi 0–100 dan minimal satu bobot 100.',
};

export class ApiError extends Error {
  readonly problem: ProblemDetails;
  readonly status: number;

  constructor(problem: ProblemDetails, status: number) {
    super(problem.detail || problem.code);
    this.name = 'ApiError';
    this.problem = problem;
    this.status = status;
  }
}

export function problemMessage(problem: ProblemDetails): string {
  return PROBLEM_MESSAGES[problem.code] ?? problem.detail ?? 'Terjadi kesalahan yang tidak dikenali.';
}

export function fieldErrorMap(problem: ProblemDetails): Record<string, string> {
  const map: Record<string, string> = {};
  for (const error of problem.errors ?? []) {
    if (!map[error.field]) map[error.field] = error.message;
  }
  return map;
}

export function isApiError(value: unknown): value is ApiError {
  return value instanceof ApiError;
}
