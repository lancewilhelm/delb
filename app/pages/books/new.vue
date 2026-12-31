<script setup lang="ts">
import { useRoute } from 'vue-router';
import { useHead } from '~/composables/useHead';
import BookEditor from '~/components/Books/BookEditor.vue';

useHead({
  title: 'New Book',
});

// The Add books window links here with the details typed so far.
const query = useRoute().query;
const text = (key: string) => {
  const value = query[key];
  return typeof value === 'string' ? value.trim() : '';
};
const number = Number.parseFloat(text('number'));
const newBook = {
  title: text('title'),
  authors: text('author')
    .split(',')
    .map((name) => name.trim())
    .filter(Boolean),
  series: text('series')
    ? { name: text('series'), index: Number.isNaN(number) ? null : number }
    : null,
  isbn: text('isbn'),
  hasPhysicalCopy: text('physical') === '1',
};
</script>

<template>
  <BookEditor mode="create" :new-book="newBook" />
</template>
