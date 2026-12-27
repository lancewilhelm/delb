"""Compare book-list servers over HTTP.

api_bench.py OUT.json DATABASE GO_API_BINARY NAME=COMMAND...

In COMMAND, {db} and {port} are replaced. The name `delb` runs the shipped
server, which takes its settings from the environment. Servers run one at a
time, and their order rotates between rounds.
"""
import json
import os
import shutil
import statistics
import subprocess
import sys
import tempfile
import time
import urllib.request

import quiet

out, database, go_api, *specs = sys.argv[1:]
servers = dict(s.split("=", 1) for s in specs)
CLIENTS, ROUNDS, SECONDS = (1, 4, 16, 64), 3, 1.2
PORT = 4620
users = ("owner", "member")
cookies = {u: subprocess.run([go_api, "cookie", f"token-{u}"], capture_output=True, text=True, check=True).stdout.strip() for u in users}
url = f"http://127.0.0.1:{PORT}/api/books"


def rss(pid):
    return int(subprocess.run(["ps", "-o", "rss=", "-p", str(pid)], capture_output=True, text=True).stdout) / 1024


def cpu(pid):
    parts = subprocess.run(["ps", "-o", "time=", "-p", str(pid)], capture_output=True, text=True).stdout.strip().split(":")
    return sum(float(p) * 60 ** i for i, p in enumerate(reversed(parts)))


def start(command, folder):
    db = os.path.join(folder, "library.db")
    shutil.copy(database, db)
    env = os.environ | {
        "DATABASE_URL": f"file:{db}", "HOST": "127.0.0.1", "PORT": str(PORT), "NODE_ENV": "production",
        "BETTER_AUTH_SECRET": "blood-experiment-test-secret-0000",
        "BETTER_AUTH_URL": f"http://127.0.0.1:{PORT}", "TRUSTED_ORIGINS": f"http://127.0.0.1:{PORT}"}
    begin = time.perf_counter()
    process = subprocess.Popen([p.format(db=db, port=PORT) for p in command.split()], cwd=folder, env=env,
                               stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)
    request = urllib.request.Request(url + "?limit=1", headers={"Cookie": cookies["owner"]})
    while True:
        try:
            urllib.request.urlopen(request, timeout=5).read()
            return process, (time.perf_counter() - begin) * 1000
        except OSError:
            if process.poll() is not None or time.perf_counter() - begin > 20:
                process.kill()
                raise SystemExit(f"{command} did not start")
            time.sleep(0.002)


quiet.wait()
rows = {name: {"startup_ms": [], "idle_mb": [], "loaded_mb": [], "load": {}} for name in servers}
names = list(servers)
for i in range(ROUNDS):
    for name in names[i % len(names):] + names[: i % len(names)]:
        with tempfile.TemporaryDirectory() as folder:
            process, startup = start(servers[name], folder)
            row = rows[name]
            row["startup_ms"].append(startup)
            time.sleep(0.5)
            row["idle_mb"].append(rss(process.pid))
            for user in users:
                for clients in CLIENTS:
                    before = cpu(process.pid)
                    done = subprocess.run([go_api, "load", url, cookies[user], str(clients), str(SECONDS)], capture_output=True, text=True)
                    if done.returncode:
                        raise SystemExit(f"{name}: {done.stderr}")
                    rps, p50, p95, p99, failed, size = map(float, done.stdout.split())
                    cost = (cpu(process.pid) - before) * 1000 / (rps * SECONDS)
                    row["load"].setdefault(f"{user}/{clients}", []).append([rps, p50, p95, p99, failed, size, cost])
            row["loaded_mb"].append(rss(process.pid))
            process.terminate()
            process.wait()
for name, row in rows.items():
    med = statistics.median
    print(f"{name}: start {med(row['startup_ms']):.0f} ms, idle {med(row['idle_mb']):.0f} MB, after load {max(row['loaded_mb']):.0f} MB")
    for key, runs in row["load"].items():
        c = [med(x) for x in zip(*runs)]
        spread = (max(r[0] for r in runs) - min(r[0] for r in runs)) / c[0] * 100
        print(f"  {key:<10} {c[0]:8.0f} req/s (range {spread:3.0f}%)  p50 {c[1]:7.2f}  p95 {c[2]:7.2f}  p99 {c[3]:7.2f} ms  cpu {c[6]:6.2f} ms/req  failed {sum(r[4] for r in runs):.0f}  {c[5]:.0f} B")
with open(out, "w") as f:
    json.dump(rows, f, indent=1)
