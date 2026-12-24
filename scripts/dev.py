#!/usr/bin/env python3
"""Run built services and Vite, terminating only our own process groups."""
import os
from pathlib import Path
import signal
import subprocess
import sys
import time
from env import SERVICE_CONFIGS, environment, service_environment

root = Path(__file__).resolve().parents[1]
os.chdir(root)
env = environment()
children = []

def interrupted(signum, _):
    raise KeyboardInterrupt

signal.signal(signal.SIGTERM, interrupted)
signal.signal(signal.SIGINT, interrupted)
try:
    commands = [
        ['bin/' + name, '-f', SERVICE_CONFIGS[name]]
        for name in ('worker', 'scheduler', 'system-rpc', 'member-rpc', 'admin-api', 'app-api')
    ]
    commands.append(['pnpm', '--dir', 'web/admin', 'dev'])
    for command in commands:
        service = Path(command[0]).name if command[0].startswith('bin/') else 'web'
        children.append(subprocess.Popen(command, env=service_environment(env, service), start_new_session=True))
    base = env['ADMIN_WEB_PATH'].rstrip('/') + '/'
    print(f"Admin: http://127.0.0.1:{env['WEB_PORT']}{base} (Ctrl+C stops all child processes)", flush=True)
    while True:
        for child in children:
            if child.poll() is not None:
                raise RuntimeError(f'Process exited with status {child.returncode}')
        time.sleep(.25)
except KeyboardInterrupt:
    pass
except Exception as error:
    print(error, file=sys.stderr)
    sys.exit(1)
finally:
    for child in children:
        if child.poll() is None:
            os.killpg(child.pid, signal.SIGTERM)
    for child in children:
        try:
            child.wait(timeout=12)
        except subprocess.TimeoutExpired:
            os.killpg(child.pid, signal.SIGKILL)
            child.wait()
