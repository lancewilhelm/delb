"""Compare commands on the same files.

bench.py OUT.json OP RUNS[xROUNDS] go=BIN blood=BIN -- FILE...

In-process times come from each command's own clock, after a discarded warm-up run. The commands
alternate between rounds. Peak memory and CPU time come from a fresh process that does the work once.
"""
import json
import os
import statistics
import subprocess
import sys
import time

import quiet

out_path, op, runs = sys.argv[1:4]
split = sys.argv.index("--")
bins = dict(a.split("=", 1) for a in sys.argv[4:split])
files = sys.argv[split + 1:]
n, rounds = (int(x) for x in (runs.split("x") if "x" in runs else (runs, "3")))


def once(cmd):
    start = time.perf_counter()
    pid = os.posix_spawn(cmd[0], cmd, os.environ, file_actions=[(os.POSIX_SPAWN_OPEN, 1, os.devnull, os.O_WRONLY, 0)])
    _, status, ru = os.wait4(pid, 0)
    wall = time.perf_counter() - start
    if status:
        raise SystemExit(f"failed: {cmd}")
    rss = ru.ru_maxrss if sys.platform == "darwin" else ru.ru_maxrss * 1024
    return wall * 1000, (ru.ru_utime + ru.ru_stime) * 1000, rss / 1e6


def summary(xs):
    xs = sorted(xs)
    q = statistics.quantiles(xs, n=4) if len(xs) > 3 else [xs[0], 0, xs[-1]]
    return {"median": statistics.median(xs), "iqr": q[2] - q[0], "min": xs[0], "max": xs[-1], "n": len(xs)}


idle = quiet.wait()
result = {"op": op, "idle_percent_before": idle, "files": {}}
print(f"machine idle before the run: {idle}%")
for path in files:
    times = {name: [] for name in bins}
    procs = {name: [] for name in bins}
    for r in range(rounds):
        order = list(bins) if r % 2 == 0 else list(bins)[::-1]
        for name in order:
            text = subprocess.run([bins[name], "time", op, str(n), path], check=True, capture_output=True, text=True).stdout
            times[name] += [int(line.split("\t")[1]) / 1e6 for line in text.splitlines()]
            # "resize" and "encode" have untimed setup, so a whole process says nothing about them.
            if op not in ("resize", "encode"):
                procs[name] += [once([bins[name], "out", op, path, out_path + ".out"]) for _ in range(3)]
    row = {}
    for name in bins:
        row[name] = {"ms": summary(times[name])}
        for i, key in enumerate(("process_ms", "cpu_ms", "peak_mb") if procs[name] else ()):
            row[name][key] = summary([p[i] for p in procs[name]])
    result["files"][os.path.basename(path)] = row
    cells = "  ".join(f"{name}: {row[name]['ms']['median']:.3f}ms ±{row[name]['ms']['iqr']:.3f}" +
                      (f" cpu {row[name]['cpu_ms']['median']:.1f} rss {row[name]['peak_mb']['median']:.1f}MB" if procs[name] else "") for name in bins)
    print(f"{op:13} {os.path.basename(path):32} {cells}", flush=True)
if os.path.exists(out_path + ".out"):
    os.remove(out_path + ".out")
json.dump(result, open(out_path, "w"), indent=1)
