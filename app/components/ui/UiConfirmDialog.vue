<script setup lang="ts">
import { ref, useId } from 'vue';
import ModalWindow from '~/components/ModalWindow.vue';

const props = withDefaults(
  defineProps<{
    open: boolean;
    title: string;
    message: string;
    confirmLabel?: string;
    cancelLabel?: string;
    tone?: 'danger' | 'default';
    busy?: boolean;
    error?: string;
  }>(),
  {
    confirmLabel: 'Confirm',
    cancelLabel: 'Cancel',
    tone: 'default',
    busy: false,
    error: '',
  },
);

const emit = defineEmits<{
  confirm: [];
  cancel: [];
}>();

const id = useId();
const titleId = `${id}-title`;
const messageId = `${id}-message`;
const cancelButton = ref<HTMLButtonElement | null>(null);

function onCancel() {
  if (props.busy) return;
  emit('cancel');
}
</script>

<template>
  <ModalWindow
    :open="open"
    :padded="false"
    role="alertdialog"
    :aria-labelledby="titleId"
    :aria-describedby="messageId"
    :initial-focus="() => cancelButton"
    @close="onCancel"
  >
    <div class="w-[min(27.5rem,calc(100vw-2rem))]">
      <div class="ui-dialog-head">
        <div class="flex items-start gap-3 min-w-0 flex-1">
          <div
            v-if="tone === 'danger'"
            class="ui-dialog-glyph"
            aria-hidden="true"
          >
            <Icon name="lucide:triangle-alert" class="text-lg" />
          </div>
          <div class="min-w-0 flex-1">
            <h2 :id="titleId" class="ui-dialog-title pt-0.5">
              {{ title }}
            </h2>
            <p :id="messageId" class="ui-dialog-body">
              {{ message }}
            </p>
          </div>
        </div>
        <button
          type="button"
          class="ui-btn ui-btn--quiet ui-btn--sm"
          aria-label="Close"
          :disabled="busy"
          @click="onCancel"
        >
          <Icon name="lucide:x" />
        </button>
      </div>

      <p
        v-if="error"
        class="px-4 pb-2 text-sm text-(--contrast-error-color)"
        role="alert"
      >
        {{ error }}
      </p>
      <div class="ui-dialog-foot">
        <button
          ref="cancelButton"
          type="button"
          class="ui-btn ui-btn--secondary"
          :disabled="busy"
          @click="onCancel"
        >
          {{ cancelLabel }}
        </button>
        <button
          type="button"
          class="ui-btn"
          :class="tone === 'danger' ? 'ui-btn--danger' : 'ui-btn--primary'"
          :disabled="busy"
          @click="emit('confirm')"
        >
          {{ confirmLabel }}
        </button>
      </div>
    </div>
  </ModalWindow>
</template>
