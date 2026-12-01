import { z } from 'zod';
import type { QuestionType } from '../../types/api';

export interface OptionRowValues {
  position: number;
  body: string;
  is_correct: boolean;
  weight: string;
}

export interface QuestionEditorValues {
  type: QuestionType;
  body: string;
  difficulty: 'EASY' | 'MEDIUM' | 'HARD';
  tags: string;
  answer_guideline: string;
  code_language: '' | 'PYTHON' | 'JAVASCRIPT' | 'GO' | 'JAVA';
  starter_code: string;
  options: OptionRowValues[];
}

export function parseTags(raw: string): { tags: string[]; invalid: string[] } {
  const tokens = raw
    .split(',')
    .map((token) => token.trim().toLowerCase())
    .filter(Boolean);
  const invalid = tokens.filter((token) => !/^[a-z0-9-]{2,30}$/.test(token));
  return { tags: [...new Set(tokens)], invalid };
}

export function defaultOptions(type: QuestionType): OptionRowValues[] {
  if (type === 'MULTIPLE_CHOICE' || type === 'WEIGHTED_CHOICE') {
    return [
      { position: 1, body: '', is_correct: type === 'MULTIPLE_CHOICE', weight: type === 'WEIGHTED_CHOICE' ? '100' : '0' },
      { position: 2, body: '', is_correct: false, weight: '0' },
    ];
  }
  return [];
}

export function emptyQuestionValues(type: QuestionType = 'MULTIPLE_CHOICE'): QuestionEditorValues {
  return {
    type,
    body: '',
    difficulty: 'MEDIUM',
    tags: '',
    answer_guideline: '',
    code_language: '',
    starter_code: '',
    options: defaultOptions(type),
  };
}

export const questionEditorSchema = z
  .object({
    type: z.enum(['MULTIPLE_CHOICE', 'ESSAY', 'WEIGHTED_CHOICE', 'CODING']),
    body: z
      .string()
      .refine((value) => value.trim().length >= 10, 'Teks soal minimal 10 karakter')
      .refine((value) => value.length <= 5000, 'Teks soal maksimal 5000 karakter'),
    difficulty: z.enum(['EASY', 'MEDIUM', 'HARD']),
    tags: z.string(),
    answer_guideline: z.string().max(5000, 'Pedoman jawaban maksimal 5000 karakter'),
    code_language: z.enum(['', 'PYTHON', 'JAVASCRIPT', 'GO', 'JAVA']),
    starter_code: z.string().max(65536, 'Starter code maksimal 64 KiB'),
    options: z
      .array(
        z.object({
          position: z.number(),
          body: z.string(),
          is_correct: z.boolean(),
          weight: z.string(),
        }),
      )
      .max(6, 'Maksimal 6 opsi'),
  })
  .superRefine((values, ctx) => {
    const { invalid } = parseTags(values.tags);
    if (invalid.length > 0) {
      ctx.addIssue({
        code: 'custom',
        path: ['tags'],
        message: `Tag tidak valid: ${invalid.join(', ')}. Gunakan huruf kecil, angka, atau tanda hubung (2–30 karakter).`,
      });
    }
    if (parseTags(values.tags).tags.length > 10) {
      ctx.addIssue({ code: 'custom', path: ['tags'], message: 'Maksimal 10 tag.' });
    }

    if (values.type === 'MULTIPLE_CHOICE' || values.type === 'WEIGHTED_CHOICE') {
      if (values.options.length < 2 || values.options.length > 6) {
        ctx.addIssue({ code: 'custom', path: ['options'], message: 'Jumlah opsi harus 2 sampai 6.' });
      }
      values.options.forEach((option, index) => {
        if (!option.body.trim()) {
          ctx.addIssue({
            code: 'custom',
            path: ['options', index, 'body'],
            message: 'Teks opsi wajib diisi.',
          });
        }
      });
    }

    if (values.type === 'MULTIPLE_CHOICE') {
      const correct = values.options.filter((option) => option.is_correct).length;
      if (correct !== 1) {
        ctx.addIssue({
          code: 'custom',
          path: ['options'],
          message: 'Pilih tepat satu jawaban benar.',
        });
      }
    }

    if (values.type === 'WEIGHTED_CHOICE') {
      let hasFullWeight = false;
      values.options.forEach((option, index) => {
        const weight = Number(option.weight);
        if (!/^\d+$/.test(option.weight.trim()) || !Number.isInteger(weight) || weight < 0 || weight > 100) {
          ctx.addIssue({
            code: 'custom',
            path: ['options', index, 'weight'],
            message: 'Bobot harus bilangan bulat 0–100.',
          });
        }
        if (weight === 100) hasFullWeight = true;
      });
      if (!hasFullWeight) {
        ctx.addIssue({
          code: 'custom',
          path: ['options'],
          message: 'Minimal satu opsi harus berbobot 100.',
        });
      }
    }

    if (values.type === 'CODING' && !values.code_language) {
      ctx.addIssue({
        code: 'custom',
        path: ['code_language'],
        message: 'Pilih bahasa pemrograman untuk soal coding.',
      });
    }

    if (values.type === 'ESSAY' && values.options.length > 0) {
      ctx.addIssue({
        code: 'custom',
        path: ['options'],
        message: 'Soal essay tidak boleh memiliki opsi jawaban.',
      });
    }
  });
