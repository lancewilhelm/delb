import type { Ref } from 'vue';

/** What a result is. Library kinds come from `/api/search`; the rest are commands. */
export type LibraryKind =
  'book' | 'author' | 'series' | 'shelf' | 'publisher' | 'genre' | 'tag';
export type CommandKind = 'page' | 'action' | 'setting';
export type SearchKind = LibraryKind | CommandKind;

export type SearchPanel = 'custom-theme' | 'grid-fields' | 'list-fields';

/** A list the window can narrow to. It shows as a chip before the query. */
export type SearchScope = {
  id: string;
  label: string;
  /** Narrow the usual sections to these kinds. */
  kinds?: readonly SearchKind[];
  /** Or list these entries instead. */
  entries?: () => SearchEntry[];
  /** Or show an editor in place of the list. */
  panel?: SearchPanel;
};

/** What Enter does with an entry. */
export type SearchControl =
  | { type: 'link'; to: string }
  | { type: 'run'; run: () => void; closes?: boolean }
  | { type: 'toggle'; model: Ref<boolean> }
  | {
      type: 'slider';
      model: Ref<number>;
      min: number;
      max: number;
      step?: number;
      suffix?: string;
    }
  | { type: 'number'; model: Ref<number>; hint: string }
  | { type: 'color'; model: Ref<string> }
  | { type: 'scope'; scope: SearchScope; keepQuery?: boolean };

export type SearchTheme = {
  name: string;
  bgColor: string;
  mainColor: string;
  subColor: string;
  textColor: string;
};

export type SearchBook = {
  id: string;
  title: string;
  authors: string;
  coverImagePath?: string | null;
  updatedAt?: string | number | Date;
};

export type SearchEntry = {
  /** Unique within one list. */
  id: string;
  kind: SearchKind;
  name: string;
  /** Other names that match as well as `name` does. */
  aliases?: string[];
  /** Words that find the entry without being its name. */
  keywords?: string;
  /** The settings group, or a book's authors. Shown beside the name. */
  detail?: string;
  icon?: string;
  control: SearchControl;
  /** The current value, shown at the end of the row. */
  value?: () => string;
  /** Marks the chosen option of a list. */
  current?: () => boolean;
  /** One option of a setting, such as a theme: it matches only by its first letters. */
  option?: boolean;
  theme?: SearchTheme;
  book?: SearchBook;
  identifiers?: string[];
  /** The server matched this entry, so it stays even when no word here does. */
  matched?: boolean;
};

export const LIBRARY_KINDS = [
  'book',
  'author',
  'series',
  'shelf',
  'publisher',
  'genre',
  'tag',
] as const satisfies readonly LibraryKind[];

export const COMMANDS_SCOPE: SearchScope = {
  id: 'commands',
  label: 'Commands',
  kinds: ['page', 'action', 'setting'],
};
