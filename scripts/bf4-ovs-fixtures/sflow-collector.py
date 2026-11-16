# SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
# SPDX-License-Identifier: MIT
"""Run the native collector on its owner and stop only that collector instance."""
from pathlib import Path
import json
import os
import re
import signal
import subprocess
import sys


def start_time(pid):
    # comm may contain spaces or closing parentheses.
    return Path(f'/proc/{pid}/stat').read_text().rsplit(')', 1)[1].split()[19]


def main():
    mode, token, *args = sys.argv[1:]
    if not re.fullmatch(r'[a-f0-9-]{36}', token):
        raise ValueError('invalid collector instance token')
    root = Path('/run/bf4-fixture-collectors')
    root.mkdir(mode=0o700, exist_ok=True)
    path = root / token
    if mode == 'stop':
        try:
            row = json.loads(path.read_text())
            if start_time(row['pid']) == row['start_time']:
                os.kill(row['pid'], signal.SIGTERM)
        except FileNotFoundError:
            pass
        return 0
    if mode != 'run':
        raise ValueError('invalid collector operation')
    child = None
    stopping = False

    def stop(signum, frame):
        nonlocal stopping
        stopping = True
        if child is not None:
            raise InterruptedError

    signal.signal(signal.SIGTERM, stop)
    signal.signal(signal.SIGINT, stop)
    with path.open('x') as f:
        json.dump({'pid': os.getpid(), 'start_time': start_time(os.getpid())}, f)
    try:
        child = subprocess.Popen(['/usr/local/bin/sflowtool', *args])
        if stopping:
            return 143
        return child.wait()
    except InterruptedError:
        return 143
    finally:
        signal.signal(signal.SIGTERM, signal.SIG_IGN)
        signal.signal(signal.SIGINT, signal.SIG_IGN)
        if child is not None and child.poll() is None:
            child.terminate()
            try:
                child.wait(timeout=3)
            except subprocess.TimeoutExpired:
                child.kill()
                child.wait()
        path.unlink(missing_ok=True)


if __name__ == '__main__':
    sys.exit(main())
