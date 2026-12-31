<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, shallowRef } from 'vue';
import { RouterLink } from 'vue-router';
import AppHeader from '~/components/AppHeader.vue';
import BookThumbnail from '~/components/BookThumbnail.vue';
import BookDetailsRow from '~/components/Books/BookDetailsRow.vue';
import BooksListHeader from '~/components/Books/BooksListHeader.vue';
import BooksListRow from '~/components/Books/BooksListRow.vue';
import BooksViewToggle from '~/components/Books/BooksViewToggle.vue';
import TbrPile from '~/components/Books/TbrPile.vue';
import TbrRankControls from '~/components/Books/TbrRankControls.vue';
import TbrRankDialog from '~/components/Books/TbrRankDialog.vue';
import BooksTbrRationaleEditor from '~/components/Books/TbrRationaleEditor.vue';
import ViewSelectorDropdown from '~/components/ViewSelectorDropdown.vue';
import { useBookGridLayout } from '~/composables/useBookGridLayout';
import { useHead } from '~/composables/useHead';
import { useTbrQueue } from '~/composables/useTbrQueue';
import { useUiStore } from '~/stores/ui';
import { useUserSettingsStore } from '~/stores/userSettings';
import { bookListMinWidth } from '~/utils/bookListLayout';
import type { BookStatusChange } from '~/utils/bookReadingStatus';
useHead({ title: 'To be read' });

const uiStore = useUiStore();
const userSettings = useUserSettingsStore();
const {
  books,
  loading,
  busy,
  error,
  announcement,
  load,
  move,
  removed,
  rationaleSaved,
} = useTbrQueue();
const { gridStyle } = useBookGridLayout();

const locked = computed(() => busy.value || !!error.value);
const editingRankId = ref<string | null>(null);
const editingRank = computed(() =>
  books.value.find((book) => book.id === editingRankId.value),
);

function onStatusChange(change: BookStatusChange) {
  if (change.status !== 'to_be_read') void removed(change.bookId);
}

const LIST_RANK_WIDTH = 96;
const LIST_RATIONALE_WIDTH = 300;
const listSettings = computed(() => userSettings.activeSettings.bookList);
const listMinWidth = computed(() =>
  bookListMinWidth(listSettings.value.fields, listSettings.value.rowHeightPx, [
    LIST_RANK_WIDTH,
    ...(uiStore.tbrRationaleVisible ? [LIST_RATIONALE_WIDTH] : []),
  ]),
);
const rationaleColumn = {
  flex: `2 0 ${LIST_RATIONALE_WIDTH}px`,
  width: `${LIST_RATIONALE_WIDTH}px`,
  minWidth: '0',
};

const scroller = ref<HTMLElement | null>(null);
type Drag = {
  bookId: string;
  targetId: string;
  pointerId: number;
  x: number;
  y: number;
  handle: HTMLElement;
};
const drag = shallowRef<Drag | null>(null);
let frame = 0;

function cancelDrag() {
  const previous = drag.value;
  drag.value = null;
  cancelAnimationFrame(frame);
  if (previous?.handle.hasPointerCapture(previous.pointerId))
    previous.handle.releasePointerCapture(previous.pointerId);
}

function updateTarget() {
  const current = drag.value;
  if (!current) return;
  const row = document
    .elementFromPoint(current.x, current.y)
    ?.closest<HTMLElement>('[data-tbr-book]');
  const targetId = row?.dataset.tbrBook;
  if (
    targetId &&
    books.value.some((book) => book.id === targetId) &&
    targetId !== current.targetId
  )
    drag.value = { ...current, targetId };
}

function scrollDrag() {
  const current = drag.value;
  if (!current || !scroller.value) return;
  const bounds = scroller.value.getBoundingClientRect();
  const edge = 48;
  if (current.y < bounds.top + edge)
    scroller.value.scrollTop -= Math.min(
      16,
      (bounds.top + edge - current.y) / 3,
    );
  else if (current.y > bounds.bottom - edge)
    scroller.value.scrollTop += Math.min(
      16,
      (current.y - bounds.bottom + edge) / 3,
    );
  updateTarget();
  frame = requestAnimationFrame(scrollDrag);
}

function startDrag(event: PointerEvent, bookId: string) {
  if (
    busy.value ||
    !event.isPrimary ||
    event.button !== 0 ||
    !(event.currentTarget instanceof HTMLElement)
  )
    return;
  cancelDrag();
  event.preventDefault();
  const handle = event.currentTarget;
  handle.setPointerCapture(event.pointerId);
  drag.value = {
    bookId,
    targetId: bookId,
    pointerId: event.pointerId,
    x: event.clientX,
    y: event.clientY,
    handle,
  };
  frame = requestAnimationFrame(scrollDrag);
}

function pointerMove(event: PointerEvent) {
  if (!drag.value || drag.value.pointerId !== event.pointerId) return;
  drag.value = { ...drag.value, x: event.clientX, y: event.clientY };
  updateTarget();
}

function drop(event: PointerEvent) {
  const current = drag.value;
  if (!current || current.pointerId !== event.pointerId) return;
  const rank =
    books.value.findIndex((book) => book.id === current.targetId) + 1;
  cancelDrag();
  void move(current.bookId, rank);
}

function dragHandlers(bookId: string) {
  return {
    pointerdown: (event: PointerEvent) => startDrag(event, bookId),
    pointermove: pointerMove,
    pointerup: drop,
    pointercancel: cancelDrag,
    lostpointercapture: cancelDrag,
  };
}

function dropTargetClass(bookId: string) {
  return drag.value?.targetId === bookId && drag.value.bookId !== bookId
    ? 'outline-2 outline-(--contrast-main-border-color) rounded-sm'
    : '';
}

onMounted(load);
onBeforeUnmount(cancelDrag);
</script>

<template>
  <div class="flex flex-col w-full h-full overflow-hidden">
    <AppHeader class="w-full" />
    <div class="px-2 shrink-0 border-b border-(--contrast-border-color)">
      <div class="flex items-center justify-between gap-2">
        <ViewSelectorDropdown />
        <BooksViewToggle
          class="ml-auto"
          :views="['details', 'grid', 'list', 'pile']"
          :mode="uiStore.tbrViewMode"
          @select="uiStore.tbrViewMode = $event"
        >
          <template #settings>
            <label class="flex items-center gap-2 pb-3 text-sm cursor-pointer">
              <input
                v-model="uiStore.tbrRationaleVisible"
                type="checkbox"
                class="accent-(--main-color)"
              />
              Show rationale
            </label>
          </template>
        </BooksViewToggle>
      </div>
    </div>
    <main
      ref="scroller"
      class="w-full flex-1 min-h-0 p-4 overflow-auto"
      :aria-busy="busy || loading"
    >
      <div class="mb-6">
        <h1
          class="text-2xl sm:text-3xl font-serif text-(--contrast-main-color)"
        >
          To be read
        </h1>
        <p
          v-if="!loading"
          class="text-sm italic text-(--contrast-sub-color) mt-1"
        >
          {{ books.length }} book{{ books.length === 1 ? '' : 's' }}
        </p>
      </div>
      <p v-if="loading" role="status">Loading your queue...</p>
      <div v-if="error" role="alert" class="mb-4 text-(--contrast-error-color)">
        <p>{{ error }}</p>
        <button
          type="button"
          class="mt-2 px-3 py-1 border border-(--contrast-border-color) rounded-md"
          :disabled="busy || loading"
          @click="load"
        >
          Reload queue
        </button>
      </div>
      <div v-if="!loading && !error && !books.length" class="py-8 opacity-80">
        <p>Your TBR queue is empty.</p>
        <p class="mt-2">
          Mark a book <strong>To be read</strong> to add it here.
        </p>
        <RouterLink to="/books" class="inline-flex mt-4 underline"
          >Browse books</RouterLink
        >
      </div>
      <template v-if="books.length">
        <ol
          v-if="uiStore.tbrViewMode === 'details'"
          class="flex flex-col list-none p-0"
          aria-label="Your TBR queue"
        >
          <li
            v-for="book in books"
            :key="book.id"
            :data-tbr-book="book.id"
            :class="dropTargetClass(book.id)"
          >
            <BookDetailsRow
              :book="book"
              @status-change="onStatusChange"
              @deleted="removed"
            >
              <template #lead
                ><TbrRankControls
                  class="w-8 flex-col self-start sm:w-12"
                  :book="book"
                  :count="books.length"
                  :disabled="locked"
                  :handle="dragHandlers(book.id)"
                  @move="move(book.id, $event)"
                  @edit="editingRankId = book.id"
              /></template>
              <BooksTbrRationaleEditor
                :book-id="book.id"
                :rationale="book.rationale"
                @saved="rationaleSaved(book.id, $event)"
              />
            </BookDetailsRow>
          </li>
        </ol>
        <ol
          v-else-if="uiStore.tbrViewMode === 'grid'"
          class="list-none p-0"
          :style="gridStyle"
          aria-label="Your TBR queue"
        >
          <li v-for="book in books" :key="book.id" class="min-w-0">
            <BookThumbnail
              :book="book"
              :fields="userSettings.activeSettings.bookGrid.fields"
              lock-aspect-ratio
              @status-change="onStatusChange"
              @deleted="removed"
            >
              <template #lead
                ><TbrRankControls
                  class="self-start"
                  :book="book"
                  :count="books.length"
                  :disabled="locked"
                  @move="move(book.id, $event)"
                  @edit="editingRankId = book.id"
              /></template>
            </BookThumbnail>
            <div v-if="uiStore.tbrRationaleVisible" class="mt-1">
              <BooksTbrRationaleEditor
                :book-id="book.id"
                clamp
                :rationale="book.rationale"
                @saved="rationaleSaved(book.id, $event)"
              />
            </div>
          </li>
        </ol>
        <div
          v-else-if="uiStore.tbrViewMode === 'list'"
          class="-mx-4 overflow-x-auto"
        >
          <BooksListHeader
            :fields="listSettings.fields"
            :row-height-px="listSettings.rowHeightPx"
            :layout-min-width="listMinWidth"
          >
            <template #lead>
              <div class="shrink-0" :style="{ width: `${LIST_RANK_WIDTH}px` }">
                Rank
              </div>
            </template>
            <template v-if="uiStore.tbrRationaleVisible" #trail>
              <div :style="rationaleColumn">Rationale</div>
            </template>
          </BooksListHeader>
          <ol class="list-none p-0" aria-label="Your TBR queue">
            <li
              v-for="book in books"
              :key="book.id"
              :data-tbr-book="book.id"
              :class="dropTargetClass(book.id)"
              :style="{ minWidth: `${listMinWidth}px` }"
            >
              <BooksListRow
                :book="book"
                :fields="listSettings.fields"
                :row-height-px="listSettings.rowHeightPx"
                :layout-min-width="listMinWidth"
                @status-change="onStatusChange"
                @deleted="removed"
              >
                <template #lead>
                  <div
                    class="shrink-0"
                    :style="{ width: `${LIST_RANK_WIDTH}px` }"
                    @pointerdown.stop
                  >
                    <TbrRankControls
                      :book="book"
                      :count="books.length"
                      :disabled="locked"
                      :handle="dragHandlers(book.id)"
                      @move="move(book.id, $event)"
                      @edit="editingRankId = book.id"
                    />
                  </div>
                </template>
                <template v-if="uiStore.tbrRationaleVisible" #trail>
                  <div
                    :style="rationaleColumn"
                    @pointerdown.stop
                    @contextmenu.stop
                    @keydown.stop
                  >
                    <BooksTbrRationaleEditor
                      :book-id="book.id"
                      clamp
                      :rationale="book.rationale"
                      @saved="rationaleSaved(book.id, $event)"
                    />
                  </div>
                </template>
              </BooksListRow>
            </li>
          </ol>
        </div>
        <TbrPile
          v-else
          :books="books"
          :disabled="locked"
          @edit="editingRankId = $event"
          @rationale-saved="rationaleSaved"
        />
      </template>
      <TbrRankDialog
        v-if="editingRank"
        :key="editingRank.id"
        :book="editingRank"
        :count="books.length"
        @move="move(editingRank.id, $event)"
        @close="editingRankId = null"
      />
      <p role="status" aria-live="polite" class="sr-only">{{ announcement }}</p>
    </main>
  </div>
</template>
