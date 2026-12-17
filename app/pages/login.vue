<script setup lang="ts">
import { useAuth } from '~/composables/useAuth';
import { useAuthFormError } from '~/composables/useAuthFormError';
import { useHead } from '~/composables/useHead';
import { navigateTo } from '~/utils/navigation';
import { ref } from 'vue';
import AuthFormError from '~/components/AuthFormError.vue';
import {
  getLoginErrorMessage,
  isUntrustedAddressError,
} from '~/utils/authErrors';
import { logger } from '~/utils/logger';
useHead({
  title: 'Login',
});
const email = ref('');
const password = ref('');
const { errorMessage, showError } = useAuthFormError();
const isSubmitting = ref(false);

async function handleSubmit() {
  if (isSubmitting.value) return;
  errorMessage.value = '';

  if (!email.value.trim()) {
    showError('Please enter your email.');
    return;
  }
  if (!password.value) {
    showError('Please enter your password.');
    return;
  }

  const { signIn, refreshAfterSignIn } = useAuth();
  isSubmitting.value = true;
  try {
    const { error } = await signIn.email({
      email: email.value,
      password: password.value,
    });

    if (error) {
      logger.error({ error }, 'Login failed');
      showError(getLoginErrorMessage(error), {
        persist: isUntrustedAddressError(error),
      });
      return;
    }

    await refreshAfterSignIn('login');
    return navigateTo('/');
  } catch (error) {
    logger.error({ error }, 'Login failed');
    showError(getLoginErrorMessage(error), {
      persist: isUntrustedAddressError(error),
    });
  } finally {
    isSubmitting.value = false;
  }
}
</script>

<template>
  <div
    class="login-container w-full h-full flex flex-col items-center justify-center"
  >
    <div class="text-7xl font-medium mb-6 text-(--contrast-main-color) logo">
      Delb
    </div>
    <form
      class="flex flex-col gap-2 items-center login-form"
      @submit.prevent="handleSubmit"
    >
      <input
        v-model="email"
        type="email"
        autocomplete="email"
        placeholder="email"
        class="border border-(--contrast-border-color) px-2 py-1 rounded text-[12pt] w-62.5"
      />
      <input
        v-model="password"
        type="password"
        autocomplete="current-password"
        placeholder="password"
        class="border border-(--contrast-border-color) px-2 py-1 rounded text-[12pt] w-62.5"
      />
      <button
        class="bg-(--main-color) text-(--contrast-inverse-color) rounded px-2 py-1 cursor-pointer hover:opacity-80 active:opacity-60 disabled:opacity-60 disabled:cursor-not-allowed"
        :disabled="isSubmitting"
      >
        Login
      </button>

      <AuthFormError :message="errorMessage" />
    </form>
  </div>
</template>

<style>
.logo {
  font-family: Poppins, sans-serif;
}
</style>
