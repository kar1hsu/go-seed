#!/usr/bin/env python3
"""Use isolated temporary databases; HTTP checks create and remove named fixtures."""
import subprocess
import sys

from env import environment
from http_smoke import run_http
from project import ROOT

env = environment()
args = ['go', 'test', '-race', '-count=1', '-tags=integration']
package = './services/member/internal/application/account'
if '--http' in sys.argv:
    env['MEMBER_SMOKE'] = '1'
    run_http(args, package, 'TestHTTPMember', env)
else:
    subprocess.run([*args, package, './pkg/authlimit'], cwd=ROOT, env=env, check=True)
