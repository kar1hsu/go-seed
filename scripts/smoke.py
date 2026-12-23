#!/usr/bin/env python3
"""Check real running services, including the final HTTP/OpenAPI envelope."""
import json
import os
import datetime
import re
import subprocess
from pathlib import Path
import time
import urllib.request
from env import environment

env = environment()
root = Path(__file__).resolve().parents[1]
def get_json(url):
    # Independent RPC clients can reconnect at different times after startup/outage.
    deadline = time.monotonic() + 30
    while True:
        try:
            with urllib.request.urlopen(url, timeout=4) as response:
                return json.load(response)
        except OSError:
            if time.monotonic() >= deadline:
                raise
            time.sleep(.5)

for app, key, prefix in [('admin','ADMIN_API_PORT','admin-api'),('app','APP_API_PORT','api')]:
    base = f"http://127.0.0.1:{env[key]}"
    for probe in ('healthz', 'readyz'):
        assert get_json(f'{base}/{probe}') == {'status':'ok'}
    body = get_json(f'{base}/{prefix}/v1/system/ping')
    assert body['code'] == 0 and body['message'] == 'ok', body
    assert body['data']['service'] == 'system-rpc' and body['data']['version'] == '0.1.0', body
    assert re.fullmatch(r'[0-9a-f]{32}', body['traceId']) and body['traceId'] != '0'*32, body
    assert datetime.datetime.fromisoformat(body['data']['time'].replace('Z', '+00:00')).utcoffset() == datetime.timedelta(0), body
    schema = json.loads((root/f'docs/openapi/{app}.openapi.json').read_text())['components']['schemas']['PingResponse']
    assert set(body) == set(schema['properties']), body
    print(f'{app}: health + readiness + API -> RPC envelope + trace ID passed')
def task_ports():
    # Compose assigns a different loopback port to every replica. In make dev
    # only the infrastructure runs in Docker, so use the process ports instead.
    ports = {'system-worker': [], 'system-scheduler': []}
    command = ['docker', 'compose', '--env-file', '.env', '-p', 'goseed',
               '-f', 'deploy/compose/compose.yaml', 'ps', '--all', '--format', 'json', *ports]
    try:
        raw = subprocess.check_output(command, cwd=root, text=True, stderr=subprocess.DEVNULL).strip()
    except (OSError, subprocess.CalledProcessError):
        raw = ''
    containers = json.loads(raw) if raw.startswith('[') else [json.loads(line) for line in raw.splitlines()]
    for item in containers:
        service = item['Service']
        assert item.get('State') == 'running', f'{service} replica is not running'
        matches = [p['PublishedPort'] for p in item.get('Publishers') or []
                   if p.get('URL') == '127.0.0.1' and p.get('PublishedPort')]
        assert len(matches) == 1, f'Missing health port for {service}'
        ports[service].extend(matches)
    for service, published in ports.items():
        prefix = service.upper().replace('-', '_')
        if containers:
            key = prefix + '_REPLICAS'
            expected = int(os.getenv(key) or env.get(key) or 1)
            assert len(set(published)) == expected and expected > 0, f'{service}: expected {expected} replicas, found {len(published)}'
        for port in published or [env[prefix + '_PORT']]:
            yield service, port

for process, port in task_ports():
    for probe in ('healthz', 'readyz'):
        with urllib.request.urlopen(f"http://127.0.0.1:{port}/{probe}", timeout=4) as response:
            assert response.status == 200
    print(f'{process} ({port}): health + dependency readiness passed')
print('Smoke checks passed.')
