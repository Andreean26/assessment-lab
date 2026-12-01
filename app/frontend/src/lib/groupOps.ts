import type { AssessmentGroup } from '../types/api';

export type GroupOperation =
  | 'editName'
  | 'editDescription'
  | 'changeDivision'
  | 'editSchedule'
  | 'editResultSettings'
  | 'addCandidate'
  | 'removeCandidate'
  | 'addQuestion'
  | 'removeQuestion'
  | 'reorderQuestion'
  | 'editSections'
  | 'publish'
  | 'unpublish'
  | 'close'
  | 'archive'
  | 'delete';

type GroupStage = 'DRAFT' | 'UPCOMING' | 'ONGOING' | 'ENDED' | 'ARCHIVED';

const stageOperations: Record<GroupStage, GroupOperation[]> = {
  DRAFT: [
    'editName',
    'editDescription',
    'changeDivision',
    'editSchedule',
    'editResultSettings',
    'addCandidate',
    'removeCandidate',
    'addQuestion',
    'removeQuestion',
    'reorderQuestion',
    'editSections',
    'publish',
    'delete',
  ],
  UPCOMING: [
    'editName',
    'editDescription',
    'editSchedule',
    'editResultSettings',
    'addCandidate',
    'removeCandidate',
    'unpublish',
    'archive',
  ],
  ONGOING: ['editDescription', 'editResultSettings', 'addCandidate', 'close'],
  ENDED: ['editResultSettings', 'archive'],
  ARCHIVED: ['editResultSettings'],
};

export function groupStage(group: AssessmentGroup): GroupStage {
  if (group.status === 'DRAFT') return 'DRAFT';
  if (group.status === 'ARCHIVED') return 'ARCHIVED';
  return group.phase ?? 'UPCOMING';
}

export function canOperateGroup(group: AssessmentGroup | undefined, operation: GroupOperation): boolean {
  if (!group) return false;
  return stageOperations[groupStage(group)].includes(operation);
}

export const SCORE_VISIBILITY_LABELS = {
  NEVER: 'Tidak pernah ditampilkan',
  AFTER_SUBMIT: 'Setelah submit (sementara)',
  AFTER_GRADED: 'Setelah dinilai',
} as const;

export const PROCTORING_LEVEL_LABELS = {
  BASIC: 'Basic — hanya sinyal',
  STANDARD: 'Standard — layar penuh & clipboard dikunci',
  STRICT: 'Strict — satu sesi aktif, perangkat baru ditolak',
} as const;
