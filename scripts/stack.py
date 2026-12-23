"""Reconcile the optional Compose profile and the services exporting to it."""
import argparse
import os
from pathlib import Path
import subprocess

from compose import checked, docker_env, project_lock
from env import environment, prepare_logs
from project import compose_name

ROOT = Path(__file__).resolve().parents[1]
OBSERVABILITY = ['alloy', 'grafana', 'loki', 'tempo']
TRACED = ['system-rpc', 'member-rpc', 'admin-api', 'app-api']


def apply(settings, base, disable=False):
    flag = settings['GRAFANA_ENABLED'].lower()
    if flag not in ('true', 'false'):
        raise SystemExit('GRAFANA_ENABLED must be true or false')
    enabled = flag == 'true' and not disable
    endpoint = settings['COMPOSE_OTEL_ENDPOINT']
    if not enabled and endpoint == 'alloy:4317':
        endpoint = ''
    gid = int(settings['LOG_GID'] or os.getgid() or 65532)
    prepare_logs(ROOT, gid)
    # Compose reads its own env-file. Do not export secrets to the CLI.
    env = docker_env(settings, COMPOSE_OTEL_ENDPOINT='alloy:4317' if enabled else endpoint,
                     LOG_GID=str(gid))

    def compose(*args, capture=False):
        return subprocess.run([*base, *args], cwd=ROOT, env=env, check=True,
                              stdout=subprocess.PIPE if capture else None, text=True).stdout

    profile = ['--profile', 'observability']
    if disable:
        # A host-only development session must stay host-only.
        running = set(compose('ps', '--status', 'running', '--services', capture=True).split())
        targets = [name for name in TRACED if name in running]
        if targets:
            compose('up', '-d', '--no-build', '--no-deps', '--wait', *targets)
    else:
        compose(*(profile if enabled else []), 'up', '-d', '--no-build', '--wait')
    if not enabled:
        compose(*profile, 'stop', *OBSERVABILITY)


if __name__ == '__main__':
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--disable', action='store_true', required=True)
    args = parser.parse_args()
    settings = environment()
    with project_lock(compose_name(settings['PROJECT_NAME'])):
        apply(settings, checked(settings, maintenance=True), args.disable)
