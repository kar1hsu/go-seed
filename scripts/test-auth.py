#!/usr/bin/env python3
"""Use disposable schemas for auth tests and named fixtures for live HTTP smoke."""
import subprocess
import sys

from env import environment
from http_smoke import run_http
from project import ROOT

env = environment()
args = ['go', 'test', '-race', '-count=1', '-tags=integration']
package = './services/system/internal/application/auth'
if '--http' in sys.argv:
    env['AUTH_SMOKE_URL'] = env.get('AUTH_SMOKE_URL') or f"http://127.0.0.1:{env['ADMIN_API_PORT']}"
    run_http(args, package, 'TestHTTPAuthLifecycle', env)
else:
    subprocess.run([*args, package, './pkg/dbx'], cwd=ROOT, env=env, check=True)
