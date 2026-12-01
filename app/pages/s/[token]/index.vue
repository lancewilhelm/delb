<script setup lang="ts">
import { computed, onMounted, ref } from 'vue';
import { RouterLink, useRoute } from 'vue-router';
import BookCover from '~/components/BookCover.vue';
import { useHead } from '~/composables/useHead';
import { sanitizeDescriptionHtml } from '~/utils/descriptionHtml';
import { readerEndpoints } from '~/utils/readerFile';

type SharedFile = {
  id: string;
  format: string;
  sizeBytes?: number;
  downloadName: string;
};

type SharedBook = {
  title: string;
  description: string | null;
  published: string | null;
  language: string | null;
  pages: number | null;
  hasCover: boolean;
  authors: { name: string }[];
  publisher: { name: string } | null;
  series: { name: string; index: number | null } | null;
};

type SharedResponse = {
  data: { book: SharedBook; files: SharedFile[]; expiresAt: string };
};

const route = useRoute();
const token = computed(() => String(route.params.token));
const api = computed(() =>
  readerEndpoints({ kind: 'shared', token: token.value }),
);

const state = ref<'loading' | 'gone' | 'error' | 'ready'>('loading');
const book = ref<SharedBook | null>(null);
const files = ref<SharedFile[]>([]);
const expiresAt = ref<Date | null>(null);

useHead({ title: () => book.value?.title ?? 'Shared book' });

onMounted(async () => {
  try {
    const res = await fetch(api.value.book);
    if (res.status === 404) {
      state.value = 'gone';
      return;
    }
    if (!res.ok) throw new Error(String(res.status));
    const json = (await res.json()) as SharedResponse;
    book.value = json.data.book;
    files.value = json.data.files;
    expiresAt.value = new Date(json.data.expiresAt);
    state.value = 'ready';
  } catch {
    state.value = 'error';
  }
});

function hasFormat(format: string) {
  return files.value.some((f) => f.format.toLowerCase() === format);
}
const canRead = computed(() => hasFormat('epub') || hasFormat('pdf'));
const readPath = computed(() => `${api.value.back}/read`);

const descriptionHtml = computed(() =>
  book.value?.description
    ? sanitizeDescriptionHtml(book.value.description)
    : '',
);

const expiryLabel = computed(() =>
  expiresAt.value
    ? expiresAt.value.toLocaleString(undefined, {
        dateStyle: 'medium',
        timeStyle: 'short',
      })
    : '',
);

const languageNames = new Intl.DisplayNames(undefined, { type: 'language' });
function languageLabel(code: string) {
  try {
    return languageNames.of(code) ?? code;
  } catch {
    return code;
  }
}

function publishedLabel(value: string) {
  const day = value.substring(0, 10);
  if (!/^\d{4}-\d{2}-\d{2}$/.test(day)) return value;
  return new Date(day + 'T12:00:00').toLocaleDateString(undefined, {
    month: 'short',
    day: 'numeric',
    year: 'numeric',
  });
}

function sizeLabel(bytes: number | undefined) {
  if (bytes == null) return '';
  const [divisor, unit] =
    bytes >= 1024 ** 2
      ? [1024 ** 2, 'MB']
      : bytes >= 1024
        ? [1024, 'KB']
        : [1, 'B'];
  const n = new Intl.NumberFormat(undefined, {
    maximumFractionDigits: 1,
  }).format(bytes / divisor);
  return `${n} ${unit}`;
}

function downloadUrl(file: SharedFile) {
  return `${api.value.download}?fileId=${encodeURIComponent(file.id)}`;
}
</script>

<template>
  <div class="w-full h-full overflow-auto">
    <div v-if="state === 'loading'" class="p-6 text-sm opacity-80">
      Loading…
    </div>

    <main
      v-else-if="state === 'gone' || state === 'error'"
      class="shared-gone"
      aria-labelledby="shared-gone-title"
    >
      <Icon name="lucide:link-2-off" class="text-4xl opacity-60" />
      <h1 id="shared-gone-title">
        {{
          state === 'gone'
            ? 'This link has expired or is no longer available'
            : 'Could not load this shared book'
        }}
      </h1>
      <p>
        {{
          state === 'gone'
            ? 'Ask the person who shared it for a new link.'
            : 'Check your connection and reload the page.'
        }}
      </p>
    </main>

    <main v-else-if="book" class="shared-book">
      <p class="shared-banner" role="note">
        <Icon name="lucide:link" aria-hidden="true" />
        <span
          >Shared link · expires
          <time :datetime="expiresAt?.toISOString()">{{
            expiryLabel
          }}</time></span
        >
      </p>

      <section class="masthead" aria-label="Book">
        <div class="jacket">
          <BookCover
            :src="book.hasCover ? `${api.book}/cover?variant=thumb` : null"
            :alt="`Cover for ${book.title}`"
            :title="book.title"
            priority
            class="h-auto! aspect-2/3"
          />
        </div>
        <div class="identity">
          <p v-if="book.series" class="italic">
            {{ book.series.name
            }}<template v-if="book.series.index != null"
              >, book {{ book.series.index }}</template
            >
          </p>
          <h1>{{ book.title }}</h1>
          <p v-if="book.authors.length" class="byline">
            {{ book.authors.map((a) => a.name).join(', ') }}
          </p>
        </div>
        <div class="mast-actions">
          <RouterLink v-if="canRead" class="sb-btn primary" :to="readPath">
            <Icon name="lucide:book-open" class="text-lg" aria-hidden="true" />
            Read
          </RouterLink>
          <RouterLink
            v-if="hasFormat('epub') && hasFormat('pdf')"
            class="sb-btn line"
            :to="`${readPath}?format=pdf`"
          >
            Read PDF
          </RouterLink>
          <a
            v-for="file in files"
            :key="file.id"
            class="sb-btn line"
            :href="downloadUrl(file)"
            :download="file.downloadName"
            :aria-label="`Download ${file.format.toUpperCase()}`"
          >
            <Icon name="lucide:download" class="text-lg" aria-hidden="true" />
            {{ file.format.toUpperCase() }}
            <span v-if="file.sizeBytes != null" class="sb-sub">{{
              sizeLabel(file.sizeBytes)
            }}</span>
          </a>
        </div>
      </section>

      <div class="spread">
        <!-- eslint-disable vue/no-v-html -->
        <div
          v-if="descriptionHtml"
          class="min-w-0 prose prose-sm max-w-none text-(--contrast-text-color)"
          v-html="descriptionHtml"
        ></div>
        <!-- eslint-enable vue/no-v-html -->
        <aside class="edition">
          <h2>This edition</h2>
          <dl class="edition-facts">
            <div v-if="book.publisher">
              <dt>Publisher</dt>
              <dd>{{ book.publisher.name }}</dd>
            </div>
            <div v-if="book.published">
              <dt>Published</dt>
              <dd>{{ publishedLabel(book.published) }}</dd>
            </div>
            <div v-if="book.pages">
              <dt>Pages</dt>
              <dd>{{ book.pages }}</dd>
            </div>
            <div v-if="book.language">
              <dt>Language</dt>
              <dd>{{ languageLabel(book.language) }}</dd>
            </div>
          </dl>
        </aside>
      </div>
    </main>
  </div>
</template>

<style scoped>
.shared-book {
  --sb-line: var(--contrast-sub-alt-border-color);
  --sb-sub: var(--contrast-sub-color);
  --sb-well: color-mix(in oklab, var(--sub-alt-color) 45%, var(--bg-color));
  width: min(100% - 2rem, 70rem);
  margin: 0 auto 4rem;
  padding-top: 1rem;
  overflow-wrap: break-word;
}
.shared-banner {
  display: inline-flex;
  align-items: center;
  gap: 8px;
  margin-bottom: 1.5rem;
  padding: 6px 12px;
  border: 1px solid var(--sb-line);
  border-radius: 999px;
  font-size: 0.86rem;
  color: var(--sb-sub);
}
.masthead {
  display: grid;
  grid-template-columns: auto minmax(0, 1fr);
  grid-template-areas: 'art identity' 'art actions';
  grid-template-rows: 1fr auto;
  gap: 0 clamp(2rem, 4vw, 3.5rem);
  align-items: end;
  padding-bottom: 1rem;
}
.jacket {
  grid-area: art;
  width: 212px;
}
.identity {
  grid-area: identity;
  min-width: 0;
}
h1 {
  font-size: clamp(1.75rem, 4.2vw, 3.25rem);
  font-weight: 700;
  letter-spacing: -0.035em;
  line-height: 1.08;
  text-wrap: balance;
}
.byline {
  margin-top: 0.6rem;
}
.mast-actions {
  grid-area: actions;
  display: flex;
  flex-wrap: wrap;
  gap: 8px;
  margin-top: 1rem;
}
.sb-btn {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  gap: 7px;
  padding: 8px 14px;
  min-height: 42px;
  border-radius: 7px;
  font-size: 0.92rem;
  font-weight: 600;
  line-height: 1.2;
}
.sb-btn.primary {
  background: var(--main-color);
  color: var(--contrast-inverse-color);
}
.sb-btn.primary:hover {
  background: color-mix(
    in oklab,
    var(--main-color) 86%,
    var(--contrast-text-color)
  );
}
.sb-btn.line {
  border: 1px solid var(--sb-line);
}
.sb-btn.line:hover {
  background: var(--sb-well);
  border-color: var(--sb-sub);
}
.sb-sub {
  color: var(--sb-sub);
  font-weight: 500;
}
.spread {
  display: grid;
  grid-template-columns: minmax(0, 1fr) 17rem;
  gap: clamp(2.5rem, 6vw, 6rem);
  align-items: start;
  margin-top: 2rem;
  padding-top: 2rem;
  border-top: 1px solid var(--sb-line);
}
.edition {
  grid-column: 2;
}
.edition h2 {
  font-size: 1.25rem;
  font-weight: 650;
  margin-bottom: 14px;
}
.edition-facts {
  display: grid;
  gap: 14px;
}
.edition-facts dt {
  font-size: 0.8rem;
  font-weight: 550;
  color: var(--sb-sub);
}
.edition-facts dd {
  margin-top: 1px;
  overflow-wrap: anywhere;
}
.shared-gone {
  display: grid;
  justify-items: center;
  gap: 12px;
  max-width: 32rem;
  margin: 18vh auto 0;
  padding: 0 1rem;
  text-align: center;
}
.shared-gone h1 {
  font-size: 1.5rem;
  letter-spacing: -0.02em;
}
.shared-gone p {
  color: var(--contrast-sub-color);
}
@media (max-width: 699px) {
  .masthead {
    grid-template-columns: minmax(0, auto) minmax(6rem, 1fr);
    grid-template-areas: 'art actions' 'identity identity';
    gap: 12px;
  }
  .jacket {
    width: min(48vw, 188px);
  }
  .mast-actions {
    flex-direction: column;
    align-self: stretch;
    justify-content: end;
    margin: 0;
  }
  .spread {
    grid-template-columns: minmax(0, 1fr);
  }
  .edition {
    grid-column: 1;
  }
}
</style>
