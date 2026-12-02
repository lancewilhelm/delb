import { onBeforeUnmount, ref } from 'vue';

export function useAuthFormError() {
  const errorMessage = ref('');
  let timeout: ReturnType<typeof setTimeout> | undefined;

  function showError(message: string) {
    errorMessage.value = message;
    if (timeout) clearTimeout(timeout);
    timeout = setTimeout(() => {
      errorMessage.value = '';
    }, 5000);
  }

  onBeforeUnmount(() => {
    if (timeout) clearTimeout(timeout);
  });

  return { errorMessage, showError };
}
