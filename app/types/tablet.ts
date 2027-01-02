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

export interface TabletDevicePrefs {
  idleMode: TabletIdleMode;
  idleRotateModes: TabletStaticIdleMode[];
  idleRotateSeconds: number;
  idleTransition: TabletIdleTransition;
  idleTimeoutSeconds: number;
  nightMode: TabletNightMode;
  nightStartHour: number;
  nightEndHour: number;
}

export interface TabletDisplayUserSettings {
  shareReading: boolean;
  allowRemoteUpdates: boolean;
}
