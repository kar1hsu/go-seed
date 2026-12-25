"""Load local KEY=value settings without executing shell code."""
from contextlib import suppress
from pathlib import Path
import os
import re
from project import ENV_FILE, compose_name, entries, project_name, validate_prefix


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


def check_log_group(gid, *, archive=False):
    if not 0 < gid < 2**32 - 1:
        raise SystemExit('LOG_GID must be a non-root group.')
    if not archive and os.geteuid() and gid not in {os.getegid(), *os.getgroups()}:
        raise SystemExit(f'LOG_GID is unavailable to the current user. Set a local non-root group in {ENV_FILE}.')


LOG_LIMITS = {'LOG_MAX_SIZE_MB': 10240, 'LOG_MAX_BACKUPS': 1000, 'LOG_KEEP_DAYS': 3650}


def validate_log_limits(settings):
    for key, maximum in LOG_LIMITS.items():
        if key in settings:
            value = settings[key]
            if not re.fullmatch(r'[1-9][0-9]{0,4}', value) or int(value) > maximum:
                raise SystemExit(f'{key} must be 1..{maximum}.')


def validate_local(settings, *, archive=False):
    validate_log_limits(settings)
    password = settings['ADMIN_BOOTSTRAP_PASSWORD']
    if len(password) < 8 or len(password.encode('utf-8')) > 72 or '\0' in password:
        raise SystemExit('ADMIN_BOOTSTRAP_PASSWORD must contain at least 8 characters and at most 72 UTF-8 bytes.')
    gid = settings.get('LOG_GID')
    if gid:
        if not gid.isascii() or not gid.isdigit():
            raise SystemExit('LOG_GID must be a non-root group.')
        check_log_group(int(gid), archive=archive)


def environment(root=Path(__file__).resolve().parents[1]):
    path = root / ENV_FILE
    if path.is_symlink():
        raise SystemExit(f'Refusing symlinked {ENV_FILE}.')
    if not path.is_file():
        raise SystemExit(f'Missing {ENV_FILE}. Run make init.')
    saved = entries(path.read_text())
    env = {**os.environ, **entries((root / '.env.example').read_text()), **saved}
    validate_log_limits(env)
    env['PROJECT_NAME'] = project_name(root, saved, os.getenv('PROJECT_NAME', ''))
    validate_prefix(env['INGRESS_PREFIX'])
    app_namespace(env['APP_NAMESPACE'])
    env['ADMIN_WEB_PATH'] = admin_web_path(env['ADMIN_WEB_PATH'])
    # Never send the cache credential to a separate queue endpoint.
    if (env['QUEUE_HOST'], env['QUEUE_PORT']) == (env['REDIS_HOST'], env['REDIS_PORT']):
        env['QUEUE_PASSWORD'] = env['REDIS_PASSWORD']
    # Shell overrides for host-side runtime settings; credentials stay scoped.
    for key in ('TZ', 'OTEL_ENDPOINT', 'LOG_MODE', 'GRAFANA_ENABLED', 'COMPOSE_OTEL_ENDPOINT'):
        env[key] = os.environ.get(key, env[key])
    return env

# Keep host execution facilities, not arbitrary application credentials. In
# particular, dotenv/private keys must never flow into Vite's process environment.
_HOST_KEYS = frozenset('PATH HOME USER LOGNAME SHELL TMPDIR TMP TEMP LANG LC_ALL LC_CTYPE TERM SYSTEMROOT COMSPEC USERPROFILE LOCALAPPDATA APPDATA PATHEXT GOCACHE GOMODCACHE GOPATH GOTOOLCHAIN GOPROXY GOSUMDB GOPRIVATE GONOSUMDB GONOPROXY GOFLAGS CGO_ENABLED CC CXX SDKROOT DEVELOPER_DIR SSL_CERT_FILE SSL_CERT_DIR HTTP_PROXY HTTPS_PROXY ALL_PROXY NO_PROXY http_proxy https_proxy all_proxy no_proxy PNPM_HOME COREPACK_HOME NVM_BIN'.split())
SERVICE_CONFIGS = {
    'admin-api': 'apps/admin/api/etc/admin-api.yaml',
    'app-api': 'apps/app/api/etc/app-api.yaml',
    'system-rpc': 'services/system/rpc/etc/system.yaml',
    'member-rpc': 'services/member/rpc/etc/member.yaml',
    'worker': 'services/worker/etc/worker.yaml',
    'scheduler': 'services/scheduler/etc/scheduler.yaml',
}

def service_environment(source, service, extra=()):
    """Pass only variables actually referenced by this process's configuration."""
    root = Path(__file__).resolve().parents[1]
    if service == 'web':
        required = {'WEB_PORT', 'ADMIN_WEB_PATH', 'ADMIN_API_PORT', 'APP_API_PORT'}
    else:
        config_service = service.replace('-command', '-rpc')
        required = set(re.findall(r'\$\{([A-Z][A-Z0-9_]*)\}', (root / SERVICE_CONFIGS[config_service]).read_text()))
        if not service.endswith('-command'):
            required.update(LOG_LIMITS)
        else:
            # The shared YAML is interpolated before decoding the MySQL-only
            # command config. Keep public address fields so Host:Port remains
            # valid YAML, while withholding runtime signing/service secrets.
            password = 'MYSQL_PASSWORD' if service == 'system-command' else 'MEMBER_MYSQL_PASSWORD'
            required = {key for key in required if key == password or not any(part in key for part in ('_TOKEN_', '_REFRESH_KEY', 'SECRET', 'PASSWORD', '_KEY'))}
    allowed = _HOST_KEYS | required | {'TZ'} | set(extra)
    scoped = {key: value for key, value in source.items() if key in allowed}
    if service == 'web':
        scoped['VITE_PROJECT_NAME'] = compose_name(source.get('PROJECT_NAME') or 'goseed')
    return scoped

def prepare_logs(root, gid):
    """Keep log files private to the checkout and writable by nonroot containers."""
    check_log_group(gid)
    logs = root / 'logs'
    if logs.is_symlink():
        raise SystemExit('Refusing a symlinked logs directory')
    logs.mkdir(mode=0o700, exist_ok=True)
    for name in (*SERVICE_CONFIGS, 'gateway'):
        directory = logs / name
        if directory.is_symlink() or (directory.exists() and not directory.is_dir()):
            raise SystemExit(f'Expected a real log directory: {directory}')
        if not directory.exists():
            directory.mkdir(mode=0o700)
            try:
                # Preserve the host owner. Distroless gets this one supplementary group.
                if directory.stat().st_gid != gid:
                    os.chown(directory, -1, gid)
                directory.chmod(0o755 if name == 'gateway' else 0o2770)
            except OSError:
                # A failed chown must not leave a 0700 directory that retries skip.
                with suppress(OSError):
                    directory.rmdir()
                raise
