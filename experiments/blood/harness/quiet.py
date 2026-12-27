"""Wait until the machine is mostly idle, and report how idle it was."""
import re
import subprocess
import sys
import time


def idle_percent():
    if sys.platform != "darwin":
        return None
    text = subprocess.run(["top", "-l", "2", "-n", "0", "-s", "1"], capture_output=True, text=True).stdout
    return float(re.findall(r"([\d.]+)% idle", text)[-1])


def wait(minimum=80.0, limit=20):
    """Return the idle percentage; after `limit` seconds, return whatever it is."""
    start = time.time()
    while True:
        idle = idle_percent()
        if idle is None or idle >= minimum or time.time() - start > limit:
            return idle
        time.sleep(1)
