<script setup lang="ts">
import UiCombobox from '~/components/ui/UiCombobox.vue';
import { useAuth } from '~/composables/useAuth';
import { useDismissibleLayer } from '~/composables/useDismissibleLayer';
import {
  focusMenuItem,
  handleMenuKeydown,
} from '~/composables/useMenuKeyboard';
import { $fetch } from '~/utils/apiFetch';
import {
  BROWSE_ENTITY_KINDS,
  type BrowseEntityKind,
} from '~/utils/browseCards';
import { clampFixedPosition } from '~/utils/floatingPosition';
import { fetchErrorText } from '~/utils/responseError';
import { computed, nextTick, onBeforeUnmount, ref, useId, watch } from 'vue';
type EntityRef = { id: string; name: string };
type MenuOrigin =
  | { kind: 'pointer'; x: number; y: number; returnFocus: HTMLElement | null }
  | { kind: 'anchor'; anchor: HTMLElement; returnFocus: HTMLElement | null };
type DialogState =
  | { kind: 'closed' }
  | { kind: 'rename' }
  | { kind: 'delete' }
  | { kind: 'merge'; target: EntityRef | null };
const props = withDefaults(
  defineProps<{
    kind: BrowseEntityKind;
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
const labels = computed(() => BROWSE_ENTITY_KINDS[props.kind]);
const endpoint = computed(() => `/api/${labels.value.plural}`);
const titles = computed(() => ({
  rename: `Rename ${props.kind}`,
  merge: `Merge ${props.kind}`,
  delete: `Delete ${props.kind}`,
}));
const dialogTitle = computed(() =>
  state.value.kind === 'closed' ? '' : titles.value[state.value.kind],
);
/** Every book needs an author, so only genres and tags can be deleted. */
const canDelete = computed(
  () => props.kind === 'genre' || props.kind === 'tag',
);
const mergeDescription = computed(() => {
  const { kind } = props;
  const name = source.value?.name ?? '';
  return (
    `Move all books ${labels.value.relation} “${name}” to an existing ${kind} across the library. ` +
    `The destination ${kind} stays and “${name}” is deleted. Books are not deleted.` +
    (kind === 'series' ? ' Each book keeps its number.' : '')
  );
});
const menuOpen = ref(false);
const id = useId();
const titleId = `${id}-title`;
const searchId = `${id}-search`;
const nameId = `${id}-name`;
const pending = ref(false);
const error = ref('');
const query = ref('');
const newName = ref('');
const nameInput = ref<HTMLInputElement | null>(null);
const ready = computed(() => {
  if (state.value.kind === 'merge') return state.value.target !== null;
  if (state.value.kind !== 'rename') return true;
  const name = newName.value.trim();
  return name !== '' && name !== source.value?.name;
});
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
function openDialog(kind: 'rename' | 'delete' | 'merge') {
  if (!source.value || pending.value || state.value.kind !== 'closed') return;
  closeMenu();
  searchGeneration++;
  error.value = '';
  query.value = '';
  results.value = [];
  newName.value = source.value.name;
  state.value = kind === 'merge' ? { kind, target: null } : { kind };
  nextTick(() => {
    if (state.value.kind === 'closed') return;
    dialog.value?.showModal();
    nameInput.value?.select();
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
      error.value = `Could not search ${labels.value.plural}. Try again.`;
  }
});
async function submit() {
  if (
    pending.value ||
    !source.value ||
    state.value.kind === 'closed' ||
    !ready.value
  )
    return;
  const sourceId = source.value.id;
  const target = state.value.kind === 'merge' ? state.value.target : null;
  const renamed = state.value.kind === 'rename';
  pending.value = true;
  error.value = '';
  try {
    const path = `${endpoint.value}/${encodeURIComponent(sourceId)}`;
    if (target)
      await $fetch(`${path}/merge`, {
        method: 'POST',
        body: { targetId: target.id },
      });
    else if (renamed)
      await $fetch(path, { method: 'PATCH', body: { name: newName.value } });
    else await $fetch(path, { method: 'DELETE' });
    dialog.value?.close();
    emit('changed', renamed ? sourceId : target?.id);
  } catch (e) {
    error.value = fetchErrorText(
      e,
      `Could not update the ${props.kind}. Try again.`,
    );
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
        class="ui-sheet ui-menu-panel fixed z-200 w-44"
        @keydown="onMenuKeydown"
      >
        <button
          type="button"
          role="menuitem"
          class="ui-menu-item"
          @click="openDialog('rename')"
        >
          {{ titles.rename }}
        </button>
        <button
          type="button"
          role="menuitem"
          class="ui-menu-item"
          @click="openDialog('merge')"
        >
          {{ titles.merge }}
        </button>
        <button
          v-if="canDelete"
          type="button"
          role="menuitem"
          class="ui-menu-item"
          @click="openDialog('delete')"
        >
          {{ titles.delete }}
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
          {{ dialogTitle }}
        </div>
        <p v-if="state.kind === 'merge'" class="text-sm mb-4">
          {{ mergeDescription }}
        </p>
        <form
          v-else-if="state.kind === 'rename'"
          class="space-y-2"
          @submit.prevent="submit"
        >
          <p class="text-sm mb-4">
            Every book {{ labels.relation }} “{{ source?.name }}” gets the new
            name.
          </p>
          <label :for="nameId" class="text-sm">Name</label>
          <input
            :id="nameId"
            ref="nameInput"
            v-model="newName"
            type="text"
            maxlength="500"
            class="ui-input w-full"
            :disabled="pending"
          />
        </form>
        <p v-else class="text-sm mb-4">
          Delete “{{ source?.name }}” from all books in the library. Books are
          not deleted.
        </p>
        <div v-if="state.kind === 'merge'" class="space-y-2">
          <div
            role="group"
            :aria-label="`${labels.label} merge preview`"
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
          <UiCombobox
            :id="searchId"
            v-model="query"
            :options="results"
            :open="!state.target && results.length > 0"
            :placeholder="`Search ${labels.plural}`"
            :disabled="pending"
            listbox-class="mt-1 max-h-40 overflow-auto rounded-md border border-(--contrast-border-color) bg-(--bg-color)"
            @input="state.target = null"
            @select="state.target = $event"
            @close="results = []"
          />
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
            :disabled="pending || !ready"
            @click="submit"
          >
            {{ pending ? 'Saving...' : dialogTitle }}
          </button>
        </div>
      </dialog>
    </Teleport>
  </div>
</template>
