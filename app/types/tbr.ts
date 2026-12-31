import type { BookViewBook } from '~/utils/bookFields';

export type TbrBook = BookViewBook & { rank: number; rationale: string };
