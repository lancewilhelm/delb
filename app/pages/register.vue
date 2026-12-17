<script setup lang="ts">
import { useAuth } from '~/composables/useAuth';
import { useAuthFormError } from '~/composables/useAuthFormError';
import { useHead } from '~/composables/useHead';
import { navigateTo } from '~/utils/navigation';
import { ref } from 'vue';
import { RouterLink } from 'vue-router';
import AuthFormError from '~/components/AuthFormError.vue';
import {
  getRegisterErrorMessage,
  isUntrustedAddressError,
} from '~/utils/authErrors';
import { logger } from '~/utils/logger';
useHead({
  title: 'Register',
});

const email = ref('');
const name = ref('');
const password = ref('');
const verifyPassword = ref('');
const { errorMessage, showError } = useAuthFormError();
const isSubmitting = ref(false);

async function handleSubmit() {
  if (isSubmitting.value) return;

  errorMessage.value = '';

  if (!name.value.trim()) {
    showError('Please enter your name.');
    return;
  }
  if (!email.value.trim()) {
    showError('Please enter your email.');
    return;
  }
  if (!password.value) {
    showError('Please enter a password.');
    return;
  }
  if (password.value.length < 8) {
    showError('Password must be at least 8 characters.');
    return;
  }
  if (!verifyPassword.value) {
    showError('Please retype your password.');
    return;
  }
  if (password.value !== verifyPassword.value) {
    showError('Passwords do not match.');
    return;
  }
  const { signUp, refreshAfterSignIn } = useAuth();
  isSubmitting.value = true;
  try {
    const payload = {
      email: email.value,
      password: password.value,
      name: name.value.trim(),
    };

    const { error } = await signUp.email(payload as never);

    if (error) {
      logger.error({ error }, 'Error signing up');
      showError(getRegisterErrorMessage(error), {
        persist: isUntrustedAddressError(error),
      });
      return;
    }

    await refreshAfterSignIn('registration');
    return navigateTo('/');
  } catch (error) {
    logger.error({ error }, 'Error signing up');
    showError(getRegisterErrorMessage(error), {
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
    <RouterLink
      to="/login"
      class="logo text-7xl font-bold mb-6 text-(--contrast-main-color)"
      >Delb</RouterLink
    >
    <form
      class="flex flex-col gap-2 items-center register-form"
      @submit.prevent="handleSubmit"
    >
      <input
        v-model="name"
        type="text"
        autocomplete="name"
        placeholder="name"
        class="border border-(--contrast-border-color) px-2 py-1 rounded text-[12pt] w-62.5"
      />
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
        autocomplete="password"
        placeholder="password"
        class="border border-(--contrast-border-color) px-2 py-1 rounded text-[12pt] w-62.5"
      />
      <input
        v-model="verifyPassword"
        type="password"
        autocomplete="verifyPassword"
        placeholder="retype password"
        :class="[
          'border px-2 py-1 rounded text-[12pt] w-62.5',
          password && verifyPassword && password !== verifyPassword
            ? 'border-(--error-color)'
            : 'border-(--contrast-border-color)',
        ]"
      />
      <button
        class="bg-(--main-color) text-(--contrast-inverse-color) rounded px-2 py-1 hover:opacity-80 active:opacity-60 disabled:opacity-60 disabled:cursor-not-allowed"
        :disabled="isSubmitting"
      >
        Register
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
