export type TabletBookStatus =
  'to-be-read' | 'reading' | 'finished' | 'dnf' | '';

export interface TabletBook {
  id: string;
  title: string;
  authors: string[];
  pageCount: number | null;
  hasCover: boolean;
  coverUpdatedAt: string | null;
  status: TabletBookStatus;
  progressPercent: number | null;
  progressPage: number | null;
  rating: number | null;
  tbrRank: number | null;
  coverColor: string;
  coverTextColor: string;
  /** The history entry that an update saved. Only update responses have it. */
  progressLogId?: string;
}

export interface TabletReader {
  userId: string;
  name: string;
  isSelf: boolean;
  canUpdate: boolean;
  reading: TabletBook[];
  queue: TabletBook[];
  finishedCount: number;
}

export interface TabletState {
  selfUserId: string;
  readers: TabletReader[];
}

export interface TabletCoverItem {
  id: string;
  title: string;
  authors: string[];
  hasCover: boolean;
  coverUpdatedAt: string | null;
  coverColor: string;
  hue: number;
  saturation: number;
  lightness: number;
  isNeutral: boolean;
}

export type TabletStaticIdleMode =
  'scrolling-color' | 'scrolling-mixed' | 'cover-frame';

export type TabletIdleMode = TabletStaticIdleMode | 'rotate';

export type TabletIdleTransition = 'fade' | 'cut';

export type TabletNightMode = 'auto' | 'on' | 'off';

/** `user` is the front camera and `environment` is the back camera. */
export type TabletScanCamera = 'user' | 'environment';

export type TabletNightScreen = 'clock' | 'tide' | 'bedside' | 'lamplight';

export interface TabletDevicePrefs {
  /** A preset theme for this device, or `null` for the account's theme. */
  theme: string | null;
  idleMode: TabletIdleMode;
  idleRotateModes: TabletStaticIdleMode[];
  idleRotateSeconds: number;
  idleTransition: TabletIdleTransition;
  idleTimeoutSeconds: number;
  nightMode: TabletNightMode;
  nightScreen: TabletNightScreen;
  nightStartHour: number;
  nightEndHour: number;
  scanCamera: TabletScanCamera;
}

export interface TabletDisplayUserSettings {
  shareReading: boolean;
  allowRemoteUpdates: boolean;
}
