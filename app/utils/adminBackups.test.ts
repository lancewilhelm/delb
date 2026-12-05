import test from 'node:test';
import assert from 'node:assert/strict';
import {
  type BackupSettings,
  describeSchedule,
  formatBackupTime,
  sameSettings,
  timeZoneOptions,
} from './adminBackups.ts';

const base: BackupSettings = {
  enabled: true,
  frequency: 'daily',
  timeOfDay: '03:00',
  weekday: 0,
  intervalHours: 24,
  timeZone: 'UTC',
  directory: '',
  keep: 7,
};

test('describeSchedule names each kind of schedule', () => {
  assert.equal(describeSchedule(base), 'Every day at 03:00 (UTC)');
  assert.equal(
    describeSchedule({
      ...base,
      frequency: 'weekly',
      weekday: 1,
      timeOfDay: '04:15',
      timeZone: 'Europe/Berlin',
    }),
    'Every Monday at 04:15 (Europe/Berlin)',
  );
  assert.equal(
    describeSchedule({ ...base, frequency: 'interval', intervalHours: 6 }),
    'Every 6 hours',
  );
  assert.equal(
    describeSchedule({ ...base, frequency: 'interval', intervalHours: 1 }),
    'Every hour',
  );
});

test('sameSettings ignores surrounding spaces in the folder', () => {
  assert.ok(sameSettings(base, { ...base, directory: '  ' }));
  assert.ok(!sameSettings(base, { ...base, keep: 8 }));
  assert.ok(!sameSettings(base, { ...base, directory: '/backups' }));
});

test('timeZoneOptions lists UTC first and keeps the saved zone', () => {
  const zones = timeZoneOptions('Etc/GMT+5');
  assert.equal(zones[0], 'UTC');
  assert.ok(zones.includes('Etc/GMT+5'));
  assert.equal(new Set(zones).size, zones.length);
});

test('formatBackupTime uses the schedule time zone', () => {
  const text = formatBackupTime('2026-12-05T03:00:00Z', 'Asia/Tokyo');
  assert.match(text, /12:00|12\.00/);
  assert.equal(formatBackupTime('not a date', 'UTC'), 'not a date');
});
