"""Compare the answers of several servers: api_parity.py DATABASE GO_API_BINARY NAME=COMMAND...

The first command is the reference. It walks every page of both accounts and
tries limits, cursors and cookies that are valid or not.
"""
import base64
import json
import os
import shutil
import subprocess
import sys
import tempfile
import time
import urllib.error
import urllib.request

database, go_api, *specs = sys.argv[1:]
folder = tempfile.mkdtemp()
servers = []
for i, spec in enumerate(specs):
    name, command = spec.split("=", 1)
    db = os.path.join(folder, f"{i}.db")
    shutil.copy(database, db)
    port = 4640 + i
    servers.append((name, port, subprocess.Popen([p.format(db=db, port=port) for p in command.split()], stderr=subprocess.DEVNULL)))
time.sleep(1)


def get(port, path, cookie):
    request = urllib.request.Request(f"http://127.0.0.1:{port}/api/books{path}", headers={"Cookie": cookie} if cookie else {})
    try:
        with urllib.request.urlopen(request, timeout=20) as r:
            return r.status, r.headers["Content-Type"], r.read()
    except urllib.error.HTTPError as e:
        return e.code, e.headers["Content-Type"], e.read()


def cookie(token):
    return subprocess.run([go_api, "cookie", token], capture_output=True, text=True, check=True).stdout.strip()


def encode(value):
    return base64.urlsafe_b64encode(json.dumps(value).encode()).decode().rstrip("=")


checked, wrong = {name: 0 for name, *_ in servers}, []


def compare(path, header, label):
    want = get(servers[0][1], path, header)
    for name, port, _ in servers[1:]:
        checked[name] += 1
        if get(port, path, header) != want:
            wrong.append((name, label, path[:80]))
    return want


try:
    for user in ("owner", "member"):
        c = cookie(f"token-{user}")
        for q in ("", "?limit=1", "?limit=0", "?limit=-5", "?limit=200", "?limit=999", "?limit=abc", "?limit=", "?cursor=", "?cursor=%%%", "?cursor=bm90IGpzb24",
                  "?cursor=" + encode({"v": "not a date", "id": "x"}), "?cursor=" + encode({"v": "2023-11-15T05:09:17.000Z", "id": ""}),
                  "?cursor=" + encode({"v": "2023-11-15T05:09:17+01:00", "id": "book-000100"}), "?cursor=" + encode({"v": "1999-01-01T00:00:00.000Z", "id": "a"})):
            compare(q, c, user)
        cursor, pages = "", 0
        while cursor is not None and pages < 60:
            status, _, body = compare(f"?limit=37{'&cursor=' + cursor if cursor else ''}", c, f"{user} page {pages}")
            cursor, pages = json.loads(body)["data"]["nextCursor"], pages + 1
    good = cookie("token-owner")
    for label, header in {"no cookie": None, "unknown session": cookie("token-nobody"), "other cookie": "a=b",
                          "two cookies": "a=b; " + good, "wrong signature": good[:-8] + "AAAAAAA" + good[-1:]}.items():
        compare("?limit=2", header, label)
finally:
    for *_, process in servers:
        process.terminate()
        process.wait()
    shutil.rmtree(folder)
print("requests compared:", checked)
for w in wrong:
    print("DIFFERENT", *w)
