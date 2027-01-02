<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref } from 'vue';
import { useRouter } from 'vue-router';
import type {
  TabletDevicePrefs,
  TabletIdleMode,
  TabletIdleTransition,
  TabletNightMode,
  TabletStaticIdleMode,
} from '~/types/tablet';
import { useDialogFocus } from '~/composables/useDialogFocus';

const props = defineProps<{ open: boolean; prefs: TabletDevicePrefs }>();
const emit = defineEmits<{
  'update:prefs': [prefs: TabletDevicePrefs];
  close: [];
  exit: [];
}>();

const router = useRouter();
const panel = ref<HTMLElement | null>(null);
useDialogFocus({
  open: () => props.open,
  container: panel,
  onEscape: () => emit('close'),
});

const hourLabel = (hour: number) =>
  `${hour % 12 || 12} ${hour % 24 < 12 ? 'AM' : 'PM'}`;

const idleModes: { value: TabletIdleMode; label: string }[] = [
  { value: 'scrolling-color', label: 'Color tide (scrolling)' },
  { value: 'scrolling-mixed', label: 'Mixed covers (scrolling)' },
  { value: 'cover-frame', label: 'Cover frame' },
  { value: 'rotate', label: 'Rotate' },
];
const rotateScreenOptions: { value: TabletStaticIdleMode; label: string }[] = [
  { value: 'scrolling-color', label: 'Color tide' },
  { value: 'scrolling-mixed', label: 'Mixed covers' },
  { value: 'cover-frame', label: 'Cover frame' },
];
const rotateIntervals = [
  { value: 60, label: '1 min' },
  { value: 300, label: '5 min' },
  { value: 900, label: '15 min' },
  { value: 1800, label: '30 min' },
];
const transitions: { value: TabletIdleTransition; label: string }[] = [
  { value: 'fade', label: 'Fade' },
  { value: 'cut', label: 'Hard cut' },
];

function toggleRotateMode(mode: TabletStaticIdleMode) {
  const current = props.prefs.idleRotateModes;
  if (current.includes(mode)) {
    if (current.length <= 1) return;
    update({ idleRotateModes: current.filter((item) => item !== mode) });
    return;
  }
  const ordered = rotateScreenOptions
    .map((option) => option.value)
    .filter((value) => value === mode || current.includes(value));
  update({ idleRotateModes: ordered });
}
const timeouts = [
  { value: 0, label: 'Off' },
  { value: 60, label: '1 min' },
  { value: 120, label: '2 min' },
  { value: 300, label: '5 min' },
];
const nightModes = computed<{ value: TabletNightMode; label: string }[]>(() => [
  {
    value: 'auto',
    label: `Auto (${hourLabel(props.prefs.nightStartHour)} – ${hourLabel(props.prefs.nightEndHour)})`,
  },
  { value: 'on', label: 'Always on' },
  { value: 'off', label: 'Off' },
]);

function update(change: Partial<TabletDevicePrefs>) {
  emit('update:prefs', { ...props.prefs, ...change });
}

const canFullscreen =
  typeof document !== 'undefined' && document.fullscreenEnabled === true;
const isFullscreen = ref(false);
function syncFullscreen() {
  isFullscreen.value = Boolean(document.fullscreenElement);
}
onMounted(() => {
  if (!canFullscreen) return;
  syncFullscreen();
  document.addEventListener('fullscreenchange', syncFullscreen);
});
onBeforeUnmount(() => {
  if (canFullscreen)
    document.removeEventListener('fullscreenchange', syncFullscreen);
});

async function setFullscreen(on: boolean) {
  try {
    if (on) await document.documentElement.requestFullscreen();
    else if (document.fullscreenElement) await document.exitFullscreen();
  } catch {
    // The browser refused. The button keeps showing the actual state.
  }
}

async function exitTablet() {
  if (canFullscreen) await setFullscreen(false);
  emit('exit');
  await router.push('/');
}
</script>

<template>
  <Teleport to="body">
    <div v-if="open" class="tablet-settings" @click.self="emit('close')">
      <div
        ref="panel"
        class="tablet-settings-panel"
        role="dialog"
        aria-modal="true"
        aria-labelledby="tablet-settings-title"
        tabindex="-1"
      >
        <div class="tablet-settings-head">
          <h2 id="tablet-settings-title">Display</h2>
          <button type="button" class="tablet-option" @click="emit('close')">
            Done
          </button>
        </div>
        <p class="tablet-settings-note">
          These settings apply only to this device.
        </p>

        <h3 id="tablet-idle-mode">Idle screen</h3>
        <div
          class="tablet-options"
          role="group"
          aria-labelledby="tablet-idle-mode"
        >
          <button
            v-for="option in idleModes"
            :key="option.value"
            type="button"
            class="tablet-option"
            :aria-pressed="prefs.idleMode === option.value"
            @click="update({ idleMode: option.value })"
          >
            {{ option.label }}
          </button>
        </div>

        <template v-if="prefs.idleMode === 'rotate'">
          <h3 id="tablet-rotate-screens">Screens in rotation</h3>
          <div
            class="tablet-options"
            role="group"
            aria-labelledby="tablet-rotate-screens"
          >
            <button
              v-for="option in rotateScreenOptions"
              :key="option.value"
              type="button"
              class="tablet-option"
              :aria-pressed="prefs.idleRotateModes.includes(option.value)"
              @click="toggleRotateMode(option.value)"
            >
              {{ option.label }}
            </button>
          </div>

          <h3 id="tablet-rotate-interval">Switch screen every</h3>
          <div
            class="tablet-options"
            role="group"
            aria-labelledby="tablet-rotate-interval"
          >
            <button
              v-for="option in rotateIntervals"
              :key="option.value"
              type="button"
              class="tablet-option"
              :aria-pressed="prefs.idleRotateSeconds === option.value"
              @click="update({ idleRotateSeconds: option.value })"
            >
              {{ option.label }}
            </button>
          </div>

          <h3 id="tablet-idle-transition">Transition</h3>
          <div
            class="tablet-options"
            role="group"
            aria-labelledby="tablet-idle-transition"
          >
            <button
              v-for="option in transitions"
              :key="option.value"
              type="button"
              class="tablet-option"
              :aria-pressed="prefs.idleTransition === option.value"
              @click="update({ idleTransition: option.value })"
            >
              {{ option.label }}
            </button>
          </div>
        </template>

        <h3 id="tablet-idle-timeout">Show the idle screen after</h3>
        <div
          class="tablet-options"
          role="group"
          aria-labelledby="tablet-idle-timeout"
        >
          <button
            v-for="option in timeouts"
            :key="option.value"
            type="button"
            class="tablet-option"
            :aria-pressed="prefs.idleTimeoutSeconds === option.value"
            @click="update({ idleTimeoutSeconds: option.value })"
          >
            {{ option.label }}
          </button>
        </div>

        <h3 id="tablet-night-mode">Night clock</h3>
        <div
          class="tablet-options"
          role="group"
          aria-labelledby="tablet-night-mode"
        >
          <button
            v-for="option in nightModes"
            :key="option.value"
            type="button"
            class="tablet-option"
            :aria-pressed="prefs.nightMode === option.value"
            @click="update({ nightMode: option.value })"
          >
            {{ option.label }}
          </button>
        </div>

        <div class="tablet-settings-foot">
          <button
            v-if="canFullscreen"
            type="button"
            class="tablet-option"
            @click="setFullscreen(!isFullscreen)"
          >
            {{ isFullscreen ? 'Leave full screen' : 'Full screen' }}
          </button>
          <button type="button" class="tablet-option" @click="exitTablet">
            Exit tablet mode
          </button>
        </div>
      </div>
    </div>
  </Teleport>
</template>

<!-- Plain CSS only, for the same older WebViews as TabletReadingDesk. -->
<style scoped>
.tablet-settings {
  position: fixed;
  top: 0;
  right: 0;
  bottom: 0;
  left: 0;
  z-index: 150;
  display: flex;
  align-items: center;
  justify-content: center;
  padding: 24px;
  box-sizing: border-box;
  background: rgba(0, 0, 0, 0.52);
}
.tablet-settings-panel {
  width: 100%;
  max-width: 820px;
  max-height: 100%;
  padding: 28px 32px 20px;
  box-sizing: border-box;
  overflow-y: auto;
  border-radius: 14px;
  outline: none;
  background: var(--bg-color);
  color: var(--contrast-text-color, var(--text-color));
  font-size: 21px;
  line-height: 1.3;
}
.tablet-settings-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
}
.tablet-settings h2 {
  margin: 0;
  font-size: 32px;
  font-weight: 600;
}
.tablet-settings h3 {
  margin: 20px 0 12px;
  font-size: 21px;
  font-weight: 600;
}
.tablet-settings-note {
  margin: 0;
  color: var(--contrast-sub-color, var(--sub-color));
}
.tablet-options,
.tablet-settings-foot {
  display: flex;
  flex-wrap: wrap;
}
.tablet-option {
  min-width: 64px;
  height: 64px;
  margin: 0 12px 12px 0;
  padding: 0 22px;
  border: 2px solid var(--contrast-border-color, var(--sub-color));
  border-radius: 10px;
  background: none;
  color: inherit;
  font: inherit;
  cursor: pointer;
  touch-action: manipulation;
}
.tablet-settings-head .tablet-option {
  margin: 0;
}
.tablet-option[aria-pressed='true'] {
  border-color: var(--contrast-main-color, var(--main-color));
  background: var(--contrast-main-color, var(--main-color));
  color: var(--contrast-inverse-color, var(--bg-color));
}
.tablet-option:focus-visible {
  outline: 3px solid var(--contrast-main-color, var(--main-color));
  outline-offset: 3px;
}
.tablet-settings-foot {
  margin-top: 12px;
  padding-top: 20px;
  border-top: 1px solid var(--contrast-border-color, var(--sub-color));
}
</style>
