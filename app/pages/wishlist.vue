<script setup lang="ts">
import { computed, onMounted, reactive, ref, watch } from 'vue';
import AppHeader from '~/components/AppHeader.vue';
import AppViewBar from '~/components/AppViewBar.vue';
import AddBookRow from '~/components/Books/AddBooks/AddBookRow.vue';
import WishlistRow from '~/components/Books/WishlistRow.vue';
import { useAuth } from '~/composables/useAuth';
import { useHead } from '~/composables/useHead';
import { useRowDrag } from '~/composables/useRowDrag';
import { useAddBooksStore } from '~/stores/addBooks';
import { useUiStore } from '~/stores/ui';
import { useWishlistStore } from '~/stores/wishlist';
import type { Wish, WishChange } from '~/types/wishlist';
import type { AddBookRow as Row } from '~/utils/addBookRows';
import { extractFetchErrorMessage } from '~/utils/responseError';

useHead({ title: 'Wishlist' });

type Filter = 'all' | 'print' | 'ebook';
const FILTERS: { value: Filter; label: string }[] = [
  { value: 'all', label: 'All' },
  { value: 'print', label: 'Print' },
  { value: 'ebook', label: 'Ebook' },
];
type Entry = { wish: Wish; row: Row | null };

const store = useWishlistStore();
const addBooks = useAddBooksStore();
const uiStore = useUiStore();
const { canEditCatalog } = useAuth();

const scroller = ref<HTMLElement | null>(null);
const filter = ref<Filter>('all');
const loading = ref(true);
const loadFailed = ref(false);
const busy = ref(false);
const error = ref('');
const announcement = ref('');
const removed = ref<Wish | null>(null);
/** Wishes being added to the library here. They stay in place, with Undo. */
const got = ref<Array<{ wish: Wish; row: Row }>>([]);

const entries = computed<Entry[]>(() => {
  const kept = store.wishes
    .filter((wish) => !got.value.some((entry) => entry.wish.id === wish.id))
    .map((wish) => ({ wish, row: null }));
  return [...kept, ...got.value]
    .filter(
      ({ wish }) =>
        [wish.form, 'all'].includes(filter.value) || wish.form === 'any',
    )
    .sort((a, b) => a.wish.rank - b.wish.rank);
});
/** The rows that can move, in the order shown. */
const movable = computed(() =>
  entries.value.filter(({ row }) => !row).map(({ wish }) => wish),
);

async function load() {
  loadFailed.value = false;
  try {
    await store.load();
  } catch {
    loadFailed.value = true;
  } finally {
    loading.value = false;
  }
}
onMounted(load);
watch(() => store.revision, load);

/** Runs one change, and keeps the list as it was when it fails. */
async function run(change: () => Promise<unknown>) {
  if (busy.value) return;
  busy.value = true;
  error.value = '';
  try {
    await change();
  } catch (failure) {
    error.value =
      extractFetchErrorMessage(failure) ?? 'Could not save the change.';
  } finally {
    busy.value = false;
  }
}

function update(wish: Wish, change: WishChange) {
  return run(() => store.update(wish.id, change));
}

function moveTo(id: string, targetId: string) {
  const wish = store.wishes.find((item) => item.id === id);
  const target = store.wishes.find((item) => item.id === targetId);
  if (!wish || !target || wish === target) return;
  void run(async () => {
    const { rank } = await store.update(id, { rank: target.rank });
    announcement.value = `${wish.title} moved to position ${rank}.`;
  });
}

function step(wish: Wish, by: -1 | 1) {
  const target = movable.value[movable.value.indexOf(wish) + by];
  if (target) moveTo(wish.id, target.id);
}

const { drag, start, move, end, cancel } = useRowDrag(scroller, moveTo);

function remove(wish: Wish) {
  return run(async () => {
    await store.remove(wish.id);
    removed.value = wish;
  });
}

function putBack() {
  const wish = removed.value;
  if (!wish) return;
  return run(async () => {
    await store.restore(wish);
    removed.value = null;
  });
}

/** Adds a print copy to the library, which takes the book off the wishlist. */
function gotIt(wish: Wish) {
  const row = reactive<Row>({
    id: wish.id,
    title: wish.title,
    status: 'checked',
    physical: true,
    checking: true,
    isbn: wish.isbn ?? undefined,
    wish,
    check: {
      outcome: wish.owned ? 'owned' : 'new',
      isbn: wish.isbn ?? '',
      owned: wish.owned ?? undefined,
    },
    record:
      wish.item && wish.provider
        ? { provider: wish.provider, item: wish.item }
        : undefined,
  });
  got.value.push({ wish, row });
  removed.value = null;
  void addBooks.buy(row);
}

function drop(row: Row) {
  got.value = got.value.filter((entry) => entry.row.id !== row.id);
}

async function undo(row: Row) {
  if (!(await addBooks.undo(row))) return;
  if (row.note) error.value = row.note;
  drop(row);
}

function scan() {
  addBooks.checking = true;
  uiStore.openScanner();
}
</script>

<template>
  <div class="flex flex-col w-full h-full overflow-hidden">
    <AppHeader class="w-full" />
    <AppViewBar />
    <main
      ref="scroller"
      class="w-full flex-1 min-h-0 p-4 overflow-auto"
      :aria-busy="busy || loading"
    >
      <div class="max-w-3xl mx-auto">
        <div class="flex items-center justify-between gap-3">
          <h1
            class="text-2xl sm:text-3xl font-serif text-(--contrast-main-color)"
          >
            Wishlist
          </h1>
          <button
            type="button"
            class="ui-btn ui-btn--secondary max-sm:min-h-11"
            @click="scan"
          >
            <Icon name="lucide:scan-barcode" />
            Scan
          </button>
        </div>
        <p class="mt-1 text-sm text-(--ui-muted)">Only you can see this.</p>

        <div
          v-if="store.wishes.length || got.length"
          class="grid grid-cols-3 gap-1 p-1 mt-4 max-w-120 rounded-lg bg-(--ui-well)"
          role="group"
          aria-label="Show"
        >
          <button
            v-for="option in FILTERS"
            :key="option.value"
            type="button"
            class="min-h-10 rounded-md text-sm cursor-pointer transition-colors"
            :class="
              filter === option.value
                ? 'bg-(--ui-main) text-(--ui-on-main) font-semibold'
                : 'hover:bg-(--main-color)/10'
            "
            :aria-pressed="filter === option.value"
            @click="filter = option.value"
          >
            {{ option.label }}
          </button>
        </div>

        <p v-if="error" role="alert" class="mt-3 text-(--ui-error-ink)">
          {{ error }}
        </p>
        <div
          v-if="removed"
          role="status"
          class="flex items-center gap-2 mt-3 pl-3 rounded-lg bg-(--ui-well) text-sm"
        >
          <span class="flex-1 min-w-0 truncate"
            >Removed {{ removed.title }}</span
          >
          <button
            type="button"
            class="ui-btn ui-btn--quiet min-h-11"
            :disabled="busy"
            @click="putBack"
          >
            <Icon name="lucide:undo-2" />
            Undo
          </button>
        </div>

        <p v-if="loading" role="status" class="mt-6">Loading your wishlist…</p>
        <div v-else-if="loadFailed" role="alert" class="mt-6">
          <p class="text-(--ui-error-ink)">Could not load your wishlist.</p>
          <button
            type="button"
            class="ui-btn ui-btn--secondary mt-3 max-sm:min-h-11"
            @click="load"
          >
            Try again
          </button>
        </div>
        <div
          v-else-if="!store.wishes.length && !got.length"
          class="mt-10 mx-auto max-w-80 text-center text-(--ui-muted)"
        >
          <p>Your wishlist is empty.</p>
          <p class="mt-2">
            Scan a book in a shop to see if you have it, then select
            <strong>Want it</strong>.
          </p>
        </div>
        <p
          v-else-if="!entries.length"
          class="mt-10 text-center text-(--ui-muted)"
        >
          {{
            filter === 'ebook'
              ? 'No ebooks on your wishlist.'
              : 'No print books on your wishlist.'
          }}
        </p>

        <ol
          v-if="!loading && entries.length"
          class="m-0 mt-2 p-0 list-none"
          aria-label="Your wishlist"
        >
          <template v-for="{ wish, row } in entries" :key="wish.id">
            <AddBookRow
              v-if="row"
              :row="row"
              :reviewing="row.status === 'review'"
              @undo="undo(row)"
              @remove="drop(row)"
              @review="drop(row)"
            />
            <li
              v-else
              :data-row-id="wish.id"
              class="flex items-start gap-1 sm:gap-2 py-3 border-b border-(--ui-rule) last:border-b-0"
              :class="{
                'outline-2 outline-(--ui-main) rounded-sm':
                  drag?.targetId === wish.id && drag.id !== wish.id,
                'opacity-50': drag?.id === wish.id,
              }"
            >
              <button
                type="button"
                class="touch-none -ml-2 grid place-items-center w-9 h-16.5 shrink-0 text-(--ui-muted) cursor-grab active:cursor-grabbing"
                :disabled="busy"
                :aria-label="`Reorder ${wish.title}, position ${wish.rank}`"
                @pointerdown="start($event, wish.id)"
                @pointermove="move"
                @pointerup="end"
                @pointercancel="cancel"
                @keydown.up.prevent="step(wish, -1)"
                @keydown.down.prevent="step(wish, 1)"
              >
                <Icon name="lucide:grip-vertical" />
              </button>
              <WishlistRow
                :wish="wish"
                :can-edit="canEditCatalog"
                :busy="busy"
                :first="wish === movable[0]"
                :last="wish === movable.at(-1)"
                @change="update(wish, $event)"
                @step="step(wish, $event)"
                @got="gotIt(wish)"
                @upload="uiStore.setAddBookModalVisible(true)"
                @remove="remove(wish)"
              />
            </li>
          </template>
        </ol>
        <p role="status" aria-live="polite" class="sr-only">
          {{ announcement }}
        </p>
      </div>
    </main>
  </div>
</template>
