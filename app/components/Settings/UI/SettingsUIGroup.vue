<script setup lang="ts">
import { nextTick, ref, watch, type Component } from 'vue';
import { useRouter } from 'vue-router';

const props = defineProps<{
  title: string;
  icon: string | Component;
  description?: string;
  /** Lets a link such as `/settings/appearance#dashboard` open at this group. */
  anchor?: string;
}>();

/** scrollIntoView would also scroll the page's clipped outer boxes, and hide the header. */
function scrollToTop(element: HTMLElement) {
  let scroller = element.parentElement;
  while (scroller && getComputedStyle(scroller).overflowY !== 'auto')
    scroller = scroller.parentElement;
  if (!scroller) return;
  scroller.scrollTop +=
    element.getBoundingClientRect().top -
    scroller.getBoundingClientRect().top -
    16;
}

const { currentRoute } = useRouter();
const group = ref<HTMLElement | null>(null);
watch(
  currentRoute,
  async (route) => {
    if (!props.anchor || route.hash !== `#${props.anchor}`) return;
    await nextTick();
    if (group.value) scrollToTop(group.value);
  },
  { immediate: true },
);
</script>
<template>
  <div
    :id="anchor"
    ref="group"
    class="flex flex-col items-start w-full mb-5 settings-group"
  >
    <div
      class="flex w-full items-center justify-between gap-3 text-(--contrast-main-color) text-xl settings-group-header"
    >
      <div class="flex items-center gap-1 settings-group-title text-nowrap">
        <Icon
          v-if="typeof icon === 'string'"
          :name="icon"
          class="text-(--contrast-main-color) shrink-0"
        />
        <component
          :is="icon"
          v-else
          class="text-(--contrast-main-color) fill-(--main-color)"
        />
        {{ title }}
      </div>
      <div
        class="justify-self-end text-right text-(--contrast-sub-color) text-sm settings-group-description"
      >
        {{ description }}
      </div>
    </div>
    <div class="w-full h-px bg-(--contrast-border-color) my-2 header-line" />
    <slot />
  </div>
</template>
