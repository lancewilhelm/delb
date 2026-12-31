import { defineStore } from 'pinia';
import { ref } from 'vue';
import type { NewWish, Wish, WishChange } from '~/types/wishlist';
import { $fetch } from '~/utils/apiFetch';

type WishResponse = { data: { wish: Wish; created: boolean } };

const wishUrl = (id: string) => `/api/wishlist/${encodeURIComponent(id)}`;

/** The reader's own wishlist, which the Wishlist page and the scanner change. */
export const useWishlistStore = defineStore('wishlist', () => {
  const wishes = ref<Wish[]>([]);
  /** Increases after a change that the Wishlist page did not make itself. */
  const revision = ref(0);
  let latest = 0;

  async function load() {
    const current = (latest += 1);
    const { data } = await $fetch<{ data: { wishes: Wish[] } }>(
      '/api/wishlist',
    );
    if (current === latest) wishes.value = data.wishes;
  }

  /** Adds a wish. A book that is on the list already stays as it was. */
  async function add(wish: NewWish) {
    const { data } = await $fetch<WishResponse>('/api/wishlist', {
      method: 'POST',
      body: wish,
    });
    revision.value += 1;
    return data;
  }

  /** Puts a wish back where it was. */
  async function restore(wish: Wish) {
    const { owned: _owned, id: _id, ...body } = wish;
    return (await add(body)).wish;
  }

  async function update(id: string, change: WishChange) {
    const { data } = await $fetch<WishResponse>(wishUrl(id), {
      method: 'PUT',
      body: change,
    });
    revision.value += 1;
    return data.wish;
  }

  async function remove(id: string) {
    try {
      await $fetch(wishUrl(id), { method: 'DELETE' });
    } catch (error) {
      // Another device removed it first, which is what was asked for.
      if ((error as { statusCode?: number }).statusCode !== 404) throw error;
    }
    revision.value += 1;
  }

  /** Reloads an open Wishlist page after books were added. */
  function refresh() {
    revision.value += 1;
  }

  function $reset() {
    latest += 1;
    wishes.value = [];
  }

  return {
    wishes,
    revision,
    load,
    add,
    restore,
    update,
    remove,
    refresh,
    $reset,
  };
});
