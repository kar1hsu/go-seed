#!/usr/bin/env python3
"""Prepare local development settings without replacing existing values."""
from pathlib import Path
import json
import os
import secrets
import shlex
import shutil
import subprocess
import tempfile

from env import ENV_FILE, prepare_logs

ROOT = Path(__file__).resolve().parents[1]

def entries(text):
    result = {}
    for line in text.splitlines():
        line = line.strip()
        if not line or line.startswith('#'):
            continue
        key, sep, value = line.partition('=')
        if not sep:
            raise ValueError(f'Invalid {ENV_FILE} entry')
        parts = shlex.split(value, comments=True)
        if len(parts) > 1:
            raise ValueError(f'Quote spaces in {ENV_FILE} value: {key}')
        result[key] = parts[0] if parts else ''
    return result

def key_command():
    source = ROOT / 'cmd/keygen/main.go'
    if shutil.which('go'):
        return ['go', 'run', str(source)]
    # No Go installation is needed for the documented container-only workflow.
    return ['docker', 'run', '--rm', '-i', '--network', 'none',
            '-v', f'{source}:/keygen.go:ro', '-e', 'GOTOOLCHAIN=local',
            'golang:1.25.11-bookworm', 'go', 'run', '/keygen.go']

def initialize(root=ROOT):
    path = root / ENV_FILE
    template = (root / '.env.example').read_text()
    text = path.read_text() if path.exists() else template
    lines, existing = text.splitlines(), entries(text)
    defaults = entries(template)
    settings = {**defaults,
        **{key: secrets.token_urlsafe(32) for key in ('MYSQL_PASSWORD', 'MYSQL_ROOT_PASSWORD', 'MEMBER_MYSQL_PASSWORD')},
        **{key: secrets.token_urlsafe(48) for key in ('MEMBER_ADMIN_RPC_SECRET', 'MEMBER_APP_RPC_SECRET', 'MEMBER_SYSTEM_RPC_SECRET', 'ADMIN_RPC_SECRET')},
        'ADMIN_BOOTSTRAP_PASSWORD': secrets.token_urlsafe(24),
        'LOG_GID': str(os.getgid() or 65532),
        'GRAFANA_ADMIN_PASSWORD': secrets.token_urlsafe(24),
        'RABBITMQ_PASSWORD': secrets.token_urlsafe(32),
        'ADMIN_COOKIE_SECURE': 'false',
        'MEMBER_ALLOWED_ORIGINS': ','.join(f'http://{host}:{existing.get(key) or defaults[key]}' for host in ('127.0.0.1', 'localhost') for key in ('GATEWAY_PORT','APP_API_PORT')),
        'ADMIN_ALLOWED_ORIGINS': ','.join(f'http://{host}:{existing.get(key) or defaults[key]}' for host in ('127.0.0.1', 'localhost') for key in ('WEB_PORT','GATEWAY_PORT','ADMIN_API_PORT')),
    }
    fields = {'PublicKey': 'TOKEN_PUBLIC_KEY', 'PrivateKey': 'TOKEN_PRIVATE_KEY', 'RefreshKey': 'REFRESH_KEY'}
    domains = ('ADMIN', 'MEMBER')
    supplied = [{field: existing.get(f'{domain}_{suffix}', '') for field, suffix in fields.items()} for domain in domains]
    # Keys stay off argv and logs. A validation failure leaves local settings untouched.
    result = subprocess.run(key_command(), input=json.dumps(supplied), text=True, capture_output=True)
    if result.returncode:
        raise SystemExit('Identity key initialization failed: ' + result.stderr.strip())
    generated = json.loads(result.stdout)
    for domain, keys in zip(domains, generated, strict=True):
        for field, suffix in fields.items():
            settings[f'{domain}_{suffix}'] = keys[field]
    for key, value in settings.items():
        if existing.get(key, '') or key in existing and value == '':
            continue
        lines = [line for line in lines if not line.strip().startswith(key + '=')]
        lines.append(f'{key}={value}')
    prepare_logs(root, int(existing.get('LOG_GID') or settings['LOG_GID']))
    descriptor, temporary = tempfile.mkstemp(prefix='.env.', dir=root)
    try:
        with os.fdopen(descriptor, 'w') as output:
            output.write('\n'.join(lines) + '\n')
        os.chmod(temporary, 0o600)
        os.replace(temporary, path)
    finally:
        if os.path.exists(temporary):
            os.unlink(temporary)

if __name__ == '__main__':
    initialize()
    print(f'Local {ENV_FILE} is ready. See ADMIN_BOOTSTRAP_PASSWORD for the initial admin password.')
