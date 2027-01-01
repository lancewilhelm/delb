<script setup lang="ts">
import { fetchBookIds } from '~/utils/fetchBookIds';
import { confirmDialog } from '~/composables/useConfirmDialog';
import { useAuth } from '~/composables/useAuth';
import { useUiStore } from '~/stores/ui';
import { useUserSettingsStore } from '~/stores/userSettings';
import { $fetch } from '~/utils/apiFetch';
import { isConflictError } from '~/utils/responseError';
import { navigateTo } from '~/utils/navigation';
import {
  computed,
  nextTick,
  onBeforeUnmount,
  onMounted,
  reactive,
  ref,
  shallowRef,
  toRaw,
  watch,
} from 'vue';
import { onBeforeRouteLeave } from 'vue-router';
import BookshelfSpine from './BookshelfSpine.vue';
import BookshelfBookcase from './BookshelfBookcase.vue';
import BookcaseSetupPanel from './BookcaseSetup.vue';
import BookshelfViewPicker from './BookshelfViewPicker.vue';
import BookshelfTruncatedNotice from './BookshelfTruncatedNotice.vue';
import BookshelfDock, { type DockSelection } from './BookshelfDock.vue';
import { placementStyle } from '~/utils/bookshelfPlacement';
import { bookshelfVariables } from '~/utils/bookshelfStyle';
import {
  changeBooks,
  dropItems,
  findBook,
  gatherBooks,
  layFlat,
  liftBooks,
  makeSpace,
  neighborSizes,
  orderBooks,
  readingOrder,
  snapSize,
  standUp,
  withShelfItems,
  type Arranged,
  type SizeAxis,
} from '~~/shared/bookshelf-arrange';
import { orderedIds, type BookOrder } from '~~/shared/bookshelf-order';
import {
  setUpBookcases,
  shapeOf,
  smallestShelf,
  type BookcaseSetup,
} from '~~/shared/bookshelf-setup';
import {
  automaticBookshelf,
  customFromView,
  type AutomaticView,
} from '~~/shared/bookshelf-views';
import {
  booksInRectangle,
  bookshelfRows,
  moveSelectedBooks,
} from '~~/shared/bookshelf-selection';
import {
  automaticViewKey,
  bookshelfViewKey,
  readAutomaticView,
  readBookshelfView,
  saveAutomaticView,
  saveBookshelfView,
} from '~/utils/bookshelfViewPosition';
import type { BookViewBook } from '~/utils/bookFields';
import { primeBookPreviews } from '~/utils/bookPreviewCache';
import {
  BOOK_MAX_HEIGHT,
  BOOK_MAX_WIDTH,
  BOOK_MIN_HEIGHT,
  BOOK_MIN_WIDTH,
  SHELF_WIDTH,
  SHELF_CASE_GAP,
  SHELF_FLOOR,
  SHELF_MAX_HEIGHT,
  SHELF_MAX_WIDTH,
  minimumBookcaseWidth,
  planShelfDrop,
  minimumShelfHeight,
  itemWidth,
  itemHeight,
  shiftStackBook,
  emptyBookcase,
  emptyShelf,
  parseBookshelf,
  type Bookshelf,
  type Bookcase,
  type Shelf,
  type ShelfItem,
  type ShelfBook,
  type ShelfPicture,
} from '~~/shared/bookshelf';

defineOptions({ name: 'BookshelfView' });
const uiStore = useUiStore();
const userSettingsStore = useUserSettingsStore();
const props = defineProps<{
  endpoint: string;
  personalShelfId?: string;
}>();
const shelfPath = computed(() =>
  props.personalShelfId
    ? `/api/shelves/${encodeURIComponent(props.personalShelfId)}`
    : '/api/library/bookshelf',
);
type CatalogBook = BookViewBook & {
  canResize?: boolean;
  titleSort?: string;
  authorSort?: string | null;
  genre?: string | null;
};
type Saved = {
  revision: number;
  token: string;
  arrangement: unknown;
  books: CatalogBook[];
  canEdit: boolean;
  adjustments: string[];
  /** Only the library bookshelf reports these. */
  truncated?: boolean;
  totalBookCount?: number;
};
type Drag = {
  bookId: string;
  shelfId: string;
  whole: boolean;
  item: ShelfItem;
  startX: number;
  startY: number;
  offsetX: number;
  offsetY: number;
  scale: number;
  moved: boolean;
  moving: ShelfItem;
  x: number;
  y: number;
};
type BookResize = {
  pointerId: number;
  axis: SizeAxis;
  id: string;
  ids: Set<string>;
  alongX: boolean;
  startX: number;
  startY: number;
  x: number;
  y: number;
  free: boolean;
  original: number;
  size: number;
  limit: number;
  scale: number;
  neighbors: { id: string; size: number }[];
  match: { id: string; size: number } | null;
};
type Resize =
  | {
      axis: 'height';
      shelfId: string;
      start: number;
      original: number;
      scale: number;
      floor: number;
      cameraY: number;
    }
  | {
      axis: 'width';
      bookcaseId: string;
      start: number;
      original: number;
      scale: number;
    };
type Pan = {
  pointerId: number;
  x: number;
  y: number;
  cameraX: number;
  cameraY: number;
};
type TouchPan = {
  x: number;
  y: number;
  cameraX: number;
  cameraY: number;
  moved: boolean;
};
type BookcaseDrag = {
  id: string;
  pointerId: number;
  startX: number;
  x: number;
  startCameraX: number;
  cameraX: number;
  beforeId: string | null;
  moved: boolean;
};

const arrangement = ref<Bookshelf | null>(null);
const catalog = ref<CatalogBook[]>([]);
const matches = ref<Set<string>>(new Set());
const revision = ref(0);
const catalogToken = ref('');
// How many books the reader can see, when the bookshelf shows only some of them.
const truncatedTotal = ref<number | null>(null);
const canEdit = ref(false);
const editing = ref(false);
const selectedBooks = ref<Set<string>>(new Set());
// The last book that was selected. It shows the size handles.
const activeBook = ref<string | null>(null);
const adding = ref(false);
// The arrangement that the current gesture would make.
const preview = ref<Arranged | null>(null);
// An automatic view replaces what the wall shows, not the arrangement itself.
const automaticView = ref<AutomaticView | null>(null);
const automatic = computed(() =>
  automaticView.value && arrangement.value
    ? automaticBookshelf(
        toRaw(catalog.value),
        toRaw(arrangement.value),
        automaticView.value,
      )
    : null,
);
// The shape for all bookcases that the open setup panel previews.
const setup = ref<BookcaseSetup | null>(null);
const planned = computed(() =>
  setup.value && arrangement.value
    ? setUpBookcases(toRaw(arrangement.value), setup.value)
    : null,
);
const shown = computed(
  () =>
    preview.value?.layout ??
    planned.value ??
    automatic.value?.layout ??
    arrangement.value,
);
const displaced = computed(() => new Set(preview.value?.displaced));
const marquee = ref<{
  pointerId: number;
  bookId: string | null;
  moved: boolean;
  add: boolean;
  startX: number;
  startY: number;
  x: number;
  y: number;
  previousSelection: Set<string>;
} | null>(null);
const groupDrag = ref<{
  pointerId: number;
  shelfId: string;
  grabX: number;
  severalShelves: boolean;
  lifted: ReturnType<typeof liftBooks>;
  startX: number;
  startY: number;
  x: number;
  y: number;
  scale: number;
  books: {
    book: ShelfBook;
    horizontal: boolean;
    left: number;
    top: number;
    width: number;
    height: number;
  }[];
  moved: boolean;
} | null>(null);
const selectedPicture = ref<string | null>(null);
const pictureInput = ref<HTMLInputElement | null>(null);
const uploadingPicture = ref(false);
const pictureDrag = ref<{
  pointerId: number;
  id: string;
  startX: number;
  startY: number;
  x: number;
  y: number;
  previewX: number;
  previewY: number;
} | null>(null);
const picturePath = computed(() =>
  props.personalShelfId
    ? `/api/bookshelf-pictures/personal/${encodeURIComponent(props.personalShelfId)}`
    : '/api/bookshelf-pictures/library/main',
);
const zoom = ref(1);
const MIN_ZOOM = 0.5;
const MAX_ZOOM = 4;
const WALL_SIDE_PADDING = 28;
const WALL_TOP_PADDING = 36;
const FLOOR_LINE_HEIGHT = 2;
const FIT_HEADROOM = 10;
const SNAP_PIXELS = 7;
const width = ref(340);
const viewportHeight = ref(0);
const camera = reactive({ x: 0, y: 0 });
const { user: authUser } = useAuth();
let viewKey: string | null = null;
let viewSaveTimer: ReturnType<typeof setTimeout> | undefined;
let sliderSaveTimer: ReturnType<typeof setTimeout> | undefined;
let pictureResizeRatio: { id: string; ratio: number } | null = null;
function saveView() {
  if (!viewKey) return;
  try {
    saveBookshelfView(localStorage, viewKey, { ...camera, zoom: zoom.value });
  } catch {
    // Accessing localStorage itself can fail in restricted browser contexts.
  }
}
function fitBookshelf() {
  const layout = shown.value;
  if (!layout) return;
  const width1 =
    layout.bookcases.reduce((sum, entry) => sum + entry.width, 0) +
    (layout.bookcases.length - 1) * SHELF_CASE_GAP;
  const height1 = Math.max(
    ...layout.bookcases.map((entry) =>
      entry.shelves.reduce((sum, shelf) => sum + shelf.height, 0),
    ),
  );
  const base = Math.min(1, width.value / SHELF_WIDTH);
  camera.x = 0;
  camera.y = 0;
  zoom.value = Math.max(
    MIN_ZOOM,
    Math.min(
      1,
      (width.value - 2 * WALL_SIDE_PADDING) / (width1 * base),
      (viewportHeight.value - WALL_TOP_PADDING - FLOOR_LINE_HEIGHT) /
        (height1 * base),
    ),
  );
}
function centerBookshelf() {
  camera.x = 0;
  camera.y = 0;
  zoom.value = 1;
}
watch([() => camera.x, () => camera.y, zoom], () => {
  if (!viewKey) return;
  clearTimeout(viewSaveTimer);
  viewSaveTimer = setTimeout(saveView, 200);
});
const wall = ref<HTMLElement | null>(null);
const controlsLayer = ref<HTMLElement | null>(null);
const loading = ref(true);
const loadError = ref('');
const saveError = ref('');
const conflict = ref(false);
const saving = ref(false);
const dirty = ref(false);
const notice = ref('');
const adjustments = ref<string[]>([]);
const drag = ref<Drag | null>(null);
const resizing = ref<Resize | null>(null);
const bookResize = ref<BookResize | null>(null);
const hoveredShelfId = ref<string | null>(null);
const HISTORY_LIMIT = 20;
const past = shallowRef<Bookshelf[]>([]);
const future = shallowRef<Bookshelf[]>([]);
let recorded: Bookshelf | null = null;
const pan = ref<Pan | null>(null);
const bookcaseDrag = ref<BookcaseDrag | null>(null);
const spaceHeld = ref(false);
const pointerOverWall = ref(false);
let generation = 0;
let catalogGeneration = 0;
let refreshPending = false;
let disposed = false;
let dirtyVersion = 0;
let observer: ResizeObserver | undefined;
let pinch: { distance: number; zoom: number } | null = null;
let touchPan: TouchPan | null = null;
let scrollFrame: number | null = null;
let suppressPanClick = false;
const byId = computed(
  () => new Map(catalog.value.map((book) => [book.id, book])),
);
const focusedCaseId = ref<string | null>(null);
const focusedShelfId = ref<string | null>(null);
function onWallFocus(event: FocusEvent) {
  if (!(event.target instanceof HTMLElement)) return;
  focusedCaseId.value =
    event.target.closest<HTMLElement>('[data-bookcase-id]')?.dataset
      .bookcaseId ??
    event.target.closest<HTMLElement>('[data-control-case-id]')?.dataset
      .controlCaseId ??
    null;
  focusedShelfId.value =
    event.target.closest<HTMLElement>('[data-shelf-canvas]')?.dataset
      .shelfCanvas ??
    event.target.closest<HTMLElement>('[data-control-shelf-id]')?.dataset
      .controlShelfId ??
    null;
}
function onWallKeydown(event: KeyboardEvent) {
  if (
    (event.target !== wall.value &&
      !(
        event.altKey &&
        event.target instanceof HTMLElement &&
        event.target.closest('.spine-button')
      )) ||
    event.ctrlKey ||
    event.metaKey
  )
    return;
  const directions: Record<string, [number, number]> = {
    ArrowLeft: [100, 0],
    ArrowRight: [-100, 0],
    ArrowUp: [0, 100],
    ArrowDown: [0, -100],
  };
  const direction = directions[event.key];
  if (!direction) return;
  event.preventDefault();
  camera.x += direction[0];
  camera.y += direction[1];
}
const scale = computed(
  () => Math.min(1, width.value / SHELF_WIDTH) * zoom.value,
);
function shelfFrame(atZoom: number) {
  const scaleAtZoom = Math.min(1, width.value / SHELF_WIDTH) * atZoom;
  const bookcases = shown.value?.bookcases ?? [];
  const totalWidth =
    (bookcases.reduce((total, bookcase) => total + bookcase.width, 0) +
      Math.max(0, bookcases.length - 1) * SHELF_CASE_GAP) *
    scaleAtZoom;
  const tallest =
    Math.max(
      0,
      ...bookcases.map((bookcase) =>
        bookcase.shelves.reduce((height, shelf) => height + shelf.height, 0),
      ),
    ) * scaleAtZoom;
  const height = tallest + WALL_TOP_PADDING + FLOOR_LINE_HEIGHT;
  return {
    scale: scaleAtZoom,
    left: Math.max(WALL_SIDE_PADDING, (width.value - totalWidth) / 2),
    floor:
      Math.max(0, (viewportHeight.value - height) / 2) +
      height -
      FLOOR_LINE_HEIGHT,
  };
}
const floorTop = computed(() => shelfFrame(zoom.value).floor + camera.y);
const casePositions = computed(() => {
  let left = shelfFrame(zoom.value).left + camera.x;
  return (shown.value?.bookcases ?? []).map((bookcase) => {
    const position = left;
    left += (bookcase.width + SHELF_CASE_GAP) * scale.value;
    return position;
  });
});
const visibleCaseIds = computed(() => {
  const cases = shown.value?.bookcases ?? [];
  const result = new Set<string>();
  let left = shelfFrame(zoom.value).left + camera.x;
  for (const bookcase of cases) {
    const right = left + bookcase.width * scale.value;
    const active =
      bookcase.shelves.some(
        (shelf) =>
          resizing.value?.axis === 'height' &&
          resizing.value.shelfId === shelf.id,
      ) ||
      (resizing.value?.axis === 'width' &&
        resizing.value.bookcaseId === bookcase.id);
    if (
      (right >= -600 && left <= width.value + 600) ||
      active ||
      bookcase.id === focusedCaseId.value ||
      bookcase.id === bookcaseDrag.value?.id
    )
      result.add(bookcase.id);
    left = right + SHELF_CASE_GAP * scale.value;
  }
  return result;
});
const status = computed(() =>
  conflict.value
    ? 'A newer arrangement exists on another device.'
    : saveError.value
      ? saveError.value
      : saving.value
        ? 'Saving…'
        : dirty.value
          ? 'Unsaved changes'
          : 'Saved',
);
const allShelves = computed(
  () =>
    arrangement.value?.bookcases.flatMap((bookcase) => bookcase.shelves) ?? [],
);
function getShelf(id: string) {
  return allShelves.value.find((shelf) => shelf.id === id);
}
function getBookcase(shelfId: string) {
  return arrangement.value?.bookcases.find((bookcase) =>
    bookcase.shelves.some((shelf) => shelf.id === shelfId),
  );
}
// Keep the floor and the first bookcase in place when the wall changes size.
function keepFrame(change: () => void) {
  const before = shelfFrame(zoom.value);
  change();
  const after = shelfFrame(zoom.value);
  camera.x += before.left - after.left;
  camera.y += before.floor - after.floor;
}
function setPreview(next: Arranged | null) {
  if (next === preview.value) return;
  keepFrame(() => {
    preview.value = next;
  });
}
function count(number: number, noun: string) {
  return `${number} ${noun}${number === 1 ? '' : 's'}`;
}
/**
 * Make a new arrangement the saved one, or explain why it is not possible.
 * Leave `done` empty for a change that the user can see under the pointer.
 */
function apply(result: Arranged | null, done: string, refused: string) {
  if (!result) {
    setPreview(null);
    notice.value = refused;
    return;
  }
  const layout = toRaw(result.layout);
  const moved = result.displaced.length;
  keepFrame(() => {
    preview.value = null;
    arrangement.value = layout;
  });
  changed();
  notice.value = moved
    ? `${done} ${count(moved, 'other book')} moved to make space.`.trim()
    : done;
}
// The layout is plain JSON. Unlike structuredClone, this also copies proxies.
function snapshot(layout: Bookshelf | null): Bookshelf | null {
  return JSON.parse(JSON.stringify(layout));
}
function resetHistory() {
  past.value = [];
  future.value = [];
  recorded = snapshot(arrangement.value);
}
function recordHistory() {
  if (recorded) past.value = [...past.value.slice(1 - HISTORY_LIMIT), recorded];
  future.value = [];
  recorded = snapshot(arrangement.value);
}
function travel(from: typeof past, to: typeof past) {
  const target = from.value.at(-1);
  if (!target || !recorded || gestureActive()) return;
  from.value = from.value.slice(0, -1);
  to.value = [...to.value, recorded];
  recorded = target;
  keepFrame(() => {
    arrangement.value = snapshot(target);
  });
  stopNotice();
  markDirty();
}
const undo = () => travel(past, future);
const redo = () => travel(future, past);
function stopNotice() {
  notice.value = '';
}
function clearSelection() {
  activeBook.value = null;
  adding.value = false;
  selectedBooks.value = new Set();
  selectedPicture.value = null;
}
// True while a pointer gesture other than panning is in progress.
function gestureActive() {
  return Boolean(
    drag.value ||
    resizing.value ||
    bookResize.value ||
    bookcaseDrag.value ||
    pictureDrag.value ||
    groupDrag.value ||
    marquee.value,
  );
}
function shelfCanvasAt(clientX: number, clientY: number) {
  return document
    .elementsFromPoint(clientX, clientY)
    .find(
      (el): el is HTMLElement =>
        el instanceof HTMLElement && !!el.dataset.shelfCanvas,
    );
}
function bookcaseById(id: string) {
  return arrangement.value?.bookcases.find((entry) => entry.id === id);
}
function errorText(error: unknown) {
  return error instanceof Error ? error.message : 'Please try again.';
}

async function loadMatches() {
  const current = ++generation;
  if (
    props.endpoint === '/api/books' ||
    (props.personalShelfId &&
      props.endpoint ===
        `/api/books?shelfId=${encodeURIComponent(props.personalShelfId)}`)
  ) {
    matches.value = new Set(catalog.value.map((book) => book.id));
    return;
  }
  try {
    const ids = await fetchBookIds(props.endpoint);
    if (current === generation) matches.value = new Set(ids);
  } catch (error) {
    if (current === generation)
      notice.value = `Could not apply the current filters: ${errorText(error)}`;
  }
}
function applySavedBookshelf(saved: Saved, invalidArrangementMessage: string) {
  const parsed = parseBookshelf(saved.arrangement);
  if (!parsed) throw new Error(invalidArrangementMessage);
  revision.value = saved.revision;
  catalogToken.value = saved.token;
  canEdit.value = saved.canEdit;
  catalog.value = saved.books;
  truncatedTotal.value = saved.truncated
    ? (saved.totalBookCount ?? null)
    : null;
  primeBookPreviews(saved.books);
  arrangement.value = parsed;
  adjustments.value = saved.adjustments;
  resetHistory();
}
async function load() {
  catalogGeneration++;
  loading.value = true;
  loadError.value = '';
  saveError.value = '';
  conflict.value = false;
  try {
    const saved = await $fetch<Saved>(shelfPath.value);
    applySavedBookshelf(saved, 'Your saved bookshelf could not be read.');
    matches.value = new Set(saved.books.map((book) => book.id));
    dirty.value = false;
    dirtyVersion = 0;
    await loadMatches();
  } catch (error) {
    loadError.value = errorText(error);
  } finally {
    loading.value = false;
    if (refreshPending && !disposed) {
      refreshPending = false;
      void refreshCatalog();
    }
  }
}
async function refreshCatalog() {
  if (loading.value) {
    refreshPending = true;
    return;
  }
  if (dirty.value || saving.value) {
    refreshPending = true;
    return;
  }
  const current = ++catalogGeneration;
  const startingVersion = dirtyVersion;
  try {
    const saved = await $fetch<Saved>(shelfPath.value);
    if (current !== catalogGeneration || !arrangement.value) return;
    if (dirtyVersion !== startingVersion || dirty.value || saving.value) {
      refreshPending = true;
      return;
    }
    applySavedBookshelf(saved, 'The current arrangement could not be read.');
    await loadMatches();
  } catch (error) {
    if (current === catalogGeneration)
      notice.value = `Could not refresh your bookshelf: ${errorText(error)}`;
  } finally {
    if (current === catalogGeneration) resumePendingRefresh();
  }
}
function resumePendingRefresh() {
  if (
    disposed ||
    !refreshPending ||
    loading.value ||
    saving.value ||
    dirty.value ||
    conflict.value
  )
    return;
  refreshPending = false;
  void refreshCatalog();
}
async function save() {
  if (saving.value || !arrangement.value || !dirty.value || conflict.value)
    return;
  saving.value = true;
  saveError.value = '';
  while (dirty.value && !conflict.value) {
    const version = dirtyVersion;
    try {
      const response = await $fetch<{ revision: number; token: string }>(
        shelfPath.value,
        {
          method: 'PUT',
          body: {
            revision: revision.value,
            token: catalogToken.value,
            arrangement: snapshot(arrangement.value),
          },
        },
      );
      revision.value = response.revision;
      catalogToken.value = response.token;
      if (version === dirtyVersion) dirty.value = false;
    } catch (error: unknown) {
      if (isConflictError(error)) conflict.value = true;
      else
        saveError.value =
          'Could not save your bookshelf. Your changes are still here; retry saving.';
      break;
    }
  }
  saving.value = false;
  resumePendingRefresh();
}
function changed() {
  recordHistory();
  markDirty();
}
function markDirty() {
  dirtyVersion++;
  dirty.value = true;
  void save();
}
function sliderChanged(commit: boolean) {
  dirtyVersion++;
  dirty.value = true;
  clearTimeout(sliderSaveTimer);
  if (commit) changed();
  else sliderSaveTimer = setTimeout(() => void save(), 250);
}
function retrySave() {
  saveError.value = '';
  void save();
}
async function reloadNewer() {
  const confirmed = await confirmDialog({
    title: 'Discard unsaved changes?',
    message: 'Discard these unsaved changes and load the newer arrangement?',
    confirmLabel: 'Discard and reload',
    tone: 'danger',
  });
  if (confirmed) void load();
}
async function canLeave(): Promise<boolean> {
  if (!dirty.value && !saving.value) return true;
  return confirmDialog({
    title: 'Leave bookshelf?',
    message: 'Your bookshelf has unsaved changes. Leave anyway?',
    confirmLabel: 'Leave anyway',
    cancelLabel: 'Stay here',
    tone: 'danger',
  });
}
async function showAllBooks() {
  if (await canLeave()) uiStore.setBookshelfActive(false);
}
defineExpose({ canLeave, refreshCatalog });
onBeforeRouteLeave(() => canLeave());
function unloadWarning(event: BeforeUnloadEvent) {
  clearTimeout(viewSaveTimer);
  saveView();
  if (dirty.value || saving.value) {
    event.preventDefault();
    event.returnValue = '';
  }
}
watch(
  () => [props.endpoint, props.personalShelfId],
  () => {
    if (arrangement.value) void loadMatches();
  },
);
function onWheel(event: WheelEvent) {
  if (gestureActive() || (!event.deltaY && !event.deltaX)) return;
  event.preventDefault();
  if (event.shiftKey) {
    camera.y -= event.deltaY;
    camera.x -= event.deltaX;
    return;
  }
  if (Math.abs(event.deltaX) > Math.abs(event.deltaY)) {
    camera.x -= event.deltaX;
    camera.y -= event.deltaY;
    return;
  }
  const nextZoom = Math.max(
    MIN_ZOOM,
    Math.min(MAX_ZOOM, zoom.value * Math.exp(-event.deltaY * 0.0015)),
  );
  if (nextZoom === zoom.value) return;
  if (wall.value) {
    const before = shelfFrame(zoom.value);
    const after = shelfFrame(nextZoom);
    if (before.scale > 0) {
      const bounds = wall.value.getBoundingClientRect();
      const x = event.clientX - bounds.left;
      const y = event.clientY - bounds.top;
      const ratio = after.scale / before.scale;
      camera.x = x - after.left - (x - before.left - camera.x) * ratio;
      camera.y = y - after.floor - (y - before.floor - camera.y) * ratio;
    }
  }
  zoom.value = nextZoom;
}
function touchDistance(touches: TouchList) {
  const first = touches.item(0),
    second = touches.item(1);
  return first && second
    ? Math.hypot(first.clientX - second.clientX, first.clientY - second.clientY)
    : 0;
}
function startTouchPan(touch: Touch) {
  touchPan = {
    x: touch.clientX,
    y: touch.clientY,
    cameraX: camera.x,
    cameraY: camera.y,
    moved: false,
  };
}
function onTouchStart(event: TouchEvent) {
  if (event.touches.length === 2) {
    touchPan = null;
    if (gestureActive() || pan.value) onCancel();
    const distance = touchDistance(event.touches);
    if (distance) pinch = { distance, zoom: zoom.value };
    return;
  }
  if (event.touches.length !== 1 || gestureActive()) return;
  const touch = event.touches.item(0);
  if (touch) startTouchPan(touch);
}
function onTouchMove(event: TouchEvent) {
  if (pinch && event.touches.length === 2) {
    if (event.cancelable) event.preventDefault();
    zoom.value = Math.max(
      MIN_ZOOM,
      Math.min(
        MAX_ZOOM,
        (pinch.zoom * touchDistance(event.touches)) / pinch.distance,
      ),
    );
    return;
  }
  if (!touchPan || event.touches.length !== 1 || gestureActive()) return;
  const touch = event.touches.item(0);
  if (!touch) return;
  if (Math.hypot(touch.clientX - touchPan.x, touch.clientY - touchPan.y) > 5)
    touchPan.moved = true;
  if (!touchPan.moved) return;
  if (event.cancelable) event.preventDefault();
  camera.x = touchPan.cameraX + touch.clientX - touchPan.x;
  camera.y = touchPan.cameraY + touch.clientY - touchPan.y;
  suppressPanClick = true;
}
function onTouchEnd(event: TouchEvent) {
  if (event.touches.length < 2 && pinch) {
    pinch = null;
    const touch = event.touches.item(0);
    if (touch) startTouchPan(touch);
  }
  if (event.touches.length === 0) {
    if (touchPan?.moved)
      setTimeout(() => {
        suppressPanClick = false;
      }, 500);
    touchPan = null;
  }
}
function onKeyDown(event: KeyboardEvent) {
  if (event.key === 'Escape' && editing.value) {
    if (gestureActive()) onCancel();
    else clearSelection();
    return;
  }
  if (bookResize.value && (event.key === 'Control' || event.key === 'Meta')) {
    updateBookResize(true);
    return;
  }
  if (
    editing.value &&
    (event.ctrlKey || event.metaKey) &&
    ['z', 'y'].includes(event.key.toLowerCase()) &&
    !(
      event.target instanceof HTMLElement &&
      event.target.closest('input, textarea, select, [contenteditable="true"]')
    )
  ) {
    event.preventDefault();
    if (event.shiftKey || event.key.toLowerCase() === 'y') redo();
    else undo();
    return;
  }
  if (event.code !== 'Space' || event.altKey || event.ctrlKey || event.metaKey)
    return;
  const target = event.target;
  if (target instanceof HTMLElement) {
    if (target.closest('input, textarea, select, [contenteditable="true"]'))
      return;
    const interactive = target.closest('button, summary');
    if (
      interactive &&
      (!pointerOverWall.value || wall.value?.contains(interactive))
    )
      return;
  }
  if (
    target !== document.body &&
    !(target instanceof Node && wall.value?.contains(target)) &&
    !pointerOverWall.value
  )
    return;
  spaceHeld.value = true;
  event.preventDefault();
}
function onKeyUp(event: KeyboardEvent) {
  if (event.code === 'Space') spaceHeld.value = false;
  if (bookResize.value && (event.key === 'Control' || event.key === 'Meta'))
    updateBookResize(false);
}
function onWindowBlur() {
  spaceHeld.value = false;
  pointerOverWall.value = false;
  onCancel();
}
function startPan(event: PointerEvent) {
  if (editing.value && event.button === 0 && !spaceHeld.value && wall.value) {
    const target = event.target instanceof Element ? event.target : null;
    const book = target?.closest<HTMLElement>('.spine-button') ?? null;
    const byKey = event.ctrlKey || event.metaKey;
    const empty = !target?.closest('button, .shelf-picture');
    if (
      (byKey && (empty || book)) ||
      (empty && event.pointerType === 'mouse')
    ) {
      marquee.value = {
        pointerId: event.pointerId,
        bookId: book?.dataset.bookId ?? null,
        moved: false,
        add: event.shiftKey,
        startX: event.clientX,
        startY: event.clientY,
        x: event.clientX,
        y: event.clientY,
        previousSelection: new Set(selectedBooks.value),
      };
      selectedPicture.value = null;
      event.preventDefault();
      event.stopPropagation();
      attachPointerListeners();
      return;
    }
    if (empty) clearSelection();
  }
  if (event.pointerType === 'touch' && !touchPan) suppressPanClick = false;
  if (
    !wall.value ||
    event.pointerType !== 'mouse' ||
    resizing.value ||
    drag.value ||
    bookcaseDrag.value
  )
    return;
  if (event.button !== 2 && !(event.button === 0 && spaceHeld.value)) return;
  pan.value = {
    pointerId: event.pointerId,
    x: event.clientX,
    y: event.clientY,
    cameraX: camera.x,
    cameraY: camera.y,
  };
  suppressPanClick = event.button === 0;
  event.preventDefault();
  event.stopPropagation();
  attachPointerListeners();
}
function preventPanClick(event: MouseEvent) {
  if (!suppressPanClick) return;
  event.preventDefault();
  event.stopPropagation();
  suppressPanClick = false;
}
onMounted(() => {
  watch(
    () => authUser.value?.id,
    (userId) => {
      clearTimeout(viewSaveTimer);
      saveView();
      viewKey = userId ? bookshelfViewKey(userId, shelfPath.value) : null;
      centerBookshelf();
      automaticView.value = null;
      if (userId && viewKey) {
        try {
          automaticView.value = readAutomaticView(
            localStorage,
            automaticViewKey(userId, shelfPath.value),
          );
          const savedView = readBookshelfView(localStorage, viewKey);
          if (savedView) {
            camera.x = savedView.x;
            camera.y = savedView.y;
            zoom.value = savedView.zoom;
          }
        } catch {
          // Accessing localStorage itself can fail in restricted browser contexts.
        }
      }
    },
    { immediate: true },
  );
  if (wall.value) {
    observer = new ResizeObserver(([entry]) => {
      if (entry) {
        width.value = entry.contentRect.width;
        viewportHeight.value = entry.contentRect.height;
      }
    });
    observer.observe(wall.value);
    wall.value.addEventListener('wheel', onWheel, { passive: false });
    wall.value.addEventListener('touchstart', onTouchStart, { passive: true });
    wall.value.addEventListener('touchmove', onTouchMove, { passive: false });
    wall.value.addEventListener('touchend', onTouchEnd);
    wall.value.addEventListener('touchcancel', onTouchEnd);
  }
  window.addEventListener('beforeunload', unloadWarning);
  window.addEventListener('keydown', onKeyDown);
  window.addEventListener('keyup', onKeyUp);
  window.addEventListener('blur', onWindowBlur);
  void load();
});
onBeforeUnmount(() => {
  clearTimeout(viewSaveTimer);
  clearTimeout(sliderSaveTimer);
  saveView();
  disposed = true;
  generation++;
  catalogGeneration++;
  observer?.disconnect();
  wall.value?.removeEventListener('wheel', onWheel);
  wall.value?.removeEventListener('touchstart', onTouchStart);
  wall.value?.removeEventListener('touchmove', onTouchMove);
  wall.value?.removeEventListener('touchend', onTouchEnd);
  wall.value?.removeEventListener('touchcancel', onTouchEnd);
  window.removeEventListener('beforeunload', unloadWarning);
  window.removeEventListener('keydown', onKeyDown);
  window.removeEventListener('keyup', onKeyUp);
  window.removeEventListener('blur', onWindowBlur);
  if (scrollFrame !== null) cancelAnimationFrame(scrollFrame);
  detachPointerListeners();
});

function setView(next: AutomaticView | null) {
  if (gestureActive()) return;
  const editsStop = editing.value && next;
  clearSelection();
  if (editsStop) editing.value = false;
  // Keep the zoom, and return to the first shelf for a new arrangement.
  if (!next !== !automaticView.value) {
    camera.x = 0;
    camera.y = 0;
  }
  automaticView.value = next;
  const userId = authUser.value?.id;
  if (!userId) return;
  try {
    saveAutomaticView(
      localStorage,
      automaticViewKey(userId, shelfPath.value),
      next,
    );
  } catch {
    // Accessing localStorage itself can fail in restricted browser contexts.
  }
}
// While the setup panel previews a shape, show as many bookcases as possible.
let cameraBeforeSetup: { x: number; y: number; zoom: number } | null = null;
function previewSetup(next: BookcaseSetup | null) {
  if (next && !setup.value) {
    clearSelection();
    cameraBeforeSetup = { ...camera, zoom: zoom.value };
  }
  setup.value = next;
  if (next) fitBookshelf();
  else if (cameraBeforeSetup) {
    camera.x = cameraBeforeSetup.x;
    camera.y = cameraBeforeSetup.y;
    zoom.value = cameraBeforeSetup.zoom;
    cameraBeforeSetup = null;
  }
}
function applySetup() {
  const layout = planned.value && parseBookshelf(planned.value);
  if (!layout) {
    notice.value = 'This needs too many bookcases to save.';
    return;
  }
  cameraBeforeSetup = null;
  setup.value = null;
  arrangement.value = layout;
  changed();
}
// The panel goes away with edit mode, so its preview must go away too.
watch(editing, (isEditing) => {
  if (!isEditing) previewSetup(null);
});
async function replaceCustom() {
  const view = automatic.value;
  if (!view || !canEdit.value) return;
  const confirmed = await confirmDialog({
    title: 'Use this view as the custom arrangement?',
    message: `This replaces the custom arrangement${
      props.personalShelfId ? '' : ' for everyone who uses this library'
    }. You can undo it until you leave this page.`,
    confirmLabel: 'Replace arrangement',
  });
  if (!confirmed || automatic.value !== view) return;
  const layout = parseBookshelf(customFromView(view));
  if (!layout) {
    notice.value = 'This view needs too many bookcases to save.';
    return;
  }
  setView(null);
  arrangement.value = layout;
  changed();
  editing.value = true;
  notice.value = 'This view is now the custom arrangement.';
}
function toggleEdit() {
  if (automaticView.value) setView(null);
  editing.value = !editing.value;
  clearSelection();
}
async function addPicture(event: Event) {
  const input = event.target;
  if (
    !(input instanceof HTMLInputElement) ||
    !input.files?.[0] ||
    !arrangement.value
  )
    return;
  const file = input.files[0];
  input.value = '';
  const path = picturePath.value;
  const uploadGeneration = catalogGeneration;
  if ((arrangement.value.pictures?.length ?? 0) >= 100) {
    notice.value = 'This shelf already has 100 pictures.';
    return;
  }
  uploadingPicture.value = true;
  try {
    const form = new FormData();
    form.append('file', file);
    const uploaded = await $fetch<{
      id: string;
      width: number;
      height: number;
    }>(path, { method: 'POST', body: form });
    if (
      !arrangement.value ||
      path !== picturePath.value ||
      uploadGeneration !== catalogGeneration ||
      !canEdit.value
    ) {
      notice.value =
        'The shelf changed during the upload. Add the picture again.';
      return;
    }
    const frame = shelfFrame(zoom.value);
    const factor = Math.min(1, 200 / Math.max(uploaded.width, uploaded.height));
    const picture: ShelfPicture = {
      id: uploaded.id,
      assetId: uploaded.id,
      x: Math.round((width.value / 2 - frame.left - camera.x) / scale.value),
      y: Math.round(
        (frame.floor + camera.y - viewportHeight.value / 2) / scale.value,
      ),
      width: Math.max(10, Math.round(uploaded.width * factor)),
      height: Math.max(10, Math.round(uploaded.height * factor)),
      rotation: 0,
    };
    (arrangement.value.pictures ??= []).push(picture);
    clearSelection();
    selectedPicture.value = picture.id;
    changed();
  } catch (error) {
    notice.value = `Could not upload this picture: ${errorText(error)}`;
  } finally {
    uploadingPicture.value = false;
  }
}
function startPicture(event: PointerEvent, picture: ShelfPicture) {
  if (!editing.value || event.button !== 0) return;
  clearSelection();
  selectedPicture.value = picture.id;
  pictureDrag.value = {
    pointerId: event.pointerId,
    id: picture.id,
    startX: event.clientX,
    startY: event.clientY,
    x: picture.x,
    y: picture.y,
    previewX: picture.x,
    previewY: picture.y,
  };
  event.preventDefault();
  attachPointerListeners();
}
const currentPicture = computed(() =>
  arrangement.value?.pictures?.find(
    (picture) => picture.id === selectedPicture.value,
  ),
);
function changePicture(
  field: 'width' | 'rotation',
  event: Event,
  commit = false,
) {
  if (!currentPicture.value || !(event.target instanceof HTMLInputElement))
    return;
  const picture = currentPicture.value;
  const value = Number(event.target.value);
  if (field === 'width') {
    if (pictureResizeRatio?.id !== picture.id)
      pictureResizeRatio = {
        id: picture.id,
        ratio: picture.height / picture.width,
      };
    picture.height = Math.max(
      10,
      Math.min(4000, Math.round(pictureResizeRatio.ratio * value)),
    );
    picture.width = value;
  } else picture.rotation = value;
  sliderChanged(commit);
  if (commit) pictureResizeRatio = null;
}
function removePicture() {
  if (!arrangement.value || !selectedPicture.value) return;
  const pictures = arrangement.value.pictures;
  const index = pictures?.findIndex(
    (picture) => picture.id === selectedPicture.value,
  );
  if (!pictures || index === undefined || index < 0) return;
  pictures.splice(index, 1);
  selectedPicture.value = null;
  changed();
}
function addBookcase() {
  if (!arrangement.value) return;
  arrangement.value.bookcases.push(
    emptyBookcase(toRaw(arrangement.value).bookcases.at(-1)),
  );
  changed();
  void nextTick(() => {
    const viewport = wall.value;
    const last = viewport?.querySelector<HTMLElement>(
      '[data-bookcase-id]:last-child',
    );
    if (!viewport || !last) return;
    const view = viewport.getBoundingClientRect();
    const rect = last.getBoundingClientRect();
    if (rect.right > view.right - WALL_SIDE_PADDING)
      camera.x -= rect.right - view.right + WALL_SIDE_PADDING;
    else if (rect.left < view.left + WALL_SIDE_PADDING)
      camera.x += view.left + WALL_SIDE_PADDING - rect.left;
  });
}
function addShelf(shelf: Shelf) {
  const bookcase = getBookcase(shelf.id);
  if (!bookcase) return;
  const index = bookcase.shelves.findIndex((entry) => entry.id === shelf.id);
  if (index < 0) return;
  const added = emptyShelf(shelf.height);
  keepFrame(() => bookcase.shelves.splice(index, 0, added));
  clearSelection();
  changed();
  void nextTick(() => {
    const viewport = wall.value;
    const canvas = [
      ...(viewport?.querySelectorAll<HTMLElement>('[data-shelf-canvas]') ?? []),
    ].find((entry) => entry.dataset.shelfCanvas === added.id);
    if (!viewport || !canvas) return;
    const top = viewport.getBoundingClientRect().top + 8;
    const shelfTop = canvas.getBoundingClientRect().top;
    if (shelfTop < top) camera.y += top - shelfTop;
  });
}
function removeShelf(shelf: Shelf) {
  const bookcase = getBookcase(shelf.id);
  if (!bookcase) return;
  if (shelf.items.length) {
    notice.value = 'Move the books off this shelf first.';
    return;
  }
  if (bookcase.shelves.length === 1) {
    notice.value = 'A bookcase needs at least one shelf.';
    return;
  }
  const index = bookcase.shelves.findIndex((item) => item.id === shelf.id);
  if (index < 0) return;
  keepFrame(() => bookcase.shelves.splice(index, 1));
  changed();
}
function removeBookcase(shelf: Shelf) {
  const bookcase = getBookcase(shelf.id);
  if (!arrangement.value || !bookcase) return;
  if (bookcase.shelves.some((entry) => entry.items.length)) {
    notice.value = 'Move the books out of this bookcase first.';
    return;
  }
  if (arrangement.value.bookcases.length === 1) {
    notice.value = 'Keep at least one bookcase.';
    return;
  }
  const index = arrangement.value.bookcases.findIndex(
    (entry) => entry.id === bookcase.id,
  );
  if (index < 0) return;
  arrangement.value.bookcases.splice(index, 1);
  changed();
}
function shiftBook(delta: number) {
  const found = activePlacement();
  if (!found) return;
  const items = shiftStackBook(
    toRaw(found.shelf),
    found.bookcase.width,
    found.book.id,
    delta,
  );
  if (!items) {
    notice.value = 'Make room before shifting this book.';
    return;
  }
  found.shelf.items = items;
  changed();
}
function activePlacement() {
  return activeBook.value && arrangement.value
    ? findBook(arrangement.value, activeBook.value)
    : undefined;
}
function selectedInOrder() {
  return arrangement.value
    ? readingOrder(toRaw(arrangement.value)).filter((id) =>
        selectedBooks.value.has(id),
      )
    : [];
}
function selectBook(
  id: string,
  keys: { shiftKey?: boolean; ctrlKey?: boolean; metaKey?: boolean },
) {
  stopNotice();
  selectedPicture.value = null;
  const from = activeBook.value;
  if (keys.shiftKey && from && arrangement.value) {
    const order = readingOrder(toRaw(arrangement.value));
    const ends = [order.indexOf(from), order.indexOf(id)];
    selectedBooks.value = new Set([
      ...selectedBooks.value,
      ...order.slice(Math.min(...ends), Math.max(...ends) + 1),
    ]);
  } else if (keys.ctrlKey || keys.metaKey || adding.value) {
    const next = new Set(selectedBooks.value);
    if (next.delete(id)) {
      selectedBooks.value = next;
      activeBook.value = [...next].at(-1) ?? null;
      return;
    }
    selectedBooks.value = next.add(id);
  } else selectedBooks.value = new Set([id]);
  activeBook.value = id;
}
function setSelection(books: Set<string>) {
  selectedBooks.value = books;
  if (!activeBook.value || !books.has(activeBook.value))
    activeBook.value = [...books][0] ?? null;
}
function selectShelf() {
  const found = activePlacement();
  if (!found) return;
  selectedBooks.value = new Set(
    found.shelf.items.flatMap((item) => item.books.map((book) => book.id)),
  );
}
function sizeOf(id: string) {
  return arrangement.value
    ? findBook(toRaw(arrangement.value), id)?.book
    : undefined;
}
// A single book gathers its series, or its author when it has no series.
const gatherable = computed<DockSelection['gather']>(() => {
  const id = activeBook.value;
  if (!id) return null;
  if (selectedBooks.value.size > 1)
    return { label: 'Gather together', ids: selectedInOrder() };
  const { series, authorSort } = bookFor(id);
  const books = catalog.value.filter((book) =>
    series ? book.series?.id === series.id : book.authorSort === authorSort,
  );
  if ((!series && !authorSort) || books.length < 2) return null;
  return {
    label: `Gather ${series ? 'series' : 'author'} · ${books.length}`,
    ids: orderedIds(books, series ? 'series' : 'author', () => undefined),
  };
});
function gather() {
  const group = gatherable.value;
  if (!group || !arrangement.value || !activeBook.value) return;
  apply(
    gatherBooks(toRaw(arrangement.value), group.ids, activeBook.value),
    `Gathered ${count(group.ids.length, 'book')}.`,
    'This shelf is too short for these books. Make it taller, then gather them.',
  );
  selectedBooks.value = new Set(group.ids);
}
function orderSelection(order: BookOrder) {
  if (!arrangement.value) return;
  const books = catalog.value.filter((book) =>
    selectedBooks.value.has(book.id),
  );
  apply(
    orderBooks(toRaw(arrangement.value), orderedIds(books, order, sizeOf)),
    `Put ${count(books.length, 'book')} in order.`,
    'These books do not fit in that order. Make a shelf taller first.',
  );
}
function setFlat(flat: boolean) {
  if (!arrangement.value) return;
  const ids = selectedInOrder();
  const change = flat ? layFlat : standUp;
  apply(
    change(toRaw(arrangement.value), ids),
    '',
    flat
      ? 'This stack does not fit on the shelf. Select fewer books.'
      : 'These books do not fit upright on this shelf.',
  );
}
function bookFor(id: string): CatalogBook {
  return byId.value.get(id) ?? { id, title: 'Unavailable book' };
}
function onBookClick(event: MouseEvent, id: string) {
  if (!editing.value) {
    void navigateTo(`/books/${id}`);
    return;
  }
  // The pointer gesture selects books. This handles the keyboard.
  if (event.detail === 0) selectBook(id, event);
}
function startBook(
  event: PointerEvent,
  shelf: Shelf,
  item: ShelfItem,
  book: ShelfBook,
  whole = false,
) {
  if (!editing.value || event.button !== 0) return;
  selectedPicture.value = null;
  if (
    !whole &&
    selectedBooks.value.size > 1 &&
    selectedBooks.value.has(book.id)
  ) {
    if (!wall.value || !arrangement.value) return;
    const rect = wall.value.getBoundingClientRect();
    const frame = shelfFrame(zoom.value);
    const currentScale = scale.value;
    const anchorX =
      (event.clientX - rect.left - frame.left - camera.x) / currentScale;
    const anchorY =
      (rect.top + frame.floor + camera.y - event.clientY) / currentScale;
    const books = bookshelfRows(arrangement.value).flatMap((row) =>
      row.shelf.items.flatMap((entry) => {
        let bottom = row.floor + SHELF_FLOOR;
        return entry.books.flatMap((placement) => {
          const width = entry.horizontal ? placement.height : placement.width;
          const height = entry.horizontal ? placement.width : placement.height;
          const top = anchorY - bottom - height;
          if (entry.horizontal) bottom += height;
          if (!selectedBooks.value.has(placement.id)) return [];
          return [
            {
              book: placement,
              horizontal: entry.horizontal,
              left:
                row.left +
                entry.x +
                (entry.horizontal ? (placement.offsetX ?? 0) : 0) -
                anchorX,
              top,
              width,
              height,
            },
          ];
        });
      }),
    );
    const layout = toRaw(arrangement.value);
    const lifted = liftBooks(layout, selectedBooks.value);
    const grabbed = findBook(
      {
        bookcases: [
          {
            id: '',
            width: 0,
            shelves: [{ id: '', height: 0, items: lifted.items }],
          },
        ],
      },
      book.id,
    );
    const row = bookshelfRows(layout).find(
      (entry) => entry.shelf.id === shelf.id,
    );
    if (!grabbed || !row) return;
    groupDrag.value = {
      pointerId: event.pointerId,
      shelfId: shelf.id,
      grabX:
        grabbed.item.x +
        (grabbed.book.offsetX ?? 0) +
        anchorX -
        row.left -
        item.x -
        (item.horizontal ? (book.offsetX ?? 0) : 0),
      severalShelves:
        bookshelfRows(layout).filter((entry) =>
          entry.shelf.items.some((placed) =>
            placed.books.some((entry) => selectedBooks.value.has(entry.id)),
          ),
        ).length > 1,
      lifted,
      startX: event.clientX,
      startY: event.clientY,
      x: event.clientX,
      y: event.clientY,
      scale: currentScale,
      books,
      moved: false,
    };
    wall.value.setPointerCapture(event.pointerId);
    event.preventDefault();
    attachPointerListeners();
    return;
  }
  stopNotice();
  const target = event.currentTarget;
  if (!(target instanceof HTMLElement)) return;
  const canvas = target.closest<HTMLElement>('[data-shelf-canvas]');
  const stack = target.closest<HTMLElement>('.stack-control');
  if (whole ? !stack : !canvas) return;
  const rect = (whole ? stack! : target).getBoundingClientRect(),
    shelfScale = scale.value;
  drag.value = {
    bookId: book.id,
    shelfId: shelf.id,
    whole,
    item: toRaw(item),
    startX: event.clientX,
    startY: event.clientY,
    offsetX: (event.clientX - rect.left) / shelfScale,
    offsetY: (event.clientY - rect.top) / shelfScale,
    scale: shelfScale,
    moved: false,
    moving: whole
      ? toRaw(item)
      : { ...toRaw(item), books: [{ ...toRaw(book), offsetX: 0 }] },
    x: event.clientX,
    y: event.clientY,
  };
  // The preview can replace the pressed element, so the wall keeps the pointer.
  wall.value?.setPointerCapture(event.pointerId);
  event.preventDefault();
  attachPointerListeners();
}
function startResize(event: PointerEvent, shelf: Shelf) {
  if (!editing.value || event.button !== 0) return;
  const bookcase = getBookcase(shelf.id);
  if (!bookcase) return;
  resizing.value = {
    axis: 'height',
    shelfId: shelf.id,
    start: event.clientY,
    original: shelf.height,
    scale: scale.value,
    floor: shelfFrame(zoom.value).floor,
    cameraY: camera.y,
  };
  event.preventDefault();
  attachPointerListeners();
}
function adjustShelfHeight(shelf: Shelf, amount: number) {
  const next = Math.max(
    minimumShelfHeight(shelf),
    Math.min(SHELF_MAX_HEIGHT, shelf.height + amount),
  );
  if (next !== shelf.height) {
    keepFrame(() => {
      shelf.height = next;
    });
    changed();
  }
}
function adjustBookcaseWidth(bookcase: Bookcase, amount: number) {
  const next = Math.max(
    minimumBookcaseWidth(bookcase),
    Math.min(SHELF_MAX_WIDTH, bookcase.width + amount),
  );
  if (next !== bookcase.width) {
    bookcase.width = next;
    changed();
  }
}
function fitShelf(shelf: Shelf) {
  if (shelf.items.length)
    adjustShelfHeight(
      shelf,
      minimumShelfHeight(shelf) + FIT_HEADROOM - shelf.height,
    );
}
function fitBookcase(bookcase: Bookcase) {
  adjustBookcaseWidth(
    bookcase,
    minimumBookcaseWidth(bookcase) - bookcase.width,
  );
}
function startBookcaseResize(event: PointerEvent, bookcase: Bookcase) {
  if (!editing.value || event.button !== 0) return;
  resizing.value = {
    axis: 'width',
    bookcaseId: bookcase.id,
    start: event.clientX,
    original: bookcase.width,
    scale: scale.value,
  };
  event.preventDefault();
  attachPointerListeners();
}
function startBookcaseDrag(event: PointerEvent, bookcase: Bookcase) {
  if (!editing.value || event.button !== 0 || !wall.value) return;
  stopNotice();
  bookcaseDrag.value = {
    id: bookcase.id,
    pointerId: event.pointerId,
    startX: event.clientX,
    x: event.clientX,
    startCameraX: camera.x,
    cameraX: camera.x,
    beforeId: null,
    moved: false,
  };
  clearSelection();
  event.preventDefault();
  attachPointerListeners();
}
function moveBookcase(id: string, beforeId: string | null) {
  if (!arrangement.value || id === beforeId) return;
  const cases = arrangement.value.bookcases;
  const from = cases.findIndex((entry) => entry.id === id);
  const before =
    beforeId === null
      ? cases.length
      : cases.findIndex((entry) => entry.id === beforeId);
  if (from < 0 || before < 0) return;
  const to = before > from ? before - 1 : before;
  if (to === from) return;
  const [entry] = cases.splice(from, 1);
  if (!entry) return;
  cases.splice(to, 0, toRaw(entry));
  changed();
}
function moveBookcaseBy(id: string, direction: -1 | 1) {
  const cases = arrangement.value?.bookcases;
  if (!cases) return;
  const index = cases.findIndex((entry) => entry.id === id);
  if (index < 0 || index + direction < 0 || index + direction >= cases.length)
    return;
  moveBookcase(
    id,
    direction < 0 ? cases[index - 1]!.id : (cases[index + 2]?.id ?? null),
  );
}
function updateBookcaseTarget() {
  const state = bookcaseDrag.value;
  if (!state?.moved || !wall.value) return;
  const cases = [
    ...wall.value.querySelectorAll<HTMLElement>('[data-bookcase-id]'),
  ].filter((element) => element.dataset.bookcaseId !== state.id);
  const next = cases.find((element) => {
    const rect = element.getBoundingClientRect();
    return state.x < rect.left + rect.width / 2;
  });
  state.beforeId = next?.dataset.bookcaseId ?? null;
}
function stopBookcaseScroll() {
  if (scrollFrame !== null) cancelAnimationFrame(scrollFrame);
  scrollFrame = null;
}
function scrollBookcaseDrag() {
  scrollFrame = null;
  const state = bookcaseDrag.value;
  const viewport = wall.value;
  if (!state?.moved || !viewport) return;
  const rect = viewport.getBoundingClientRect();
  const edge = Math.min(70, rect.width / 4);
  const distance =
    state.x < rect.left + edge
      ? state.x - (rect.left + edge)
      : state.x > rect.right - edge
        ? state.x - (rect.right - edge)
        : 0;
  if (!distance) return;
  camera.x -= Math.max(-18, Math.min(18, distance * 0.3));
  state.cameraX = camera.x;
  updateBookcaseTarget();
  void nextTick(updateBookcaseTarget);
  scrollFrame = requestAnimationFrame(scrollBookcaseDrag);
}
function queueBookcaseScroll() {
  if (scrollFrame === null)
    scrollFrame = requestAnimationFrame(scrollBookcaseDrag);
}
function attachPointerListeners() {
  window.addEventListener('pointermove', onMove);
  window.addEventListener('pointerup', onUp);
  window.addEventListener('pointercancel', onCancel);
}
function detachPointerListeners() {
  window.removeEventListener('pointermove', onMove);
  window.removeEventListener('pointerup', onUp);
  window.removeEventListener('pointercancel', onCancel);
}
/** Preview a drop, or clear the preview when the pointer is not on a shelf. */
function previewDrop(clientX: number, clientY: number) {
  const state = drag.value;
  const group = groupDrag.value;
  const layout = toRaw(arrangement.value);
  const canvas = shelfCanvasAt(clientX, clientY);
  const id = canvas?.dataset.shelfCanvas;
  const row =
    layout && bookshelfRows(layout).find((entry) => entry.shelf.id === id);
  if (!canvas || !layout || !row) {
    setPreview(null);
    return false;
  }
  const rect = canvas.getBoundingClientRect();
  const x = (clientX - rect.left) / scale.value;
  if (group) {
    const together = group.severalShelves
      ? moveSelectedBooks(
          layout,
          selectedBooks.value,
          group.shelfId,
          row.shelf.id,
          (clientX - group.startX) / group.scale,
        )
      : null;
    setPreview(
      together
        ? { layout: together, displaced: [] }
        : dropItems(toRaw(group.lifted), row.shelf.id, x - group.grabX),
    );
    return true;
  }
  const origin = state && toRaw(getShelf(state.shelfId));
  if (!state || !origin) return false;
  const drop = planShelfDrop(
    origin,
    row.shelf,
    row.right - row.left,
    state.bookId,
    state.whole,
    x,
    (rect.bottom - clientY) / scale.value - SHELF_FLOOR,
    state.offsetX,
    state.offsetY,
  );
  if (!drop) return false;
  state.moving = drop.moving;
  setPreview(
    makeSpace(
      withShelfItems(layout, origin.id, drop.sourceItems),
      row.shelf.id,
      drop.items,
      new Set(drop.moving.books.map((book) => book.id)),
    ),
  );
  return true;
}
function startBookResize(event: PointerEvent, axis: SizeAxis) {
  const found = activePlacement();
  if (!found || event.button !== 0) return;
  const ids =
    axis === 'height' ? new Set(selectedBooks.value) : new Set([found.book.id]);
  bookResize.value = {
    pointerId: event.pointerId,
    axis,
    id: found.book.id,
    ids,
    alongX: (axis === 'width') !== found.item.horizontal,
    startX: event.clientX,
    startY: event.clientY,
    x: event.clientX,
    y: event.clientY,
    free: event.ctrlKey || event.metaKey,
    original: found.book[axis],
    size: found.book[axis],
    limit: sizeLimit(axis, ids),
    scale: scale.value,
    neighbors: neighborSizes(
      toRaw(arrangement.value!),
      found.book.id,
      axis,
    ).filter((entry) => !ids.has(entry.id)),
    match: null,
  };
  stopNotice();
  event.preventDefault();
  attachPointerListeners();
}
// Upright books stop at the top of the shortest shelf that holds one of them.
function sizeLimit(axis: SizeAxis, ids: ReadonlySet<string>) {
  if (axis === 'width') return BOOK_MAX_WIDTH;
  return Math.min(
    BOOK_MAX_HEIGHT,
    ...allShelves.value
      .filter((shelf) =>
        shelf.items.some(
          (item) =>
            !item.horizontal && item.books.some((book) => ids.has(book.id)),
        ),
      )
      .map((shelf) => shelf.height - SHELF_FLOOR),
  );
}
function resized(ids: ReadonlySet<string>, axis: SizeAxis, size: number) {
  return changeBooks(toRaw(arrangement.value!), ids, (book) =>
    axis === 'height'
      ? { ...book, height: size, manualHeight: true }
      : { ...book, width: size, manualWidth: true },
  );
}
/** Follow the pointer, and match a neighbor within reach unless free is held. */
function updateBookResize(free: boolean) {
  const state = bookResize.value;
  if (!state) return;
  state.free = free;
  const delta = state.alongX ? state.x - state.startX : state.startY - state.y;
  const wanted = state.original + delta / state.scale;
  const minimum = state.axis === 'height' ? BOOK_MIN_HEIGHT : BOOK_MIN_WIDTH;
  const match = free
    ? undefined
    : snapSize(
        wanted,
        state.neighbors.filter(
          ({ size }) => size >= minimum && size <= state.limit,
        ),
        SNAP_PIXELS / state.scale,
      );
  const size =
    match?.size ?? Math.max(minimum, Math.min(state.limit, Math.round(wanted)));
  if (size !== state.size) {
    const result =
      size === state.original ? null : resized(state.ids, state.axis, size);
    if (!result && size !== state.original) return;
    state.size = size;
    setPreview(result);
  }
  state.match = match ?? null;
}
function finishResize(ids: ReadonlySet<string>, result: Arranged | null) {
  if (result)
    adjustments.value = adjustments.value.filter((id) => !ids.has(id));
  apply(result, '', 'That size does not fit. Make room first.');
}
function nudgeSize(event: KeyboardEvent, axis: SizeAxis) {
  const step = { ArrowUp: 1, ArrowRight: 1, ArrowDown: -1, ArrowLeft: -1 }[
    event.key
  ];
  const found = activePlacement();
  if (!step || !found) return;
  event.preventDefault();
  event.stopPropagation();
  const ids =
    axis === 'height' ? new Set(selectedBooks.value) : new Set([found.book.id]);
  const size = Math.max(
    axis === 'height' ? BOOK_MIN_HEIGHT : BOOK_MIN_WIDTH,
    Math.min(
      sizeLimit(axis, ids),
      found.book[axis] + step * (event.shiftKey ? 10 : 1),
    ),
  );
  if (size !== found.book[axis]) finishResize(ids, resized(ids, axis, size));
}
function onMove(event: PointerEvent) {
  if (pictureDrag.value) {
    const state = pictureDrag.value;
    if (event.pointerId !== state.pointerId) return;
    state.previewX = Math.max(
      -100000,
      Math.min(
        100000,
        Math.round(state.x + (event.clientX - state.startX) / scale.value),
      ),
    );
    state.previewY = Math.max(
      -100000,
      Math.min(
        100000,
        Math.round(state.y - (event.clientY - state.startY) / scale.value),
      ),
    );
    return;
  }
  if (bookResize.value) {
    const state = bookResize.value;
    if (event.pointerId !== state.pointerId) return;
    state.x = event.clientX;
    state.y = event.clientY;
    updateBookResize(event.ctrlKey || event.metaKey);
    return;
  }
  if (marquee.value) {
    const state = marquee.value;
    if (event.pointerId !== state.pointerId) return;
    state.x = event.clientX;
    state.y = event.clientY;
    if (Math.hypot(state.x - state.startX, state.y - state.startY) > 3)
      state.moved = true;
    if (state.moved) updateMarqueeSelection(state);
    return;
  }
  if (groupDrag.value) {
    if (event.pointerId === groupDrag.value.pointerId) {
      groupDrag.value.x = event.clientX;
      groupDrag.value.y = event.clientY;
      if (
        Math.hypot(
          event.clientX - groupDrag.value.startX,
          event.clientY - groupDrag.value.startY,
        ) > 5
      )
        groupDrag.value.moved = true;
      if (groupDrag.value.moved) previewDrop(event.clientX, event.clientY);
    }
    return;
  }
  if (pan.value) {
    if (event.pointerId !== pan.value.pointerId || !wall.value) return;
    camera.x = pan.value.cameraX + event.clientX - pan.value.x;
    camera.y = pan.value.cameraY + event.clientY - pan.value.y;
    return;
  }
  if (bookcaseDrag.value) {
    const state = bookcaseDrag.value;
    if (event.pointerId !== state.pointerId) return;
    state.x = event.clientX;
    state.cameraX = camera.x;
    if (Math.abs(state.x - state.startX) > 5) state.moved = true;
    if (state.moved) {
      updateBookcaseTarget();
      queueBookcaseScroll();
    }
    return;
  }
  if (resizing.value) {
    const state = resizing.value;
    const coordinate = state.axis === 'width' ? event.clientX : event.clientY;
    const delta = (coordinate - state.start) / state.scale;
    const proposed = Math.round(
      state.original + (state.axis === 'height' ? -delta : delta),
    );
    if (state.axis === 'width') {
      const bookcase = bookcaseById(state.bookcaseId);
      if (bookcase)
        bookcase.width = Math.max(
          minimumBookcaseWidth(bookcase),
          Math.min(SHELF_MAX_WIDTH, proposed),
        );
    } else {
      const shelf = getShelf(state.shelfId);
      if (shelf) {
        const fit = minimumShelfHeight(shelf) + FIT_HEADROOM;
        const snaps =
          shelf.items.length > 0 &&
          !event.ctrlKey &&
          !event.metaKey &&
          Math.abs(proposed - fit) < SNAP_PIXELS / state.scale;
        shelf.height = Math.max(
          minimumShelfHeight(shelf),
          Math.min(SHELF_MAX_HEIGHT, snaps ? fit : proposed),
        );
        camera.y = state.cameraY + state.floor - shelfFrame(zoom.value).floor;
      }
    }
    return;
  }
  const state = drag.value;
  if (!state) return;
  state.x = event.clientX;
  state.y = event.clientY;
  if (
    Math.hypot(event.clientX - state.startX, event.clientY - state.startY) > 5
  )
    state.moved = true;
  if (state.moved) previewDrop(event.clientX, event.clientY);
}
function updateMarqueeSelection(state: NonNullable<typeof marquee.value>) {
  if (!wall.value || !arrangement.value) return;
  const rect = wall.value.getBoundingClientRect();
  const frame = shelfFrame(zoom.value);
  const worldX = (x: number) =>
    (x - rect.left - frame.left - camera.x) / scale.value;
  const worldY = (y: number) =>
    (rect.top + frame.floor + camera.y - y) / scale.value;
  const found = booksInRectangle(toRaw(arrangement.value), {
    left: Math.min(worldX(state.startX), worldX(state.x)),
    right: Math.max(worldX(state.startX), worldX(state.x)),
    bottom: Math.min(worldY(state.startY), worldY(state.y)),
    top: Math.max(worldY(state.startY), worldY(state.y)),
  });
  setSelection(
    state.add ? new Set([...state.previousSelection, ...found]) : found,
  );
}
function onUp(event: PointerEvent) {
  if (pictureDrag.value) {
    const state = pictureDrag.value;
    if (event.pointerId !== state.pointerId) return;
    pictureDrag.value = null;
    detachPointerListeners();
    const picture = arrangement.value?.pictures?.find(
      (entry) => entry.id === state.id,
    );
    if (picture && (state.previewX !== state.x || state.previewY !== state.y)) {
      picture.x = state.previewX;
      picture.y = state.previewY;
      changed();
    }
    return;
  }
  if (marquee.value) {
    if (event.pointerId !== marquee.value.pointerId) return;
    const state = marquee.value;
    marquee.value = null;
    detachPointerListeners();
    if (state.moved) {
      state.x = event.clientX;
      state.y = event.clientY;
      updateMarqueeSelection(state);
    } else if (state.bookId) selectBook(state.bookId, event);
    else if (!state.add) clearSelection();
    return;
  }
  if (groupDrag.value) {
    const state = groupDrag.value;
    if (event.pointerId !== state.pointerId) return;
    groupDrag.value = null;
    detachPointerListeners();
    if (!state.moved) {
      const id = document
        .elementsFromPoint(event.clientX, event.clientY)
        .map((el) => el.closest<HTMLElement>('.spine-button'))
        .find(Boolean)?.dataset.bookId;
      if (id) selectBook(id, event);
      return;
    }
    groupDrag.value = state;
    const onShelf = previewDrop(event.clientX, event.clientY);
    groupDrag.value = null;
    apply(
      preview.value,
      '',
      onShelf
        ? 'The selected books do not fit together on that shelf.'
        : 'Drop onto a shelf to move the books.',
    );
    return;
  }
  if (bookResize.value) {
    const state = bookResize.value;
    if (event.pointerId !== state.pointerId) return;
    bookResize.value = null;
    detachPointerListeners();
    if (preview.value) finishResize(state.ids, preview.value);
    return;
  }
  if (pan.value && event.pointerId !== pan.value.pointerId) return;
  if (bookcaseDrag.value && event.pointerId !== bookcaseDrag.value.pointerId)
    return;
  detachPointerListeners();
  if (pan.value) {
    pan.value = null;
    setTimeout(() => {
      suppressPanClick = false;
    }, 0);
    return;
  }
  if (bookcaseDrag.value) {
    const state = bookcaseDrag.value;
    state.x = event.clientX;
    updateBookcaseTarget();
    stopBookcaseScroll();
    bookcaseDrag.value = null;
    if (state.moved) moveBookcase(state.id, state.beforeId);
    return;
  }
  if (resizing.value) {
    const state = resizing.value;
    const current =
      state.axis === 'width'
        ? bookcaseById(state.bookcaseId)?.width
        : getShelf(state.shelfId)?.height;
    resizing.value = null;
    if (current !== undefined && current !== state.original) changed();
    return;
  }
  const state = drag.value;
  if (!state) return;
  if (!state.moved) {
    drag.value = null;
    selectBook(state.bookId, event);
    return;
  }
  const onShelf = previewDrop(event.clientX, event.clientY);
  drag.value = null;
  apply(
    preview.value,
    '',
    onShelf
      ? 'This book will not fit on that shelf.'
      : 'Drop onto a shelf to move the book.',
  );
  if (!state.whole) selectedBooks.value = new Set([state.bookId]);
  activeBook.value = state.bookId;
  if (state.whole)
    selectedBooks.value = new Set(state.item.books.map((book) => book.id));
}
function onCancel() {
  detachPointerListeners();
  stopBookcaseScroll();
  pan.value = null;
  touchPan = null;
  bookcaseDrag.value = null;
  suppressPanClick = false;
  if (resizing.value) {
    const state = resizing.value;
    if (state.axis === 'width') {
      const bookcase = bookcaseById(state.bookcaseId);
      if (bookcase) bookcase.width = state.original;
    } else {
      const shelf = getShelf(state.shelfId);
      if (shelf) shelf.height = state.original;
      camera.y = state.cameraY;
    }
  }
  resizing.value = null;
  bookResize.value = null;
  drag.value = null;
  setPreview(null);
  if (marquee.value) setSelection(marquee.value.previousSelection);
  marquee.value = null;
  groupDrag.value = null;
  pictureDrag.value = null;
}
const ghost = computed(() => {
  const state = drag.value;
  if (!state?.moved) return null;
  const { moving } = state;
  const turned = moving.horizontal !== state.item.horizontal;
  const width = itemWidth(moving);
  const height = itemHeight(moving);
  const offsetX = turned ? Math.min(state.offsetX, width / 2) : state.offsetX;
  const offsetY = turned ? Math.min(state.offsetY, height / 2) : state.offsetY;
  return {
    item: moving,
    style: {
      left: `${state.x - offsetX * state.scale}px`,
      top: `${state.y - offsetY * state.scale}px`,
      width: `${width}px`,
      height: `${height}px`,
      transform: `scale(${state.scale})`,
    },
  };
});
const movingBooks = computed(() => {
  if (groupDrag.value?.moved) return selectedBooks.value;
  const state = drag.value;
  if (!state?.moved) return null;
  return new Set(
    state.whole ? state.item.books.map((book) => book.id) : [state.bookId],
  );
});
const selection = computed<DockSelection | null>(() => {
  const found = activeBook.value
    ? shown.value && findBook(shown.value, activeBook.value)
    : undefined;
  if (!found || !shown.value) return null;
  const ids = selectedBooks.value;
  const placed = [...ids].map((id) => findBook(shown.value!, id));
  const sole = ids.size === 1;
  return {
    count: ids.size,
    title: sole ? bookFor(found.book.id).title : null,
    size: sole ? `${found.book.height} × ${found.book.width} mm` : null,
    gather: gatherable.value,
    allFlat: placed.every((entry) => entry?.item.horizontal),
    stacked: sole && found.item.horizontal && found.item.books.length > 1,
    canResize:
      !props.personalShelfId || [...ids].every((id) => bookFor(id).canResize),
  };
});
// The active book in viewport pixels, and the guide to the size it matches.
const sizeHandles = computed(() => {
  const id = activeBook.value;
  if (
    !editing.value ||
    !id ||
    !shown.value ||
    !selection.value?.canResize ||
    drag.value?.moved ||
    groupDrag.value?.moved ||
    marquee.value
  )
    return null;
  const frame = shelfFrame(zoom.value);
  const box = (bookId: string) => {
    for (const row of bookshelfRows(shown.value!))
      for (const item of row.shelf.items) {
        let bottom = row.floor + SHELF_FLOOR;
        for (const book of item.books) {
          const width = item.horizontal ? book.height : book.width;
          const height = item.horizontal ? book.width : book.height;
          if (book.id === bookId)
            return {
              horizontal: item.horizontal,
              left:
                frame.left +
                camera.x +
                (row.left +
                  item.x +
                  (item.horizontal ? (book.offsetX ?? 0) : 0)) *
                  scale.value,
              top: floorTop.value - (bottom + height) * scale.value,
              width: width * scale.value,
              height: height * scale.value,
            };
          if (item.horizontal) bottom += height;
        }
      }
  };
  const active = box(id);
  if (!active) return null;
  const state = bookResize.value;
  const other = state?.match && box(state.match.id);
  const left = other && Math.min(active.left, other.left);
  const top = other && Math.min(active.top, other.top);
  return {
    ...active,
    axes: (selectedBooks.value.size > 1
      ? ['height']
      : ['height', 'width']) as SizeAxis[],
    label: state && {
      text: `${state.size} mm${
        state.match ? ` · matches ${bookFor(state.match.id).title}` : ''
      }`,
      x: active.left + active.width / 2,
      y: active.top - 34,
    },
    guide: other && {
      left: `${left}px`,
      top: `${top}px`,
      width: `${Math.max(active.left + active.width, other.left + other.width) - left!}px`,
      height: `${Math.max(active.top + active.height, other.top + other.height) - top!}px`,
      side: state!.alongX ? 'right' : 'top',
    },
  };
});
function onWallPointerOver(event: PointerEvent) {
  if (!(event.target instanceof HTMLElement)) return;
  hoveredShelfId.value =
    event.target.closest<HTMLElement>('[data-shelf-canvas]')?.dataset
      .shelfCanvas ??
    event.target.closest<HTMLElement>('[data-control-shelf-id]')?.dataset
      .controlShelfId ??
    null;
}
const lastOtherBookcaseId = computed(
  () =>
    arrangement.value?.bookcases
      .filter((entry) => entry.id !== bookcaseDrag.value?.id)
      .at(-1)?.id,
);
</script>

<template>
  <div
    class="bookshelf-view"
    :data-shelf-design="userSettingsStore.activeSettings.bookshelfStyle.design"
    :style="{
      '--wall-side-padding': `${WALL_SIDE_PADDING}px`,
      '--wall-top-padding': `${WALL_TOP_PADDING}px`,
      '--floor-line-height': `${FLOOR_LINE_HEIGHT}px`,
      ...bookshelfVariables(userSettingsStore.activeSettings.bookshelfStyle),
    }"
  >
    <div class="bookshelf-toolbar">
      <div class="toolbar-left">
        <button
          v-if="canEdit"
          type="button"
          class="edit-button"
          :class="{ active: editing }"
          :aria-label="editing ? 'Done editing shelves' : 'Edit shelves'"
          :title="editing ? 'Done editing shelves' : 'Edit shelves'"
          :aria-pressed="editing"
          @click="toggleEdit"
        >
          <Icon name="lucide:pencil" aria-hidden="true" />
        </button>
        <BookshelfViewPicker
          :model-value="automaticView"
          :can-edit="canEdit"
          @update:model-value="setView"
          @use-as-custom="replaceCustom"
        />
        <BookcaseSetupPanel
          v-if="editing && arrangement"
          :model-value="setup"
          :current="shapeOf(arrangement)"
          :smallest="smallestShelf(arrangement)"
          :bookcases="arrangement.bookcases.length"
          :planned="planned?.bookcases.length ?? null"
          @update:model-value="previewSetup"
          @apply="applySetup"
          @add="addBookcase"
        />
        <button
          v-if="editing"
          type="button"
          :disabled="uploadingPicture"
          :aria-label="uploadingPicture ? 'Uploading picture' : 'Add picture'"
          :title="uploadingPicture ? 'Uploading picture' : 'Add picture'"
          @click="pictureInput?.click()"
        >
          <Icon name="lucide:image-up" aria-hidden="true" />
        </button>
        <input
          ref="pictureInput"
          type="file"
          accept="image/jpeg,image/png,image/webp,image/avif"
          hidden
          @change="addPicture"
        />
        <template v-if="editing">
          <button
            type="button"
            aria-label="Undo"
            title="Undo"
            :disabled="!past.length"
            @click="undo"
          >
            <Icon name="lucide:undo-2" aria-hidden="true" />
          </button>
          <button
            type="button"
            aria-label="Redo"
            title="Redo"
            :disabled="!future.length"
            @click="redo"
          >
            <Icon name="lucide:redo-2" aria-hidden="true" />
          </button>
        </template>
        <details class="navigation-help">
          <summary aria-label="How to navigate the bookshelf">
            <Icon name="lucide:circle-help" aria-hidden="true" />
          </summary>
          <div class="navigation-help-panel">
            <strong>Move around</strong>
            <p>
              Drag with the right mouse button or hold Space and drag. On a
              touch screen, swipe to pan. Focus the bookshelf and use the arrow
              keys to pan with a keyboard. While focused on a book, use Alt with
              an arrow key.
            </p>
            <p>Use Center bookshelf to reset the position and zoom.</p>
            <p>
              Use the wheel or pinch to zoom. Hold Shift and use the wheel to
              move vertically.
            </p>
            <template v-if="editing">
              <strong>Arrange</strong>
              <p>
                Drag across empty space to select several books. Hold Shift to
                extend the selection, or Control or Command to add one book.
              </p>
              <p>
                Pull a book down to lay it flat, or lift it to stand it up. Drag
                a book onto a sideways spine to stack it.
              </p>
              <p>
                Drag the top or side of a selected book to resize it. It snaps
                to the books beside it. Hold Control or Command to choose any
                size.
              </p>
              <p>
                Drag the top of a shelf or the side of a bookcase to resize it.
                Double-click to fit the books. Drag a bookcase by its top handle
                to change its order.
              </p>
            </template>
          </div>
        </details>
        <button
          v-if="camera.x || camera.y || zoom !== 1"
          type="button"
          class="center-button"
          aria-label="Center bookshelf"
          title="Center bookshelf"
          @click="centerBookshelf"
        >
          <Icon name="lucide:locate-fixed" aria-hidden="true" />
        </button>
      </div>
      <div
        class="zoom-controls"
        role="group"
        aria-label="Bookshelf zoom"
        title="Wheel or pinch to zoom · Shift + wheel to pan vertically"
      >
        <button
          type="button"
          aria-label="Zoom out"
          :disabled="zoom <= MIN_ZOOM"
          @click="zoom = Math.max(MIN_ZOOM, +(zoom - 0.1).toFixed(1))"
        >
          <Icon name="lucide:minus" aria-hidden="true" />
        </button>
        <button type="button" aria-label="Reset zoom" @click="zoom = 1">
          {{ Math.round(zoom * 100) }}%
        </button>
        <button
          type="button"
          aria-label="Zoom in"
          :disabled="zoom >= MAX_ZOOM"
          @click="zoom = Math.min(MAX_ZOOM, +(zoom + 0.1).toFixed(1))"
        >
          <Icon name="lucide:plus" aria-hidden="true" />
        </button>
        <button
          type="button"
          aria-label="Fit to window"
          title="Fit to window"
          @click="fitBookshelf"
        >
          <Icon name="lucide:maximize" aria-hidden="true" />
        </button>
      </div>
      <div class="toolbar-right" :class="{ problem: conflict || saveError }">
        <span
          class="save-status"
          :class="{ problem: conflict || saveError, pending: saving || dirty }"
          role="status"
          >{{ status }}</span
        >
        <button v-if="saveError" type="button" @click="retrySave">
          Retry save
        </button>
        <button v-if="conflict" type="button" @click="reloadNewer">
          Load newer arrangement
        </button>
      </div>
    </div>
    <BookshelfTruncatedNotice
      v-if="truncatedTotal !== null && !loading && !loadError"
      :shown="catalog.length"
      :total="truncatedTotal"
      @show-all="showAllBooks"
    />
    <div class="notices">
      <p v-if="notice" class="notice" role="status">
        {{ notice }} <button type="button" @click="stopNotice">Dismiss</button>
      </p>
      <p v-if="adjustments.length && !automatic" class="notice">
        Some page counts changed, but their books no longer fit at the updated
        thickness. Adjust the highlighted books manually.
      </p>
    </div>
    <p v-if="loading">Loading your bookshelf…</p>
    <div v-else-if="loadError" role="alert">
      {{ loadError }} <button type="button" @click="load">Try again</button>
    </div>
    <div
      ref="wall"
      class="wall-viewport"
      :class="{ 'pan-ready': spaceHeld, panning: pan }"
      tabindex="0"
      :inert="!!setup"
      aria-label="Bookshelf. Swipe, use arrow keys, or hold Space and drag to pan. Use Alt and an arrow key while focused on a book."
      @keydown="onWallKeydown"
      @pointerdown.capture="startPan"
      @pointerenter="pointerOverWall = true"
      @pointerover="onWallPointerOver"
      @pointerleave="
        pointerOverWall = false;
        hoveredShelfId = null;
      "
      @click.capture="preventPanClick"
      @contextmenu.prevent
      @focusin="onWallFocus"
      @focusout="
        focusedCaseId = null;
        focusedShelfId = null;
      "
    >
      <div
        v-if="marquee?.moved"
        class="selection-rectangle"
        :style="{
          left: `${Math.min(marquee.startX, marquee.x) - (wall?.getBoundingClientRect().left ?? 0)}px`,
          top: `${Math.min(marquee.startY, marquee.y) - (wall?.getBoundingClientRect().top ?? 0)}px`,
          width: `${Math.abs(marquee.x - marquee.startX)}px`,
          height: `${Math.abs(marquee.y - marquee.startY)}px`,
        }"
      />
      <div
        v-if="arrangement && !loading"
        class="floor-line"
        :style="{ top: `${floorTop}px` }"
      />
      <div
        v-if="arrangement && !loading"
        class="wall"
        :style="{
          transform: `translate(${camera.x}px, ${camera.y}px)`,
          gap: `${SHELF_CASE_GAP * scale}px`,
        }"
      >
        <BookshelfBookcase
          v-for="(bookcase, caseIndex) in shown?.bookcases ?? []"
          :key="bookcase.id"
          :bookcase="bookcase"
          :case-index="caseIndex"
          :bookcase-count="shown?.bookcases.length ?? 0"
          :case-left="casePositions[caseIndex]!"
          :controls-layer="controlsLayer"
          :scale="scale"
          :editing="editing"
          :selected-books="selectedBooks"
          :adjustments="adjustments"
          :matches="matches"
          :books-by-id="byId"
          :render-books="visibleCaseIds.has(bookcase.id)"
          :floor-top="floorTop"
          :viewport-height="viewportHeight"
          :focused-shelf-id="focusedShelfId"
          :hovered-shelf-id="gestureActive() ? null : hoveredShelfId"
          :moving-books="movingBooks"
          :displaced="displaced"
          :labels="automatic?.labels ?? null"
          :resize-shelf-id="
            resizing?.axis === 'height' ? resizing.shelfId : null
          "
          :resize-case-id="
            resizing?.axis === 'width' ? resizing.bookcaseId : null
          "
          :dragging="bookcaseDrag?.id === bookcase.id && bookcaseDrag.moved"
          :drop-before="
            !!bookcaseDrag?.moved && bookcaseDrag.beforeId === bookcase.id
          "
          :drop-after="
            !!bookcaseDrag?.moved &&
            bookcaseDrag.beforeId === null &&
            lastOtherBookcaseId === bookcase.id
          "
          :case-offset="
            bookcaseDrag?.id === bookcase.id && bookcaseDrag.moved
              ? bookcaseDrag.x -
                bookcaseDrag.startX -
                bookcaseDrag.cameraX +
                bookcaseDrag.startCameraX
              : undefined
          "
          @move-case="startBookcaseDrag"
          @reorder-case="moveBookcaseBy"
          @move-book="startBook"
          @select-book="onBookClick"
          @resize-shelf="startResize"
          @resize-case="startBookcaseResize"
          @adjust-shelf="adjustShelfHeight"
          @adjust-case="adjustBookcaseWidth"
          @fit-shelf="fitShelf"
          @fit-case="fitBookcase"
          @add-shelf="addShelf"
          @remove-shelf="removeShelf"
          @remove-case="removeBookcase"
        />
      </div>
      <template v-if="arrangement && !loading">
        <div
          v-for="picture in automatic ? [] : (arrangement.pictures ?? [])"
          :key="picture.id"
          class="shelf-picture"
          :class="{ editable: editing, active: selectedPicture === picture.id }"
          :style="{
            left: `${shelfFrame(zoom).left + camera.x + (pictureDrag?.id === picture.id ? pictureDrag.previewX : picture.x) * scale}px`,
            top: `${floorTop - (pictureDrag?.id === picture.id ? pictureDrag.previewY : picture.y) * scale}px`,
            width: `${picture.width * scale}px`,
            height: `${picture.height * scale}px`,
            transform: `translate(-50%, -50%) rotate(${picture.rotation}deg)`,
          }"
          @pointerdown.stop="startPicture($event, picture)"
        >
          <img
            :src="`${picturePath}?asset=${encodeURIComponent(picture.assetId)}`"
            alt="Bookshelf decoration"
            draggable="false"
          />
        </div>
      </template>
      <div ref="controlsLayer" class="controls-layer" />
      <template v-if="sizeHandles">
        <div
          v-if="sizeHandles.guide"
          class="size-guide"
          :class="sizeHandles.guide.side"
          :style="sizeHandles.guide"
        />
        <button
          v-for="axis in sizeHandles.axes"
          :key="axis"
          type="button"
          class="size-handle"
          :class="
            (axis === 'height') === sizeHandles.horizontal ? 'side' : 'top'
          "
          :style="{
            left: `${sizeHandles.left}px`,
            top: `${sizeHandles.top}px`,
            '--book-width': `${sizeHandles.width}px`,
            '--book-height': `${sizeHandles.height}px`,
          }"
          :aria-label="`Change ${axis === 'height' ? 'height' : 'thickness'}; drag or use the arrow keys`"
          :title="`Drag to change the ${axis === 'height' ? 'height' : 'thickness'}. Hold Control or Command to ignore the books beside it.`"
          @pointerdown.stop="startBookResize($event, axis)"
          @keydown="nudgeSize($event, axis)"
        />
        <output
          v-if="sizeHandles.label"
          class="size-label"
          :style="{
            left: `${sizeHandles.label.x}px`,
            top: `${sizeHandles.label.y}px`,
          }"
          >{{ sizeHandles.label.text }}</output
        >
      </template>
    </div>
    <BookshelfDock
      v-if="editing"
      :selection="selection"
      :adding="adding"
      @gather="gather"
      @order="orderSelection"
      @lay-flat="setFlat(true)"
      @stand-up="setFlat(false)"
      @shift="shiftBook"
      @select-shelf="selectShelf"
      @toggle-adding="adding = !adding"
      @clear="clearSelection"
    />
    <aside
      v-if="editing && currentPicture"
      class="shelf-panel"
      aria-label="Picture options"
    >
      <div class="panel-heading">
        <strong>Picture</strong
        ><button
          type="button"
          aria-label="Close picture options"
          @click="selectedPicture = null"
        >
          <Icon name="lucide:x" aria-hidden="true" />
        </button>
      </div>
      <label
        >Size · {{ currentPicture.width
        }}<input
          type="range"
          min="10"
          max="1000"
          :value="currentPicture.width"
          @input="changePicture('width', $event)"
          @change="changePicture('width', $event, true)"
      /></label>
      <label
        >Rotation · {{ currentPicture.rotation }}°<input
          type="range"
          min="-180"
          max="180"
          :value="currentPicture.rotation"
          @input="changePicture('rotation', $event)"
          @change="changePicture('rotation', $event, true)"
      /></label>
      <button type="button" @click="removePicture">Remove picture</button>
    </aside>
    <Teleport to="body"
      ><div
        v-if="groupDrag?.moved"
        class="group-ghost"
        :style="{
          left: `${groupDrag.x}px`,
          top: `${groupDrag.y}px`,
          transform: `scale(${groupDrag.scale})`,
        }"
        aria-hidden="true"
      >
        <span
          v-for="piece in groupDrag.books"
          :key="piece.book.id"
          class="ghost-book"
          :data-ghost-book-id="piece.book.id"
          :style="{
            left: `${piece.left}px`,
            top: `${piece.top}px`,
            width: `${piece.width}px`,
            height: `${piece.height}px`,
          }"
          ><BookshelfSpine
            :placement="piece.book"
            :book="bookFor(piece.book.id)"
            :horizontal="piece.horizontal"
        /></span>
      </div>
      <div
        v-if="ghost"
        class="shelf-ghost"
        :class="{ invalid: !preview }"
        :style="ghost.style"
      >
        <span
          v-for="(book, index) in ghost.item.books"
          :key="book.id"
          class="ghost-book"
          :style="placementStyle(book, ghost.item, index)"
          ><BookshelfSpine
            :placement="book"
            :book="bookFor(book.id)"
            :horizontal="ghost.item.horizontal"
        /></span></div
    ></Teleport>
  </div>
</template>

<style scoped>
.bookshelf-view {
  flex: 1;
  min-width: 0;
  min-height: 0;
  display: flex;
  flex-direction: column;
  position: relative;
  gap: 10px;
}
.bookshelf-toolbar {
  display: grid;
  grid-template-columns: minmax(0, 1fr) auto minmax(0, 1fr);
  align-items: center;
  gap: 4px;
  min-height: 36px;
  padding: 2px 8px;
  border-bottom: 1px solid var(--contrast-border-color);
}
.toolbar-left,
.toolbar-right {
  display: flex;
  align-items: center;
  gap: 4px;
  min-width: 0;
}
.toolbar-right {
  justify-content: flex-end;
}
.bookshelf-toolbar button,
.shelf-panel button,
.navigation-help summary {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  gap: 6px;
  min-height: 34px;
  border: 1px solid
    color-mix(in srgb, var(--contrast-border-color) 60%, transparent);
  border-radius: 8px;
  padding: 6px 11px;
  background: var(--bg-color);
  color: var(--contrast-text-color);
  font-size: 13px;
  font-weight: 550;
  cursor: pointer;
  transition:
    background-color 140ms,
    border-color 140ms;
}
.bookshelf-toolbar button:not(:disabled):hover,
.shelf-panel button:hover,
.navigation-help summary:hover {
  background: color-mix(in srgb, var(--main-color) 10%, var(--bg-color));
  border-color: var(--contrast-main-color);
}
.bookshelf-toolbar :is(button, summary):focus-visible,
.shelf-panel :is(button, input):focus-visible {
  outline: 2px solid var(--contrast-main-color);
  outline-offset: 2px;
}
.bookshelf-toolbar button:disabled {
  opacity: 0.4;
  cursor: default;
}
.bookshelf-toolbar .edit-button,
.bookshelf-toolbar .center-button,
.bookshelf-toolbar .zoom-controls button,
.bookshelf-toolbar .navigation-help summary {
  min-width: 30px;
  min-height: 30px;
  padding: 4px 7px;
  border: 0;
  border-radius: 4px;
  background: transparent;
  color: var(--contrast-main-color);
}
.bookshelf-toolbar .edit-button.active,
.bookshelf-toolbar .edit-button:hover,
.bookshelf-toolbar .center-button:hover,
.bookshelf-toolbar .zoom-controls button:hover:not(:disabled),
.bookshelf-toolbar .navigation-help summary:hover {
  background: color-mix(in srgb, var(--sub-color) 25%, transparent);
}
.zoom-controls {
  display: flex;
  align-items: center;
}
.zoom-controls button {
  font-variant-numeric: tabular-nums;
}
.zoom-controls button:nth-child(2) {
  min-width: 50px;
  font-size: 12px;
  font-weight: 400;
}
.save-status {
  color: var(--contrast-text-color);
  font-size: 12px;
  display: inline-flex;
  align-items: center;
  gap: 6px;
}
.toolbar-right button {
  min-height: 28px;
  padding: 4px 7px;
  font-size: 12px;
}
.save-status::before {
  content: '';
  width: 6px;
  height: 6px;
  flex: 0 0 auto;
  border-radius: 50%;
  background: var(--contrast-main-color);
}
.save-status.pending::before {
  opacity: 0.5;
}
.save-status.problem::before {
  background: var(--contrast-error-color);
}
.navigation-help {
  position: relative;
}
.navigation-help summary {
  list-style: none;
  cursor: pointer;
}
.navigation-help summary::-webkit-details-marker {
  display: none;
}
.navigation-help-panel {
  position: absolute;
  top: calc(100% + 5px);
  left: 0;
  z-index: 20;
  width: min(275px, calc(100vw - 32px));
  padding: 12px;
  border: 1px solid var(--contrast-border-color);
  border-radius: 8px;
  background: var(--bg-color);
  color: var(--contrast-text-color);
  box-shadow: 0 8px 24px #0002;
  font-size: 12px;
}
.navigation-help-panel p {
  margin-top: 7px;
}
.notice {
  color: var(--contrast-main-color);
  font-size: 13px;
  padding: 9px 12px;
  border-radius: 8px;
  background: color-mix(in srgb, var(--main-color) 9%, var(--bg-color));
}
.notice {
  display: flex;
  align-items: center;
  gap: 10px;
  border: 1px solid var(--contrast-border-color);
  box-shadow: 0 4px 14px #0002;
}
.notice button {
  text-decoration: underline;
}
.wall-viewport {
  position: relative;
  display: flex;
  align-items: safe center;
  flex: 1;
  min-width: 0;
  min-height: 0;
  overflow: hidden;
  overflow: clip;
  touch-action: none;
}
.wall-viewport:focus {
  outline: none;
}
.controls-layer {
  position: absolute;
  inset: 0;
  z-index: 6;
  pointer-events: none;
}
.selection-rectangle {
  position: absolute;
  z-index: 15;
  pointer-events: none;
  border: 1px solid #dfad56;
  background: #dfad5633;
}
.group-ghost,
.shelf-ghost {
  position: fixed;
  z-index: 9999;
  pointer-events: none;
  transform-origin: top left;
  filter: drop-shadow(0 5px 7px #0005);
}
.shelf-picture {
  position: absolute;
  z-index: 4;
  pointer-events: none;
}
.shelf-picture.editable {
  pointer-events: auto;
  cursor: grab;
  touch-action: none;
}
.shelf-picture.active {
  outline: 2px solid #e5ba72;
  outline-offset: 2px;
}
.shelf-picture img {
  width: 100%;
  height: 100%;
  display: block;
  object-fit: fill;
  pointer-events: none;
}
.wall-viewport.pan-ready,
.wall-viewport.pan-ready :deep(*) {
  cursor: grab;
}
.wall-viewport.panning,
.wall-viewport.panning :deep(*) {
  cursor: grabbing !important;
  user-select: none;
}
.wall {
  will-change: transform;
  position: relative;
  display: flex;
  flex: 0 0 auto;
  flex-wrap: nowrap;
  align-items: flex-end;
  justify-content: center;
  box-sizing: border-box;
  width: max-content;
  min-width: 100%;
  padding: var(--wall-top-padding) var(--wall-side-padding)
    var(--floor-line-height);
}
.floor-line {
  position: absolute;
  left: 0;
  right: 0;
  height: var(--floor-line-height);
  background: var(--main-color);
  pointer-events: none;
}
.shelf-panel {
  position: absolute;
  z-index: 10;
  top: 55px;
  right: 12px;
  width: 250px;
  max-height: 65%;
  overflow: auto;
  padding: 16px;
  border: 1px solid var(--contrast-border-color);
  border-radius: 12px;
  background: var(--bg-color);
  color: var(--contrast-main-color);
  box-shadow: 0 5px 25px #0003;
}
.panel-heading {
  display: flex;
  justify-content: space-between;
  gap: 10px;
  align-items: center;
}
.panel-heading button {
  min-height: 30px;
  padding: 6px;
}
.shelf-panel label {
  display: block;
  margin: 12px 0;
  font-size: 12px;
}
.shelf-panel p {
  margin-top: 8px;
  color: var(--contrast-text-color);
  font-size: 12px;
}
.shelf-panel input[type='range'] {
  display: block;
  width: 100%;
  height: 24px;
  margin-top: 7px;
  appearance: none;
  background: transparent;
  cursor: pointer;
}
.shelf-panel input[type='range']::-webkit-slider-runnable-track {
  height: 5px;
  border-radius: 999px;
  background: color-mix(in srgb, var(--contrast-main-color) 28%, transparent);
}
.shelf-panel input[type='range']::-webkit-slider-thumb {
  appearance: none;
  width: 18px;
  height: 18px;
  margin-top: -6.5px;
  border: 2px solid var(--bg-color);
  border-radius: 50%;
  background: var(--contrast-main-color);
  box-shadow: 0 1px 5px #0005;
}
.shelf-panel input[type='range']::-moz-range-track {
  height: 5px;
  border-radius: 999px;
  background: color-mix(in srgb, var(--contrast-main-color) 28%, transparent);
}
.shelf-panel input[type='range']::-moz-range-thumb {
  width: 15px;
  height: 15px;
  border: 2px solid var(--bg-color);
  border-radius: 50%;
  background: var(--contrast-main-color);
  box-shadow: 0 1px 5px #0005;
}
.shelf-panel input[type='range']:focus-visible {
  outline: 2px solid var(--contrast-main-color);
  outline-offset: 3px;
  border-radius: 8px;
}
.notices {
  position: absolute;
  z-index: 12;
  bottom: 64px;
  left: 50%;
  display: grid;
  gap: 6px;
  width: max-content;
  max-width: calc(100% - 24px);
  transform: translateX(-50%);
  pointer-events: none;
}
.notices button {
  pointer-events: auto;
}
.size-handle {
  position: absolute;
  z-index: 8;
  padding: 0;
  border: 0;
  background: transparent;
  touch-action: none;
}
.size-handle.top {
  width: max(24px, var(--book-width));
  height: 20px;
  transform: translate(
    calc((var(--book-width) - max(24px, var(--book-width))) / 2),
    -12px
  );
  cursor: ns-resize;
}
.size-handle.side {
  width: 18px;
  height: max(24px, var(--book-height));
  transform: translate(
    calc(var(--book-width) - 7px),
    calc((var(--book-height) - max(24px, var(--book-height))) / 2)
  );
  cursor: ew-resize;
}
.size-handle::after {
  content: '';
  position: absolute;
  inset: 0;
  width: 22px;
  height: 8px;
  margin: auto;
  border: 2px solid #e5ba72;
  border-radius: 99px;
  background: var(--bg-color);
}
.size-handle.side::after {
  width: 8px;
  height: 22px;
}
.size-handle:focus-visible {
  outline: none;
}
.size-handle:focus-visible::after {
  outline: 2px solid var(--contrast-main-color);
  outline-offset: 2px;
}
.size-guide {
  position: absolute;
  z-index: 7;
  pointer-events: none;
}
.size-guide.top {
  border-top: 2px dashed #e5ba72;
}
.size-guide.right {
  border-right: 2px dashed #e5ba72;
}
.size-label {
  position: absolute;
  z-index: 9;
  padding: 4px 8px;
  border-radius: 5px;
  background: var(--contrast-main-color);
  color: var(--bg-color);
  font-size: 11px;
  font-variant-numeric: tabular-nums;
  white-space: nowrap;
  pointer-events: none;
  transform: translateX(-50%);
}
.shelf-ghost.invalid {
  filter: grayscale(0.6) drop-shadow(0 0 4px #b23535);
  opacity: 0.7;
}
.ghost-book {
  position: absolute;
  left: 0;
}
@media (max-width: 600px) {
  .bookshelf-toolbar .toolbar-left {
    grid-column: 1 / -1;
  }
  .shelf-panel {
    position: fixed;
    top: auto;
    bottom: 14px;
    right: 14px;
    left: 14px;
    width: auto;
    max-height: 38vh;
  }
  .toolbar-right.problem {
    grid-column: 1 / -1;
    justify-content: flex-end;
    flex-wrap: wrap;
  }
}
</style>
