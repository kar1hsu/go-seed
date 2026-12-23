"""Check host JSON logs over the real gateway without a log collector."""
import json
from pathlib import Path
import re
import time
from urllib import error, request
import uuid

from env import environment

LOGS = Path(__file__).resolve().parents[1] / 'logs'


def recent(path):
    # Inspect only complete lines in a bounded window, even with production-sized logs.
    with path.open('rb') as source:
        offset = max(0, source.seek(0, 2) - 512 * 1024)
        source.seek(offset)
        if offset:
            source.readline()
        return source.read().split(b'\n')[:-1]


def check(service, route, expected, trace_id):
    filename = 'error.log' if expected >= 500 else 'access.log'
    path = LOGS / service / filename
    for line in reversed(recent(path)):
        if trace_id.encode() not in line:
            continue
        entry = json.loads(line)
        if entry.get('status') != expected:
            continue
        if service == 'gateway':
            if trace_id in entry.get('traceparent', '') and entry.get('uri') == route:
                return True
        elif (entry.get('content') == 'http access' and entry.get('route') == route
              and entry.get('trace') == trace_id and entry.get('service') == service):
            return True
    return False


def main():
    url = 'http://127.0.0.1:' + environment()['GATEWAY_PORT']
    http = request.build_opener(request.ProxyHandler({}))
    marker = 'LOG_PRIVATE_' + uuid.uuid4().hex
    for service, route, expected in [('admin-api', '/admin-api/v1/system/ping', 200),
                                     ('app-api', '/api/v1/system/ping', 200),
                                     ('admin-api', '/admin-api/v1/system/settings', 401)]:
        forged = uuid.uuid4().hex
        req = request.Request(url + route + '?keyword=' + marker, headers={
            'Cookie': 'fixture=' + marker, 'User-Agent': marker,
            'traceparent': f'00-{forged}-bbbbbbbbbbbbbbbb-01'})
        try:
            response = http.open(req, timeout=8)
        except error.HTTPError as exc:
            response = exc
        with response:
            if response.status != expected:
                raise SystemExit(f'{route} returned HTTP {response.status}, expected {expected}')
            trace_id = json.load(response).get('traceId', '')
        if trace_id == forged or not re.fullmatch('[0-9a-f]{32}', trace_id):
            raise SystemExit('Invalid or client-controlled trace ID')
        deadline = time.monotonic() + 8
        for owner in (service, 'gateway'):
            while not check(owner, route, expected, trace_id):
                if time.monotonic() >= deadline:
                    raise SystemExit(f'Missing {owner} file log for {trace_id}')
                time.sleep(0.1)
        print(f'PASS host files: {service} + gateway, HTTP {expected}, traceId {trace_id}')
    for service in ('system-rpc', 'member-rpc', 'system-worker', 'system-scheduler'):
        if not any(p.stat().st_size for p in (LOGS / service).rglob('access.log')):
            raise SystemExit(f'Missing {service} log output')
    for path in LOGS.rglob('*.log'):
        if any(marker.encode() in line for line in recent(path)):
            raise SystemExit('Sensitive test marker found in ' + str(path))
    print('PASS service files and redaction of query, cookie and user agent')


if __name__ == '__main__':
    main()
