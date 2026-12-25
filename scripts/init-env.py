#!/usr/bin/env python3
"""Prepare local development settings without replacing existing values."""
from pathlib import Path
import json
import os
import secrets
import shutil
import subprocess
import tempfile

from project import ENV_FILE, compose_name, entries, local_defaults
from env import admin_web_path, app_namespace, prepare_logs, validate_local

ROOT = Path(__file__).resolve().parents[1]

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
    if path.is_symlink():
        raise SystemExit(f'Refusing symlinked {ENV_FILE}.')
    template = (root / '.env.example').read_text()
    creating = not path.exists()
    text = template if creating else path.read_text()
    existing = entries(text)
    defaults, inherited = local_defaults(root, entries(template), existing)
    app_namespace(existing.get('APP_NAMESPACE', defaults['APP_NAMESPACE']))
    admin_web_path(existing.get('ADMIN_WEB_PATH', defaults['ADMIN_WEB_PATH']))
    if existing.get('ENV_MODE', defaults['ENV_MODE']) != 'dev':
        for key in ('ADMIN_BOOTSTRAP_PASSWORD', 'MYSQL_ROOT_PASSWORD'):
            if not existing.get(key) or existing[key] == defaults[key]:
                raise SystemExit(f'Set a private {key} outside development before running make init.')
    bootstrap = existing.get('ADMIN_BOOTSTRAP_PASSWORD') or defaults['ADMIN_BOOTSTRAP_PASSWORD']
    validate_local(dict(existing, ADMIN_BOOTSTRAP_PASSWORD=bootstrap))
    settings = {**defaults,
        **{key: secrets.token_urlsafe(32) for key in ('MYSQL_PASSWORD', 'MEMBER_MYSQL_PASSWORD')},
        **{key: secrets.token_urlsafe(48) for key in ('MEMBER_ADMIN_RPC_SECRET', 'MEMBER_APP_RPC_SECRET', 'MEMBER_SYSTEM_RPC_SECRET', 'ADMIN_RPC_SECRET')},
        'LOG_GID': str(os.getgid() or 65532),
        'GRAFANA_ADMIN_PASSWORD': secrets.token_urlsafe(24),
        'RABBITMQ_PASSWORD': secrets.token_urlsafe(32),
        'ADMIN_COOKIE_SECURE': 'false',
    }
    # An existing installation may intentionally run Redis without authentication.
    if creating:
        settings['REDIS_PASSWORD'] = secrets.token_urlsafe(32)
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
    # Fill missing values in place, so generated secrets stay in their sections.
    lines, seen = [], set()
    for line in text.splitlines():
        key = line.strip().partition('=')[0]
        if key in settings:
            seen.add(key)
            if (not existing.get(key) or key in inherited) and settings[key]:
                line = f'{key}={settings[key]}'
        lines.append(line)
    lines.extend(f'{key}={value}' for key, value in settings.items() if key not in seen)
    prepare_logs(root, int(existing.get('LOG_GID') or settings['LOG_GID']))
    if path.exists() and text == '\n'.join(lines) + '\n' and path.stat().st_mode & 0o777 == 0o600:
        return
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
    values = entries((ROOT / ENV_FILE).read_text())
    project = compose_name(values['PROJECT_NAME'])
    print(f"{ENV_FILE} ready. Compose project {project}, gateway port {values['GATEWAY_PORT']}.")
