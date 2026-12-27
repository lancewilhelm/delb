"""Baseline other read endpoints of the shipped server: endpoints.py OUT.json DB GO_API DELB [PATH...]

{book} in a path is replaced by the ID of a book in the library. One owner client, one request at a time.
"""
import json
import os
import shutil
import sqlite3
import statistics
import subprocess
import sys
import tempfile
import time
import urllib.request

import quiet

out, database, go_api, delb, *paths = sys.argv[1:]
cookie = subprocess.run([go_api, "cookie", "token-owner"], capture_output=True, text=True, check=True).stdout.strip()
base = "http://127.0.0.1:4630"
quiet.wait()
result = {}
with tempfile.TemporaryDirectory() as folder:
    db = os.path.join(folder, "library.db")
    shutil.copy(database, db)
    book = sqlite3.connect(db).execute("SELECT id FROM books ORDER BY id LIMIT 1 OFFSET 100").fetchone()[0]
    env = os.environ | {"DATABASE_URL": f"file:{db}", "HOST": "127.0.0.1", "PORT": "4630", "NODE_ENV": "production",
                        "BETTER_AUTH_SECRET": "blood-experiment-test-secret-0000", "BETTER_AUTH_URL": base, "TRUSTED_ORIGINS": base}
    server = subprocess.Popen([delb], cwd=folder, env=env, stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)
    try:
        for path in paths:
            request = urllib.request.Request(base + path.replace("{book}", book), headers={"Cookie": cookie})
            times = []
            for i in range(110):
                for _ in range(500):
                    begin = time.perf_counter()
                    try:
                        with urllib.request.urlopen(request, timeout=10) as reply:
                            body = reply.read()
                        break
                    except urllib.error.HTTPError as error:
                        raise SystemExit(f"{path}: {error.code}")
                    except OSError:
                        time.sleep(0.01)
                times.append((time.perf_counter() - begin) * 1000)
            times = sorted(times[10:])
            result[path] = {"median_ms": statistics.median(times), "p95_ms": times[94], "bytes": len(body)}
            print(f"{path:44} {result[path]['median_ms']:7.2f} ms  p95 {times[94]:7.2f}  {len(body)} B", flush=True)
    finally:
        server.terminate()
        server.wait()
json.dump(result, open(out, "w"), indent=1)
