<script lang="ts">
import type { SpineEdits } from '~~/shared/spine-artwork';

type CropInsets = Omit<SpineEdits, 'stretch'>;
export type CropEdge = keyof CropInsets;
</script>

<script setup lang="ts">
import { computed } from 'vue';

const props = defineProps<{
  insets: CropInsets;
  action: 'crop' | 'trim';
  disabled?: boolean;
}>();
const emit = defineEmits<{
  dragStart: [event: PointerEvent, edges: CropEdge[]];
  handleKeydown: [event: KeyboardEvent, edges: CropEdge[]];
}>();
const boxStyle = computed(() => ({
  left: `${props.insets.left}%`,
  right: `${props.insets.right}%`,
  top: `${props.insets.top}%`,
  bottom: `${props.insets.bottom}%`,
}));
const cropHandles: { name: string; edges: CropEdge[] }[] = [
  { name: 'top-left', edges: ['top', 'left'] },
  { name: 'top', edges: ['top'] },
  { name: 'top-right', edges: ['top', 'right'] },
  { name: 'right', edges: ['right'] },
  { name: 'bottom-right', edges: ['bottom', 'right'] },
  { name: 'bottom', edges: ['bottom'] },
  { name: 'bottom-left', edges: ['bottom', 'left'] },
  { name: 'left', edges: ['left'] },
];
</script>

<template>
  <div class="crop-mask" aria-hidden="true">
    <div class="crop-mask-selection" :style="boxStyle" />
  </div>
  <div class="crop-selection" :style="boxStyle">
    <button
      v-for="handle in cropHandles"
      :key="handle.name"
      type="button"
      class="crop-handle"
      :class="`handle-${handle.name}`"
      :aria-label="`Drag ${handle.name} ${action} handle`"
      :disabled="disabled"
      @pointerdown.stop="emit('dragStart', $event, handle.edges)"
      @keydown="emit('handleKeydown', $event, handle.edges)"
    />
  </div>
</template>

<style scoped>
.crop-mask {
  position: absolute;
  inset: 0;
  overflow: hidden;
  border-radius: inherit;
  pointer-events: none;
}
.crop-mask-selection {
  position: absolute;
  box-shadow: 0 0 0 9999px rgb(0 0 0 / 55%);
}
.crop-selection {
  position: absolute;
  border: 1px solid white;
  pointer-events: none;
}
.crop-handle {
  position: absolute;
  width: 28px;
  height: 28px;
  border: 0;
  background: transparent;
  pointer-events: auto;
  touch-action: none;
}
.crop-handle::before {
  content: '';
  position: absolute;
  filter: drop-shadow(0 0 1px #000);
}
.handle-top-left {
  top: -14px;
  left: -14px;
  cursor: nwse-resize;
}
.handle-top-left::before {
  top: 2px;
  left: 2px;
  width: 13px;
  height: 13px;
  border-top: 3px solid white;
  border-left: 3px solid white;
}
.handle-top {
  top: -18px;
  left: 50%;
  transform: translateX(-50%);
  cursor: ns-resize;
}
.handle-top::before,
.handle-bottom::before {
  left: 3px;
  width: 22px;
  height: 4px;
  background: white;
}
.handle-top::before {
  top: 5px;
}
.handle-top-right {
  top: -14px;
  right: -14px;
  cursor: nesw-resize;
}
.handle-top-right::before {
  top: 2px;
  right: 2px;
  width: 13px;
  height: 13px;
  border-top: 3px solid white;
  border-right: 3px solid white;
}
.handle-right {
  top: 50%;
  right: -18px;
  transform: translateY(-50%);
  cursor: ew-resize;
}
.handle-left::before,
.handle-right::before {
  top: 3px;
  width: 4px;
  height: 22px;
  background: white;
}
.handle-right::before {
  right: 5px;
}
.handle-bottom-right {
  bottom: -14px;
  right: -14px;
  cursor: nwse-resize;
}
.handle-bottom-right::before {
  bottom: 2px;
  right: 2px;
  width: 13px;
  height: 13px;
  border-bottom: 3px solid white;
  border-right: 3px solid white;
}
.handle-bottom {
  bottom: -18px;
  left: 50%;
  transform: translateX(-50%);
  cursor: ns-resize;
}
.handle-bottom::before {
  bottom: 5px;
}
.handle-bottom-left {
  bottom: -14px;
  left: -14px;
  cursor: nesw-resize;
}
.handle-bottom-left::before {
  bottom: 2px;
  left: 2px;
  width: 13px;
  height: 13px;
  border-bottom: 3px solid white;
  border-left: 3px solid white;
}
.handle-left {
  top: 50%;
  left: -18px;
  transform: translateY(-50%);
  cursor: ew-resize;
}
.handle-left::before {
  left: 5px;
}
</style>
