"""Load local KEY=value settings without executing shell code."""
from pathlib import Path
import os
import re
import shlex

ENV_FILE = '.env.mini'
PROJECT = 'goseed-mini'
COMPOSE = ['docker', 'compose', '--env-file', ENV_FILE, '-p', PROJECT, '-f', 'deploy/compose/compose.yaml']
LEGACY_SETTINGS = ('MEMBER_REGISTER_RATE', 'MEMBER_LOGIN_RATE', 'AUDIT_RETENTION_DAYS')

def app_namespace(value):
    if not re.fullmatch(r'[a-z][a-z0-9_-]{0,47}', value):
        raise SystemExit('Invalid APP_NAMESPACE. Use 1-48 lowercase letters, digits, _ or -, starting with a letter.')
    return value


def admin_web_path(value):
    # Return a canonical path without a trailing slash, except for the root mount.
    if value == '/':
        return value
    if (not re.fullmatch(r'(?:/[a-zA-Z0-9_-]+)+/?', value)
            or value.split('/')[1] in ('admin-api', 'api', 'healthz', 'readyz')):
        raise SystemExit('Invalid ADMIN_WEB_PATH. Use /, /admin or /ops/console outside API and probe paths.')
    return value.rstrip('/')


def environment(root=Path(__file__).resolve().parents[1]):
    path = root / ENV_FILE
    if not path.is_file():
        raise SystemExit(f'Missing {ENV_FILE}. Run make init.')
    env = os.environ.copy()
    # Import only this deployment's previous overrides, never another project's shell defaults.
    for key in LEGACY_SETTINGS:
        env.pop(key, None)
    for line in ((path.parent / '.env.example').read_text() + '\n' + path.read_text()).splitlines():
        line = line.strip()
        if not line or line.startswith('#'):
            continue
        key, sep, value = line.partition('=')
        if not sep or not re.fullmatch(r'[A-Z][A-Z0-9_]*', key):
            raise SystemExit(f'Invalid {ENV_FILE} entry (expected KEY=value)')
        values = shlex.split(value, comments=True)
        if len(values) > 1:
            raise SystemExit(f'Quote spaces in {ENV_FILE} value: {key}')
        env[key] = values[0] if values else ''
    app_namespace(env['APP_NAMESPACE'])
    env['ADMIN_WEB_PATH'] = admin_web_path(env['ADMIN_WEB_PATH'])
    # Shell overrides for host-side runtime settings; credentials stay scoped.
    for key in ('TZ', 'OTEL_ENDPOINT', 'LOG_MODE', 'GRAFANA_ENABLED', 'COMPOSE_OTEL_ENDPOINT'):
        env[key] = os.environ.get(key, env[key])
    return env

# Keep host execution facilities, not arbitrary application credentials. In
# particular, dotenv/private keys must never flow into Vite's process environment.
_HOST_KEYS = frozenset('PATH HOME USER LOGNAME SHELL TMPDIR TMP TEMP LANG LC_ALL LC_CTYPE TERM SYSTEMROOT COMSPEC USERPROFILE LOCALAPPDATA APPDATA PATHEXT GOCACHE GOMODCACHE GOPATH GOTOOLCHAIN GOPROXY GOSUMDB GOPRIVATE GONOSUMDB GONOPROXY GOFLAGS CGO_ENABLED CC CXX SDKROOT DEVELOPER_DIR SSL_CERT_FILE SSL_CERT_DIR HTTP_PROXY HTTPS_PROXY ALL_PROXY NO_PROXY http_proxy https_proxy all_proxy no_proxy PNPM_HOME COREPACK_HOME NVM_BIN'.split())
_CONFIGS = {
    'admin-api': 'apps/admin/api/etc/admin-api.yaml',
    'app-api': 'apps/app/api/etc/app-api.yaml',
    'system-rpc': 'services/system/rpc/etc/system.yaml',
    'member-rpc': 'services/member/rpc/etc/member.yaml',
    'system-worker': 'services/system/worker/etc/system-worker.yaml',
    'system-scheduler': 'services/system/scheduler/etc/system-scheduler.yaml',
}

def service_environment(source, service, extra=()):
    """Pass only variables actually referenced by this process's configuration."""
    root = Path(__file__).resolve().parents[1]
    if service == 'web':
        required = {'WEB_PORT', 'ADMIN_WEB_PATH', 'ADMIN_API_PORT', 'APP_API_PORT'}
    else:
        config_service = service.replace('-command', '-rpc')
        required = set(re.findall(r'\$\{([A-Z][A-Z0-9_]*)\}', (root / _CONFIGS[config_service]).read_text()))
        if service.endswith('-command'):
            # The shared YAML is interpolated before decoding the MySQL-only
            # command config. Keep public address fields so Host:Port remains
            # valid YAML, while withholding runtime signing/service secrets.
            password = 'MYSQL_PASSWORD' if service == 'system-command' else 'MEMBER_MYSQL_PASSWORD'
            required = {key for key in required if key == password or not any(part in key for part in ('_TOKEN_', '_REFRESH_KEY', 'SECRET', 'PASSWORD', '_KEY'))}
    allowed = _HOST_KEYS | required | {'TZ'} | set(extra)
    return {key: value for key, value in source.items() if key in allowed}

def prepare_logs(root, gid):
    """Keep log files private to the checkout and writable by nonroot containers."""
    if gid <= 0:
        raise SystemExit('LOG_GID must be a non-root group. Run make init.')
    logs = root / 'logs'
    if logs.is_symlink():
        raise SystemExit('Refusing a symlinked logs directory')
    logs.mkdir(mode=0o700, exist_ok=True)
    for name in (*_CONFIGS, 'gateway'):
        directory = logs / name
        if directory.is_symlink() or (directory.exists() and not directory.is_dir()):
            raise SystemExit(f'Expected a real log directory: {directory}')
        if not directory.exists():
            directory.mkdir(mode=0o700)
            # Preserve the host owner. Distroless gets this one supplementary group.
            if directory.stat().st_gid != gid:
                os.chown(directory, -1, gid)
            directory.chmod(0o755 if name == 'gateway' else 0o2770)
