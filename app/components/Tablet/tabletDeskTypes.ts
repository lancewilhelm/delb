export type TabletBookStatus =
  'to-be-read' | 'reading' | 'finished' | 'dnf' | '';

export type TabletBook = {
  id: string;
  title: string;
  authors: string[];
  pageCount: number | null;
  hasCover: boolean;
  coverUpdatedAt: string | null;
  status: TabletBookStatus;
  progressPercent: number | null;
  progressPage: number | null;
  /** Delb's half-star scale: 1 to 10, or null without a rating. */
  rating: number | null;
  tbrRank: number | null;
  coverColor: string;
  coverTextColor: string;
};

export type TabletReader = {
  userId: string;
  name: string;
  isSelf: boolean;
  canUpdate: boolean;
  reading: TabletBook[];
  queue: TabletBook[];
  finishedCount: number;
};

export type TabletState = { readers: TabletReader[] };

export type TabletIdleMode =
  'scrolling-color' | 'scrolling-mixed' | 'cover-frame';
export type TabletNightMode = 'auto' | 'on' | 'off';

export type TabletDevicePrefs = {
  idleMode: TabletIdleMode;
  /** Zero keeps the desk on screen. */
  idleTimeoutSeconds: number;
  nightMode: TabletNightMode;
  nightStartHour: number;
  nightEndHour: number;
};
