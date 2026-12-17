import { onBeforeUnmount, ref } from 'vue';

export function useAuthFormError() {
  const errorMessage = ref('');
  let timeout: ReturnType<typeof setTimeout> | undefined;

  // A persistent message stays until the next submit, for errors that take
  // longer to read and act on than a typo.
  function showError(message: string, { persist = false } = {}) {
    errorMessage.value = message;
    if (timeout) clearTimeout(timeout);
    if (persist) return;
    timeout = setTimeout(() => {
      errorMessage.value = '';
    }, 5000);
  }

  onBeforeUnmount(() => {
    if (timeout) clearTimeout(timeout);
  });

  return { errorMessage, showError };
}
