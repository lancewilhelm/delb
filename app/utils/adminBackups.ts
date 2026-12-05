export type BackupFrequency = 'daily' | 'weekly' | 'interval';

export interface BackupSettings {
  enabled: boolean;
  frequency: BackupFrequency;
  timeOfDay: string;
  weekday: number;
  intervalHours: number;
  timeZone: string;
  directory: string;
  keep: number;
}

export interface BackupRun {
  id: number;
  trigger: 'scheduled' | 'manual';
  status: 'succeeded' | 'failed';
  startedAt: string;
  finishedAt: string;
  fileName?: string;
  sizeBytes?: number;
  error?: string;
}

export interface BackupFile {
  name: string;
  sizeBytes: number;
  createdAt: string;
}

export interface BackupStatus {
  available: boolean;
  settings: BackupSettings;
  defaultDirectory: string;
  directory: string;
  insideDataFolder: boolean;
  running: boolean;
  nextRunAt: string | null;
  lastRun: BackupRun | null;
  lastSuccess: BackupRun | null;
  backups: BackupFile[];
  backupsError?: string;
}

export const backupFrequencies = [
  { value: 'daily', label: 'Daily' },
  { value: 'weekly', label: 'Weekly' },
  { value: 'interval', label: 'Every few hours' },
] as const satisfies readonly { value: BackupFrequency; label: string }[];

export const weekdays = [
  'Sunday',
  'Monday',
  'Tuesday',
  'Wednesday',
  'Thursday',
  'Friday',
  'Saturday',
] as const;

/** The IANA time zones that this browser knows, with the current one included. */
export function timeZoneOptions(current: string): string[] {
  let zones: string[] = [];
  try {
    zones = Intl.supportedValuesOf('timeZone');
  } catch {
    zones = [];
  }
  const all = new Set(['UTC', ...zones]);
  if (current) all.add(current);
  return [...all].sort((a, b) =>
    a === 'UTC' ? -1 : b === 'UTC' ? 1 : a.localeCompare(b),
  );
}

/** The browser's own time zone, as a default for a new schedule. */
export function browserTimeZone(): string {
  try {
    return Intl.DateTimeFormat().resolvedOptions().timeZone || 'UTC';
  } catch {
    return 'UTC';
  }
}

export function sameSettings(a: BackupSettings, b: BackupSettings): boolean {
  return (
    a.enabled === b.enabled &&
    a.frequency === b.frequency &&
    a.timeOfDay === b.timeOfDay &&
    a.weekday === b.weekday &&
    a.intervalHours === b.intervalHours &&
    a.timeZone === b.timeZone &&
    a.directory.trim() === b.directory.trim() &&
    a.keep === b.keep
  );
}

/** A short sentence such as "Every Monday at 04:15 (Europe/Berlin)". */
export function describeSchedule(s: BackupSettings): string {
  switch (s.frequency) {
    case 'interval':
      return s.intervalHours === 1
        ? 'Every hour'
        : `Every ${s.intervalHours} hours`;
    case 'weekly':
      return `Every ${weekdays[s.weekday] ?? 'week'} at ${s.timeOfDay} (${s.timeZone})`;
    default:
      return `Every day at ${s.timeOfDay} (${s.timeZone})`;
  }
}

/** Formats a backup time in the schedule's time zone. */
export function formatBackupTime(iso: string, timeZone: string): string {
  const date = new Date(iso);
  if (Number.isNaN(date.getTime())) return iso;
  try {
    return new Intl.DateTimeFormat(undefined, {
      year: 'numeric',
      month: 'short',
      day: 'numeric',
      hour: 'numeric',
      minute: '2-digit',
      timeZone,
      timeZoneName: 'short',
    }).format(date);
  } catch {
    return date.toISOString();
  }
}
