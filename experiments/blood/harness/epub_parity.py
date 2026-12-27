"""Compare the EPUB reports of both commands: epub_parity.py GO BLOOD WORK FILES..."""
import os
import subprocess
import sys

go, blood, work, *files = sys.argv[1:]
os.makedirs(work, exist_ok=True)
same = differ = refused = 0
for path in files:
    out = []
    for name, binary in (("go", go), ("blood", blood)):
        target = os.path.join(work, name)
        done = subprocess.run([binary, "out", "epub", path, target], capture_output=True, text=True)
        out.append(open(target, "rb").read() if done.returncode == 0 else b"error: crash " + done.stderr.encode())
    name = os.path.basename(path)
    failed = [o.startswith(b"error: ") for o in out]
    if all(failed):
        refused += 1
        print(f"both refuse  {name}: {out[0][7:90].decode(errors='replace')} | {out[1][7:90].decode(errors='replace')}")
    elif out[0] == out[1]:
        same += 1
    else:
        differ += 1
        print(f"DIFFERENT    {name}\n  go:    {out[0][:300]!r}\n  blood: {out[1][:300]!r}")
print(f"{same} identical, {refused} refused by both, {differ} different")
