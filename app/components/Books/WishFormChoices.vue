<script setup lang="ts">
import UiCheckbox from '~/components/ui/UiCheckbox.vue';
import type { Wish, WishForm } from '~/types/wishlist';
import { WISH_FORMS } from '~/utils/wishes';

/** Chooses the form of a wished book, and whether only one edition will do. */
const props = defineProps<{
  wish: Pick<Wish, 'form' | 'thisEdition' | 'title' | 'isbn'>;
  disabled?: boolean;
}>();
const emit = defineEmits<{
  change: [choice: { form: WishForm; thisEdition: boolean }];
}>();

function choose(form: WishForm) {
  if (form !== props.wish.form)
    emit('change', {
      form,
      thisEdition: form === 'print' && props.wish.thisEdition,
    });
}

/** One edition is always a print edition, so this also settles the form. */
function limit(thisEdition: boolean) {
  emit('change', {
    form: thisEdition ? 'print' : props.wish.form,
    thisEdition,
  });
}
</script>

<template>
  <div class="flex flex-col gap-1">
    <div
      class="grid grid-cols-3 gap-1 p-1 rounded-lg bg-(--ui-well)"
      role="group"
      :aria-label="`Form of ${wish.title}`"
    >
      <button
        v-for="option in WISH_FORMS"
        :key="option.value"
        type="button"
        class="min-h-10 rounded-md text-sm cursor-pointer transition-colors"
        :class="
          wish.form === option.value
            ? 'bg-(--ui-main) text-(--ui-on-main) font-semibold'
            : 'hover:bg-(--main-color)/10'
        "
        :aria-pressed="wish.form === option.value"
        :disabled="disabled"
        @click="choose(option.value)"
      >
        {{ option.label }}
      </button>
    </div>
    <UiCheckbox
      v-if="wish.form !== 'ebook' && wish.isbn"
      :model-value="wish.thisEdition"
      label="Only this edition and cover"
      class="min-h-11 px-1"
      :disabled="disabled"
      @update:model-value="limit"
    />
  </div>
</template>
