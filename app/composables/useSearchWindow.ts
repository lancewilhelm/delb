import { computed, ref, shallowRef, watch, type Ref } from 'vue';
import {
  COMMANDS_SCOPE,
  LIBRARY_KINDS,
  type LibraryKind,
  type SearchEntry,
  type SearchScope,
} from '~/utils/searchEntries';
import {
  browseSections,
  filterEntries,
  searchSections,
  type SearchSection,
} from '~/utils/searchRanking';

const LIBRARY_LIMIT = 8;
/** The most that the server returns for each kind. */
const SCOPED_LIBRARY_LIMIT = 50;

export type SearchWindowSources = {
  library: {
    entries: Ref<SearchEntry[]>;
    pending: Ref<boolean>;
    failed: Ref<boolean>;
    search: (query: string, limit: number) => void;
    flush: () => void;
  };
  /** False on a temporary link, which has no library to search. */
  canSearchLibrary: () => boolean;
  commands: () => SearchEntry[];
  options: () => SearchEntry[];
  /** The books in progress, for the empty window. */
  reading: () => SearchEntry[];
  navigate: (to: string) => void;
  close: () => void;
};

/** The state of the open search window: the query, the list, and what Enter does. */
export function useSearchWindow(sources: SearchWindowSources) {
  const { library } = sources;
  const query = ref('');
  const scopes = shallowRef<SearchScope[]>([]);
  const scope = computed(() => scopes.value.at(-1));
  /** The entry the reader moved to. Until they move, the first one is current. */
  const pickedId = ref<string | null>(null);
  /** The setting whose slider or field is open under its row. */
  const editingId = ref<string | null>(null);
  const previewOpen = ref(false);
  /** Enter was pressed before the library answered. */
  const enterHeld = ref(false);

  function searchesLibrary() {
    const kinds: readonly string[] | undefined = scope.value?.kinds;
    return (
      sources.canSearchLibrary() &&
      (!scope.value ||
        LIBRARY_KINDS.some((kind: LibraryKind) => kinds?.includes(kind)))
    );
  }

  /**
   * While a search runs, the last results stand in for the next ones. The
   * server matched them to an older query, so each must match this one here.
   */
  function libraryEntries() {
    if (!library.pending.value) return library.entries.value;
    return library.entries.value.map((entry) => ({ ...entry, matched: false }));
  }

  const sections = computed<SearchSection[]>(() => {
    const current = scope.value;
    if (current?.panel) return [];
    if (current?.entries) {
      const entries = filterEntries(current.entries(), query.value);
      return entries.length ? [{ label: current.label, entries }] : [];
    }
    if (query.value.trim())
      return searchSections(
        [
          ...(searchesLibrary() ? libraryEntries() : []),
          ...sources.commands(),
          ...sources.options(),
        ],
        query.value,
        current,
      );
    if (current) return browseSections(sources.commands(), current);
    return emptySections();
  });

  /** What the window offers before anything is typed. */
  function emptySections(): SearchSection[] {
    const commands = sources.commands();
    const pages = commands.filter(({ kind }) => kind === 'page').slice(0, 4);
    const named = (name: string) =>
      commands.filter((entry) => entry.name === name && !entry.option);
    return [
      { label: 'Continue reading', entries: sources.reading() },
      { label: 'Go to', entries: pages },
      { label: 'Actions', entries: named('Add book') },
      {
        label: 'Settings',
        entries: [
          ...named('Theme'),
          {
            id: 'more:commands',
            kind: 'setting' as const,
            name: 'All commands and settings',
            icon: 'lucide:command',
            control: { type: 'scope' as const, scope: COMMANDS_SCOPE },
          },
        ],
      },
    ].filter(({ entries }) => entries.length);
  }

  const rows = computed(() => sections.value.flatMap(({ entries }) => entries));
  const currentIndex = computed(() => {
    const picked = rows.value.findIndex(({ id }) => id === pickedId.value);
    if (picked >= 0) return picked;
    // An unfiltered list of choices starts at the one in use.
    const chosen =
      scope.value?.entries && !query.value.trim()
        ? rows.value.findIndex((entry) => entry.current?.())
        : -1;
    return Math.max(chosen, rows.value.length ? 0 : -1);
  });
  const current = computed(() => rows.value[currentIndex.value]);
  const previewBook = computed(() =>
    previewOpen.value ? current.value?.book : undefined,
  );

  function reset(initial?: SearchScope) {
    query.value = '';
    scopes.value = initial ? [initial] : [];
    pickedId.value = null;
    editingId.value = null;
    previewOpen.value = false;
    enterHeld.value = false;
  }

  function openScope(next: SearchScope, keepQuery = false) {
    scopes.value = [...scopes.value, next];
    if (!keepQuery) query.value = '';
    editingId.value = null;
    pickedId.value = null;
  }

  /** Leaves the innermost scope, or reports that there was none. */
  function leaveScope() {
    if (!scopes.value.length) return false;
    scopes.value = scopes.value.slice(0, -1);
    query.value = '';
    editingId.value = null;
    pickedId.value = null;
    previewOpen.value = false;
    return true;
  }

  function move(step: 1 | -1) {
    const count = rows.value.length;
    if (!count) return;
    const next = rows.value[(currentIndex.value + step + count) % count];
    if (next) pick(next);
  }

  /** Moves the preview to the next or the previous book, past everything else. */
  function moveBook(step: 1 | -1) {
    let index = currentIndex.value + step;
    while (rows.value[index] && !rows.value[index]?.book) index += step;
    const next = rows.value[index];
    if (next) pick(next);
  }

  function pick(entry: SearchEntry) {
    pickedId.value = entry.id;
    enterHeld.value = false;
    if (editingId.value !== entry.id) editingId.value = null;
  }

  function activate(entry: SearchEntry) {
    const { control } = entry;
    switch (control.type) {
      case 'link':
        sources.close();
        sources.navigate(control.to);
        return;
      case 'run':
        if (control.closes) sources.close();
        control.run();
        return;
      case 'toggle':
        control.model.value = !control.model.value;
        return;
      case 'scope':
        openScope(control.scope, control.keepQuery);
        return;
      default:
        pickedId.value = entry.id;
        editingId.value = editingId.value === entry.id ? null : entry.id;
    }
  }

  /**
   * Acts on the current entry. The best match can still change while the
   * library is searched, so Enter waits for it unless the reader has moved.
   */
  function enter() {
    if (library.pending.value && pickedId.value === null) {
      enterHeld.value = true;
      library.flush();
      return;
    }
    if (current.value) activate(current.value);
  }

  function togglePreview(entry = current.value) {
    if (!entry?.book) return;
    const wasOpen = previewOpen.value && current.value?.id === entry.id;
    pick(entry);
    previewOpen.value = !wasOpen;
  }

  /** Undoes one step: the open editor, the preview, then the scope. */
  function stepBack() {
    if (editingId.value) {
      editingId.value = null;
      return true;
    }
    if (previewOpen.value) {
      previewOpen.value = false;
      return true;
    }
    return leaveScope();
  }

  watch(
    query,
    (typed) => {
      if (typed === '>' && !scope.value) {
        openScope(COMMANDS_SCOPE);
        return;
      }
      pickedId.value = null;
      editingId.value = null;
      previewOpen.value = false;
      enterHeld.value = false;
    },
    { flush: 'sync' },
  );
  watch(
    [query, scope],
    () => {
      library.search(
        searchesLibrary() ? query.value.trim() : '',
        scope.value ? SCOPED_LIBRARY_LIMIT : LIBRARY_LIMIT,
      );
    },
    { flush: 'sync' },
  );
  watch(
    library.pending,
    (pending) => {
      if (pending || !enterHeld.value) return;
      enterHeld.value = false;
      if (!library.failed.value && current.value) activate(current.value);
    },
    { flush: 'sync' },
  );
  // The preview belongs to books, so moving to anything else closes it.
  watch(current, (entry) => {
    if (!entry?.book) previewOpen.value = false;
  });

  return {
    query,
    scope,
    sections,
    current,
    currentIndex,
    editingId,
    previewOpen,
    previewBook,
    enterHeld,
    reset,
    move,
    moveBook,
    pick,
    activate,
    enter,
    togglePreview,
    stepBack,
    leaveScope,
  };
}
