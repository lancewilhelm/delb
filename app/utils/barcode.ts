/** Whether a barcode is an ISBN-13. Books can also carry a store's barcode. */
export function isBookBarcode(code: string) {
  return /^97[89]\d{10}$/.test(code);
}

/** How long a barcode must be out of view before it counts as a new scan. */
const GONE_MS = 1500;

/**
 * Turns what the camera sees in each frame into scans. A book held in view is
 * one scan, even if a blurred frame misses it.
 */
export function createBarcodeGate() {
  let current = '';
  let seenAt = 0;
  return (code: string | null, now: number): string | null => {
    if (code && code === current) {
      seenAt = now;
      return null;
    }
    if (!code) {
      if (now - seenAt > GONE_MS) current = '';
      return null;
    }
    current = code;
    seenAt = now;
    return code;
  };
}

/** The part of a video frame that a box shows with `object-fit: cover`. */
export function visibleFrame(
  video: { width: number; height: number },
  box: { width: number; height: number },
) {
  const scale = Math.max(box.width / video.width, box.height / video.height);
  const width = Math.round(box.width / scale);
  const height = Math.round(box.height / scale);
  return {
    x: Math.round((video.width - width) / 2),
    y: Math.round((video.height - height) / 2),
    width,
    height,
  };
}

export function cameraErrorText(error: unknown) {
  const name = (error as { name?: string } | null)?.name;
  if (name === 'NotAllowedError')
    return 'Delb is not allowed to use the camera. Allow it in your device’s settings, then try again.';
  if (name === 'NotFoundError') return 'No camera was found.';
  if (name === 'NotReadableError')
    return 'Another app is using the camera. Close it, then try again.';
  return 'The camera could not start. Try again.';
}
