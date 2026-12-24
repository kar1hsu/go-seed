#!/usr/bin/env python3
"""RBAC tests use temporary databases; HTTP checks use uniquely named fixture records."""
import subprocess
import sys

from env import environment
from http_smoke import run_http
from project import ROOT

env = environment()
# The integration suite provisions many accounts with the real password cost.
# Allow slower development machines to finish without disabling race detection.
args = ['go', 'test', '-race', '-count=1', '-tags=integration', '-timeout=20m']
package = './services/system/internal/application/management'
if '--http' in sys.argv:
    env['RBAC_SMOKE_URL'] = env.get('RBAC_SMOKE_URL') or f"http://127.0.0.1:{env['ADMIN_API_PORT']}"
    run_http(args, package, 'TestHTTPManagement', env)
else:
    subprocess.run([*args, package, './services/worker/...', './services/scheduler/...',
                    './services/internal/jobs', './services/system/jobs', './pkg/taskx'], cwd=ROOT, env=env, check=True)
