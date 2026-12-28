<script setup lang="ts">
import { useRoute } from 'vue-router';
import { useHead } from '~/composables/useHead';
import BookEditor from '~/components/Books/BookEditor.vue';

useHead({
  title: 'New Book',
});

// A series page links here with the number that it is missing.
const { series, number } = useRoute().query;
const index = typeof number === 'string' ? Number.parseFloat(number) : NaN;
const newBookSeries =
  typeof series === 'string' && series.trim()
    ? { name: series.trim(), index: Number.isNaN(index) ? null : index }
    : undefined;
</script>

<template>
  <BookEditor mode="create" :new-book-series="newBookSeries" />
</template>
