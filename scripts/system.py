#!/usr/bin/env python3
"""Execute domain commands with the same local settings as make dev."""
from pathlib import Path
import subprocess
import sys
from env import COMPOSE, LEGACY_SETTINGS, environment, service_environment

root = Path(__file__).resolve().parents[1]
env = environment()
args = sys.argv[1:]
# Only the one-time system migration imports limits from pre-upgrade files.
extra = ['ADMIN_BOOTSTRAP_PASSWORD'] if 'bootstrap' in args else []
if 'migrate' in args:
    extra = [k for k in LEGACY_SETTINGS if k in env]
if args and args[0] == '--compose':
    args = args[1:]
    command = [*COMPOSE, 'run','--rm','--no-deps','-e','ADMIN_TOKEN_PUBLIC_KEY=','-e','ADMIN_TOKEN_PRIVATE_KEY=','-e','ADMIN_REFRESH_KEY=','--entrypoint','/app/systemctl','system-rpc']
    for key in extra:
        command[command.index('--entrypoint'):command.index('--entrypoint')] = ['-e', key]
else:
    command = ['go','run','./services/system/cmd/system']
    env = service_environment(env, 'system-command', extra)
subprocess.run(command + ['-f','services/system/rpc/etc/system.yaml'] + args, cwd=root, env=env, check=True)
