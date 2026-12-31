<script setup lang="ts">
import { computed, ref, watch } from 'vue';
import BookCover from '~/components/BookCover.vue';
import WishFormChoices from '~/components/Books/WishFormChoices.vue';
import type { Wish, WishChange } from '~/types/wishlist';
import { googleThumbnail } from '~/utils/bookMetadata';
import { buildSavedBookCoverUrl } from '~/utils/covers';
import { wishFulfilled, wishLabel, wishNote } from '~/utils/wishes';

/** One wished book. Its title opens the choices, the note, and the order. */
const props = defineProps<{
  wish: Wish;
  canEdit: boolean;
  busy: boolean;
  first: boolean;
  last: boolean;
}>();
const emit = defineEmits<{
  change: [change: WishChange];
  step: [by: -1 | 1];
  got: [];
  upload: [];
  remove: [];
}>();

const open = ref(false);
const note = ref(props.wish.note);
watch(
  () => props.wish.note,
  (saved) => (note.value = saved),
);

const cover = computed(
  () =>
    (props.wish.item && googleThumbnail(props.wish.item)) ||
    buildSavedBookCoverUrl(props.wish.owned?.book ?? null, 'thumb'),
);
const icon = computed(
  () =>
    ({
      any: 'lucide:bookmark',
      print: 'lucide:book',
      ebook: 'lucide:tablet-smartphone',
    })[props.wish.form],
);
const libraryNote = computed(() => wishNote(props.wish));
const fulfilled = computed(() => wishFulfilled(props.wish, props.wish.owned));

function saveNote() {
  if (note.value.trim() !== props.wish.note)
    emit('change', { note: note.value });
}
</script>

<template>
  <div class="flex-1 min-w-0">
    <div class="flex items-center gap-3 sm:gap-4">
      <BookCover
        :src="cover"
        :fill="false"
        :title="wish.title"
        alt=""
        class="w-11 h-16.5 shrink-0"
      />
      <div class="flex-1 min-w-0">
        <button
          type="button"
          class="flex items-start justify-start gap-1.5 w-full text-left font-semibold cursor-pointer hover:underline"
          :aria-expanded="open"
          @click="open = !open"
        >
          <span class="min-w-0 line-clamp-2 wrap-anywhere">{{
            wish.title
          }}</span>
          <Icon
            name="lucide:chevron-down"
            class="mt-1 shrink-0 text-(--ui-muted) transition-transform"
            :class="{ 'rotate-180': open }"
          />
        </button>
        <div class="text-[0.8125rem] text-(--ui-muted) truncate">
          {{ wish.authors.join(', ') || 'Unknown author' }}
        </div>
        <div
          class="flex items-center gap-1.5 text-[0.8125rem] text-(--contrast-main-color)"
        >
          <Icon :name="icon" class="shrink-0" />
          {{ wishLabel(wish) }}
        </div>
        <div v-if="libraryNote" class="text-[0.8125rem] font-semibold">
          {{ libraryNote }}
        </div>
        <div
          v-if="wish.note && !open"
          class="text-[0.8125rem] text-(--ui-muted) line-clamp-2 wrap-anywhere"
        >
          “{{ wish.note }}”
        </div>
      </div>
      <button
        v-if="fulfilled"
        type="button"
        class="ui-btn ui-btn--secondary max-sm:min-h-11"
        :disabled="busy"
        :aria-label="`Remove ${wish.title}`"
        @click="emit('remove')"
      >
        Remove
      </button>
      <button
        v-else-if="canEdit && wish.form === 'ebook'"
        type="button"
        class="ui-btn ui-btn--secondary max-sm:min-h-11"
        :aria-label="`Upload ${wish.title}`"
        @click="emit('upload')"
      >
        Upload
      </button>
      <button
        v-else-if="canEdit"
        type="button"
        class="ui-btn ui-btn--secondary max-sm:min-h-11"
        :disabled="busy"
        :aria-label="`Got ${wish.title}`"
        @click="emit('got')"
      >
        Got it
      </button>
    </div>

    <div v-if="open" class="mt-3 max-w-120 flex flex-col gap-3">
      <WishFormChoices
        :wish="wish"
        :disabled="busy"
        @change="emit('change', $event)"
      />
      <form @submit.prevent="saveNote">
        <label class="block text-[0.8125rem] text-(--ui-muted)">
          Note
          <input
            v-model="note"
            type="text"
            maxlength="500"
            enterkeyhint="done"
            autocomplete="off"
            placeholder="Such as which cover, or who told you"
            class="ui-input mt-1 min-h-11! text-base! text-(--ui-text)"
            @blur="saveNote"
          />
        </label>
      </form>
      <div class="flex flex-wrap gap-2">
        <button
          type="button"
          class="ui-btn ui-btn--quiet max-sm:min-h-11"
          :disabled="busy || first"
          @click="emit('step', -1)"
        >
          Move up
        </button>
        <button
          type="button"
          class="ui-btn ui-btn--quiet max-sm:min-h-11"
          :disabled="busy || last"
          @click="emit('step', 1)"
        >
          Move down
        </button>
        <button
          v-if="!fulfilled"
          type="button"
          class="ui-btn ui-btn--quiet max-sm:min-h-11 ml-auto"
          :disabled="busy"
          @click="emit('remove')"
        >
          <Icon name="lucide:trash-2" />
          Remove
        </button>
      </div>
    </div>
  </div>
</template>
