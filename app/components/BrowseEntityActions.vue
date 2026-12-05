<script setup lang="ts">
import { useAuth } from '~/composables/useAuth';
import { useDismissibleLayer } from '~/composables/useDismissibleLayer';
import {
  focusMenuItem,
  handleMenuKeydown,
} from '~/composables/useMenuKeyboard';
import { $fetch } from '~/utils/apiFetch';
import { clampFixedPosition } from '~/utils/floatingPosition';
import { computed, nextTick, onBeforeUnmount, ref, useId, watch } from 'vue';
type EntityRef = { id: string; name: string };
type MenuOrigin =
  | { kind: 'pointer'; x: number; y: number; returnFocus: HTMLElement | null }
  | { kind: 'anchor'; anchor: HTMLElement; returnFocus: HTMLElement | null };
type DialogState =
  | { kind: 'closed' }
  | { kind: 'delete' }
  | { kind: 'merge'; target: EntityRef | null };
const props = withDefaults(
  defineProps<{
    kind: 'genre' | 'tag';
    entity?: EntityRef;
    showTrigger?: boolean;
    focusFallback?: () => void;
  }>(),
  { showTrigger: true, entity: undefined, focusFallback: undefined },
);
const emit = defineEmits<{ changed: [targetId?: string] }>();
const { isAdmin } = useAuth();
const state = ref<DialogState>({ kind: 'closed' });
const source = ref<EntityRef | null>(null);
const endpoint = computed(() => `/api/${props.kind}s`);
const kindLabel = computed(() => (props.kind === 'tag' ? 'Tag' : 'Genre'));
const mergeTitle = computed(() => `Merge ${props.kind}`);
const deleteTitle = computed(() => `Delete ${props.kind}`);
const mergeDescription = computed(() => {
  const { kind } = props;
  const name = source.value?.name ?? '';
  const relation = kind === 'tag' ? 'tagged' : 'in genre';
  return (
    `Move all books ${relation} “${name}” to an existing ${kind} across the library. ` +
    `The destination ${kind} stays and “${name}” is deleted. Books are not deleted.`
  );
});
const menuOpen = ref(false);
const id = useId();
const titleId = `${id}-title`;
const searchId = `${id}-search`;
const pending = ref(false);
const error = ref('');
const query = ref('');
const results = ref<EntityRef[]>([]);
const menu = ref<HTMLElement | null>(null);
const trigger = ref<HTMLButtonElement | null>(null);
const panel = ref<HTMLElement | null>(null);
const menuPosition = ref({ left: 0, top: 0 });
const dialog = ref<HTMLDialogElement | null>(null);
let returnFocus: HTMLElement | null = null;
let searchGeneration = 0;
let menuGeneration = 0;
function restoreFocus() {
  if (returnFocus?.isConnected) returnFocus.focus();
  else props.focusFallback?.();
}
function closeMenu() {
  menuOpen.value = false;
  menuGeneration++;
}
async function openFor(entity: EntityRef, origin: MenuOrigin) {
  if (!isAdmin.value || pending.value || state.value.kind !== 'closed') return;
  const generation = ++menuGeneration;
  source.value = { id: entity.id, name: entity.name };
  returnFocus = origin.returnFocus;
  menuOpen.value = true;
  await nextTick();
  if (generation !== menuGeneration || !menuOpen.value) return;
  const bounds = panel.value?.getBoundingClientRect();
  if (!bounds) return;
  const anchor =
    origin.kind === 'anchor' ? origin.anchor.getBoundingClientRect() : null;
  const x = origin.kind === 'pointer' ? origin.x : (anchor?.left ?? 0);
  const y = origin.kind === 'pointer' ? origin.y : (anchor?.bottom ?? 0);
  const clamped = clampFixedPosition({
    x,
    y,
    panelWidth: bounds.width,
    panelHeight: bounds.height,
    viewportWidth: window.innerWidth,
    viewportHeight: window.innerHeight,
    padding: 0,
  });
  menuPosition.value = { left: clamped.x, top: clamped.y };
  focusMenuItem(panel.value);
}
function openTriggerMenu() {
  if (props.entity && trigger.value)
    void openFor(props.entity, {
      kind: 'anchor',
      anchor: trigger.value,
      returnFocus: trigger.value,
    });
}
function toggleMenu() {
  if (menuOpen.value) closeMenu();
  else openTriggerMenu();
}
defineExpose({ openFor });
function closeDialog() {
  if (!pending.value) dialog.value?.close();
}
function openDialog(kind: 'delete' | 'merge') {
  if (!source.value || pending.value || state.value.kind !== 'closed') return;
  closeMenu();
  searchGeneration++;
  error.value = '';
  query.value = '';
  results.value = [];
  state.value = kind === 'delete' ? { kind } : { kind, target: null };
  nextTick(() => {
    if (state.value.kind !== 'closed') dialog.value?.showModal();
  });
}
function onClose() {
  searchGeneration++;
  state.value = { kind: 'closed' };
  restoreFocus();
}
useDismissibleLayer({
  open: menuOpen,
  containers: [menu, panel],
  closeOnFocusOut: true,
  closeOnScroll: true,
  closeOnResize: true,
  onDismiss: (reason) => {
    closeMenu();
    if (reason === 'escape') restoreFocus();
  },
});

function onMenuKeydown(event: KeyboardEvent) {
  handleMenuKeydown(event, panel.value, {
    onClose: (shouldRestore) => {
      closeMenu();
      if (shouldRestore) restoreFocus();
    },
  });
}

onBeforeUnmount(() => {
  menuGeneration++;
  searchGeneration++;
});
watch(query, async (value) => {
  const generation = ++searchGeneration;
  const sourceId = source.value?.id;
  results.value = [];
  if (!value.trim() || state.value.kind !== 'merge') return;
  try {
    const response = await $fetch<{ data: { results: EntityRef[] } }>(
      `${endpoint.value}/search`,
      { query: { q: value, limit: 20 } },
    );
    if (generation === searchGeneration && state.value.kind === 'merge')
      results.value = response.data.results.filter(
        (entity) => entity.id !== sourceId,
      );
  } catch {
    if (generation === searchGeneration && state.value.kind === 'merge')
      error.value = `Could not search ${props.kind}s. Try again.`;
  }
});
async function submit() {
  if (
    pending.value ||
    !source.value ||
    state.value.kind === 'closed' ||
    (state.value.kind === 'merge' && !state.value.target)
  )
    return;
  const sourceId = source.value.id;
  const target = state.value.kind === 'merge' ? state.value.target : null;
  pending.value = true;
  error.value = '';
  try {
    const path = `${endpoint.value}/${encodeURIComponent(sourceId)}`;
    if (target)
      await $fetch(`${path}/merge`, {
        method: 'POST',
        body: { targetId: target.id },
      });
    else await $fetch(path, { method: 'DELETE' });
    dialog.value?.close();
    emit('changed', target?.id);
  } catch (e) {
    error.value =
      e instanceof Error
        ? e.message
        : `Could not update ${props.kind}. Try again.`;
  } finally {
    pending.value = false;
  }
}
</script>

<template>
  <div v-if="isAdmin" ref="menu" class="relative">
    <button
      v-if="showTrigger && entity"
      ref="trigger"
      type="button"
      class="p-2 rounded-md hover:bg-(--sub-color)/20"
      :aria-label="`Actions for ${entity.name}`"
      :aria-expanded="menuOpen"
      aria-haspopup="menu"
      @click.stop="toggleMenu"
      @keydown.down.prevent="openTriggerMenu"
    >
      <Icon name="lucide:ellipsis" />
    </button>
    <Teleport to="body">
      <div
        v-if="menuOpen"
        ref="panel"
        :style="{
          left: `${menuPosition.left}px`,
          top: `${menuPosition.top}px`,
        }"
        role="menu"
        class="fixed z-200 w-40 rounded-md border border-(--contrast-border-color) bg-(--bg-color) shadow-lg"
        @keydown="onMenuKeydown"
      >
        <button
          type="button"
          role="menuitem"
          class="w-full justify-start px-3 py-2 text-left hover:bg-(--sub-color)/15"
          @click="openDialog('merge')"
        >
          {{ mergeTitle }}
        </button>
        <button
          type="button"
          role="menuitem"
          class="w-full justify-start px-3 py-2 text-left hover:bg-(--sub-color)/15"
          @click="openDialog('delete')"
        >
          {{ deleteTitle }}
        </button>
      </div>
      <dialog
        ref="dialog"
        class="m-auto w-[min(32rem,90vw)] rounded-lg border border-(--contrast-border-color) bg-(--bg-color) text-(--contrast-text-color) p-6 backdrop:bg-black/50"
        :aria-labelledby="titleId"
        @close="onClose"
        @cancel="pending && $event.preventDefault()"
      >
        <div :id="titleId" class="text-xl font-serif mb-3">
          {{ state.kind === 'merge' ? mergeTitle : deleteTitle }}
        </div>
        <p v-if="state.kind === 'merge'" class="text-sm mb-4">
          {{ mergeDescription }}
        </p>
        <p v-else class="text-sm mb-4">
          Delete “{{ source?.name }}” from all books in the library. Books are
          not deleted.
        </p>
        <div v-if="state.kind === 'merge'" class="space-y-2">
          <div
            role="group"
            :aria-label="`${kindLabel} merge preview`"
            class="flex items-center gap-3 mb-4"
          >
            <div
              role="group"
              :aria-label="`From ${kind}`"
              class="flex-1 min-w-0"
            >
              <div class="text-xs opacity-70 mb-1">From {{ kind }}</div>
              <div
                class="border border-(--contrast-border-color) rounded-md px-3 py-2 truncate"
              >
                {{ source?.name }}
              </div>
            </div>
            <Icon
              name="lucide:arrow-right"
              aria-hidden="true"
              class="mt-5 shrink-0"
            />
            <div role="group" :aria-label="`To ${kind}`" class="flex-1 min-w-0">
              <div class="text-xs opacity-70 mb-1">To {{ kind }}</div>
              <div
                class="border border-(--contrast-border-color) rounded-md px-3 py-2 truncate min-h-10"
              >
                {{ state.target?.name }}
              </div>
            </div>
          </div>
          <label :for="searchId" class="text-sm">Destination {{ kind }}</label>
          <input
            :id="searchId"
            v-model="query"
            class="w-full px-3 py-2 rounded-md border border-(--contrast-border-color) bg-(--bg-color)"
            :placeholder="`Search ${kind}s`"
            :disabled="pending"
            @input="state.target = null"
          />
          <div v-if="!state.target" class="max-h-40 overflow-auto">
            <button
              v-for="result in results"
              :key="result.id"
              type="button"
              class="flex w-full justify-start text-left px-3 py-2 hover:bg-(--sub-color)/15"
              @click="state.target = result"
            >
              {{ result.name }}
            </button>
          </div>
        </div>
        <p
          v-if="error"
          role="alert"
          class="text-sm text-(--contrast-error-color) mt-3"
        >
          {{ error }}
        </p>
        <div class="flex justify-end gap-2 mt-5">
          <button
            type="button"
            class="px-3 py-2 rounded-md border border-(--contrast-border-color)"
            :disabled="pending"
            @click="closeDialog"
          >
            Cancel
          </button>
          <button
            type="button"
            class="px-3 py-2 rounded-md bg-(--main-color) text-(--contrast-inverse-color)"
            :disabled="pending || (state.kind === 'merge' && !state.target)"
            @click="submit"
          >
            {{
              pending
                ? 'Saving...'
                : state.kind === 'merge'
                  ? mergeTitle
                  : deleteTitle
            }}
          </button>
        </div>
      </dialog>
    </Teleport>
  </div>
</template>
