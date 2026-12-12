import { spawnSync } from 'node:child_process';

// Test helpers are only called from _test.go files, which deadcode does not treat as roots.
const allowed = ['internal/testfixture/', 'internal/kindle/googletest/'];

const result = spawnSync(
  'go',
  ['run', 'golang.org/x/tools/cmd/deadcode@v0.38.0', './...'],
  {
    encoding: 'utf8',
    stdio: ['ignore', 'pipe', 'inherit'],
  },
);
if (result.error) throw result.error;
if (result.status !== 0) process.exit(result.status ?? 1);

const hits = result.stdout
  .split('\n')
  .filter((line) => line.trim() !== '')
  .filter((line) => !allowed.some((prefix) => line.startsWith(prefix)));

if (hits.length > 0) {
  console.error(`Unreachable Go functions (${hits.length}):`);
  for (const hit of hits) console.error(`  ${hit}`);
  process.exit(1);
}
console.log('No unreachable Go functions outside test helpers.');
