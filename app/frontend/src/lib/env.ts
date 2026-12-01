const API_BASE_RAW = import.meta.env.VITE_API_BASE_URL?.trim() ?? '';

/** Basis API relatif secara default agar satu origin dengan static server. */
export const API_BASE = (API_BASE_RAW.length > 0 ? API_BASE_RAW : '/api/v1').replace(/\/+$/, '');

export const APP_NAME = 'AssessmentLab';
export const WIB_TIMEZONE = 'Asia/Jakarta';
