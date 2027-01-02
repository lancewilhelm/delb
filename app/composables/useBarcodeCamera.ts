import { useDocumentVisibility } from '@vueuse/core';
import { onBeforeUnmount, ref, watch, type Ref } from 'vue';
import {
  cameraErrorText,
  createBarcodeGate,
  isBookBarcode,
  visibleFrame,
} from '~/utils/barcode';

const FRAME_MS = 100;
/** iOS can freeze the picture of a Home Screen app without an error. */
const FROZEN_MS = 4000;

// The reader is a 1 MB WebAssembly file, so it loads with the first use.
async function loadReader() {
  const [{ prepareZXingModule, readBarcodes }, wasm] = await Promise.all([
    import('zxing-wasm/reader'),
    import('zxing-wasm/reader/zxing_reader.wasm?url'),
  ]);
  await prepareZXingModule({
    overrides: { locateFile: () => wasm.default },
    fireImmediately: true,
  });
  return async (image: ImageData) =>
    (await readBarcodes(image, { formats: ['EAN13'] })).map((r) => r.text);
}

/** Reads book barcodes from a camera while `active` is true. */
export function useBarcodeCamera(
  video: Ref<HTMLVideoElement | null>,
  active: () => boolean,
  onScan: (isbn: string) => void,
  /** `user` is the front camera and `environment` is the back camera. */
  facing: () => 'user' | 'environment' = () => 'environment',
) {
  const state = ref<'off' | 'starting' | 'on'>('off');
  const error = ref('');
  /** The barcode in view belongs to a shop, not to an ISBN. */
  const notABook = ref(false);
  const visibility = useDocumentVisibility();
  /** Whether to turn the camera on again after a pause. */
  let wanted = false;
  let session = 0;
  let stream: MediaStream | null = null;

  function release() {
    session += 1;
    stream?.getTracks().forEach((track) => track.stop());
    stream = null;
    if (video.value) video.value.srcObject = null;
    state.value = 'off';
    notABook.value = false;
  }

  function fail(message: string) {
    wanted = false;
    release();
    error.value = message;
  }

  async function start() {
    release();
    wanted = true;
    error.value = '';
    if (!navigator.mediaDevices?.getUserMedia) {
      fail('The camera works only when you open Delb over HTTPS.');
      return;
    }
    const current = session;
    state.value = 'starting';
    try {
      const reader = loadReader();
      // Awaited after the camera; a failure before that is not unhandled.
      reader.catch(() => undefined);
      const opened = await navigator.mediaDevices.getUserMedia({
        audio: false,
        video: {
          facingMode: { ideal: facing() },
          width: { ideal: 1920 },
          height: { ideal: 1080 },
        },
      });
      if (current !== session || !video.value) {
        opened.getTracks().forEach((track) => track.stop());
        return;
      }
      stream = opened;
      video.value.srcObject = opened;
      await video.value.play();
      const read = await reader;
      if (current !== session) return;
      state.value = 'on';
      await readFrames(current, video.value, read);
    } catch (cause) {
      if (current === session) fail(cameraErrorText(cause));
    }
  }

  async function readFrames(
    current: number,
    element: HTMLVideoElement,
    read: (image: ImageData) => Promise<string[]>,
  ) {
    const canvas = document.createElement('canvas');
    const context = canvas.getContext('2d', { willReadFrequently: true });
    if (!context) throw new Error('No canvas');
    const gate = createBarcodeGate();
    let lastTime = -1;
    let movedAt = performance.now();
    while (current === session) {
      const now = performance.now();
      if (element.currentTime !== lastTime) {
        lastTime = element.currentTime;
        movedAt = now;
        const frame = visibleFrame(
          { width: element.videoWidth, height: element.videoHeight },
          { width: element.clientWidth, height: element.clientHeight },
        );
        if (frame.width > 0 && frame.height > 0) {
          canvas.width = frame.width;
          canvas.height = frame.height;
          context.drawImage(
            element,
            frame.x,
            frame.y,
            frame.width,
            frame.height,
            0,
            0,
            frame.width,
            frame.height,
          );
          const codes = await read(
            context.getImageData(0, 0, frame.width, frame.height),
          );
          if (current !== session) return;
          const book = codes.find(isBookBarcode) ?? null;
          notABook.value = !book && codes.length > 0;
          const scanned = gate(book, now);
          if (scanned) onScan(scanned);
        }
      } else if (now - movedAt > FROZEN_MS) {
        fail('The camera stopped. Start it again.');
        return;
      }
      await new Promise((resolve) => setTimeout(resolve, FRAME_MS));
    }
  }

  // The camera goes off with the tab or the app, and comes back with them.
  watch([active, visibility], ([isActive, visible]) => {
    if (!isActive || visible === 'hidden') release();
    else if (wanted && state.value === 'off') void start();
  });
  onBeforeUnmount(release);

  return { state, error, notABook, start };
}
