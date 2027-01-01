export type HealthMode = 'quick' | 'deep';
export type HealthStatus = 'ok' | 'warn' | 'error';

export type HealthCheckResult = {
  id: string;
  name: string;
  status: HealthStatus;
  message: string;
  howToFix?: string;
  meta?: Record<string, unknown>;
  sample?: Array<Record<string, unknown>>;
};

export type HealthReport = {
  mode: HealthMode;
  startedAt: string;
  finishedAt: string;
  overall: HealthStatus;
  results: HealthCheckResult[];
  incomplete: boolean;
  /** Opaque position to send back to continue the scan. */
  nextCursor: Record<string, unknown> | null;
};

function scanProgress(check: HealthCheckResult) {
  const { checked, total, incomplete } = check.meta ?? {};
  if (typeof checked !== 'number' || typeof total !== 'number') return null;
  return { checked, total, incomplete: incomplete === true };
}

/** Lists the progress of each check that has not inspected everything. */
export function incompleteHealthChecks(report: HealthReport) {
  return report.results.flatMap((check) => {
    const progress = scanProgress(check);
    if (!progress?.incomplete) return [];
    const { checked, total } = progress;
    return [{ id: check.id, name: check.name, checked, total }];
  });
}

/**
 * Combines a resumed report with the report it continues. The server returns
 * cumulative statuses, messages, and counts, but each resumable check samples
 * only its latest pass. The other checks run in full every time.
 */
export function mergeHealthReports(
  previous: HealthReport,
  next: HealthReport,
): HealthReport {
  const earlier = new Map(previous.results.map((check) => [check.id, check]));
  return {
    ...next,
    startedAt: previous.startedAt,
    results: next.results.map((check) =>
      scanProgress(check)
        ? {
            ...check,
            sample: [
              ...(earlier.get(check.id)?.sample ?? []),
              ...(check.sample ?? []),
            ],
          }
        : check,
    ),
  };
}
