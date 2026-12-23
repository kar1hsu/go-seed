"""First install and subsequent local starts. Never upgrade a populated deployment."""
import hashlib
import http.client
import json
import os
from pathlib import Path
import re
import socket
import subprocess
import sys
import tempfile

from env import COMPOSE, ENV_FILE, PROJECT, environment
from stack import apply
from web import ROOT, WEB, deployment_lock, publish, release, release_base, verify, web_base

STATE = WEB.parent / 'installing'
GUIDE = 'See docs/framework/deployment.md for the upgrade and recovery procedure.'


def run(*args, **kwargs):
    return subprocess.run(args, check=True, text=True, cwd=ROOT, **kwargs)


def output(*args, **kwargs):
    return run(*args, stdout=subprocess.PIPE, **kwargs).stdout.strip()


def preflight():
    if sys.version_info < (3, 10):
        raise SystemExit('make up requires Python 3.10 or newer.')
    run('docker', 'compose', 'version')
    os.environ['COMPOSE_PROFILES'] = ''
    for key in ('MAKEFLAGS', 'MFLAGS', 'MAKEOVERRIDES'):
        os.environ.pop(key, None)
    # Permit intentional runtime overrides only. A shell-level MYSQL_PASSWORD,
    # for example, must never supersede this project's credentials.
    for key in re.findall(r'^([A-Z0-9_]+)=', (ROOT / '.env.example').read_text(), re.M):
        if key not in ('TZ', 'ENV_MODE', 'GRAFANA_ENABLED', 'COMPOSE_OTEL_ENDPOINT',
                       'SYSTEM_WORKER_REPLICAS', 'SYSTEM_SCHEDULER_REPLICAS'):
            os.environ.pop(key, None)
    label = 'label=com.docker.compose.project=' + PROJECT
    volumes = output('docker', 'volume', 'ls', '-q', '--filter', label).splitlines()
    containers = output('docker', 'ps', '-aq', '--filter', label).split()
    path = ROOT / ENV_FILE
    if any(p.is_symlink() for p in (path, ROOT / '.data', WEB.parent, WEB, STATE)):
        raise SystemExit(f'Refusing symlinked {ENV_FILE} or deployment directory.')
    # A manually named, unlabelled volume can also collide with Compose.
    mysql_volume = PROJECT + '_mysql-data'
    if mysql_volume not in volumes and mysql_volume in output('docker', 'volume', 'ls', '-q').splitlines():
        raise SystemExit(f'Unmanaged volume {mysql_volume} already exists. ' + GUIDE)
    if volumes or containers:
        if not path.is_file():
            raise SystemExit(f'{PROJECT} already exists. Restore its original {ENV_FILE} before starting.')
        settings = environment()
        required = ['MYSQL_ROOT_PASSWORD', 'MYSQL_PASSWORD', 'MEMBER_MYSQL_PASSWORD',
                    'ADMIN_TOKEN_PRIVATE_KEY', 'MEMBER_TOKEN_PRIVATE_KEY', 'ADMIN_REFRESH_KEY',
                    'MEMBER_REFRESH_KEY', 'ADMIN_RPC_SECRET', 'MEMBER_ADMIN_RPC_SECRET',
                    'MEMBER_APP_RPC_SECRET', 'MEMBER_SYSTEM_RPC_SECRET']
        if 'RABBITMQ_PASSWORD' in settings and ENV_FILE == '.env':
            required.append('RABBITMQ_PASSWORD')
        configured = set(re.findall(r'^([A-Z0-9_]+)=', path.read_text(), re.M))
        if any(key not in configured or not settings.get(key) for key in required):
            raise SystemExit(f'Existing deployment has incomplete credentials. Restore {ENV_FILE}.')
        if mysql_volume not in volumes:
            raise SystemExit('Missing MySQL volume for existing deployment. ' + GUIDE)
    if containers:
        fmt = '{{index .Config.Labels "com.docker.compose.service"}} {{index .Config.Labels "com.docker.compose.project.working_dir"}}'
        paths = [line.split(' ', 1) for line in output('docker', 'inspect', '--format', fmt, *containers).splitlines()]
        # Older infrastructure can survive a worktree move. Use the application
        # bind mounts as the checkout boundary whenever those containers exist.
        apps = [path for service, path in paths if service in ('gateway', 'admin-api', 'app-api', 'admin-web')]
        if any(Path(path).resolve() != ROOT / 'deploy/compose' for path in (apps or [path for _, path in paths])):
            raise SystemExit(f'{PROJECT} belongs to another checkout. Use its original directory.')
    if (path.exists() and environment()['ENV_MODE'] != 'dev') or os.getenv('ENV_MODE', 'dev') != 'dev':
        raise SystemExit('make up is for local development only. ' + GUIDE)


def validate(settings, model, running):
    port = settings['GATEWAY_PORT']
    origin = 'http://127.0.0.1:' + port
    for domain in ('ADMIN', 'MEMBER'):
        key = domain + '_ALLOWED_ORIGINS'
        if origin not in {item.strip() for item in settings[key].split(',')}:
            raise SystemExit(f'Add {origin} to {key} in {ENV_FILE} before starting.')
    ports = set()
    for service, config in model['services'].items():
        for mapping in config.get('ports', []):
            if not mapping.get('published'):
                continue
            number = int(mapping['published'])
            if number in ports:
                raise SystemExit(f'Duplicate port {number} in {ENV_FILE}.')
            ports.add(number)
            if (service, number) not in running:
                with socket.socket() as sock:
                    # Ignore connections in TIME_WAIT after compose-down, never another listener.
                    sock.setsockopt(socket.SOL_SOCKET, socket.SO_REUSEADDR, 1)
                    try:
                        sock.bind(('127.0.0.1', number))
                        sock.listen(1)
                    except OSError as err:
                        raise SystemExit(f'Cannot bind {service} port {number}: {err.strerror}. Check {ENV_FILE}.')


def sql(settings, query):
    # Pass only the database password by name, not on the command line.
    args = [*COMPOSE, 'exec', '-T', '-e', 'MYSQL_PWD', 'mysql', 'mysql', '-uroot', '-NB']
    return output(*args, input=query + '\n', env=dict(os.environ, MYSQL_PWD=settings['MYSQL_ROOT_PASSWORD']))


def migrations(domain):
    folder = ROOT / 'services' / domain / 'migrations'
    paths = [*folder.glob('*.sql'), *(p for p in folder.glob('[0-9]*_*.go') if not p.name.endswith('_test.go'))]
    versions = sorted(int(p.name.split('_', 1)[0]) for p in paths)
    if not versions or versions[0] <= 0 or len(set(versions)) != len(versions):
        raise SystemExit(f'Invalid {domain} migration list.')
    return versions


def database_status(settings):
    # Do not infer a fresh database from a missing local stamp or a failing query.
    versions = []
    for key in ('MYSQL_DATABASE', 'MEMBER_MYSQL_DATABASE'):
        name = settings[key]
        if not re.fullmatch(r'[a-zA-Z0-9_]+', name):
            raise SystemExit(f'Invalid development database identifier in {key}.')
        tables = sql(settings, "SELECT TABLE_NAME FROM information_schema.TABLES "
                               f"WHERE TABLE_SCHEMA = '{name}';").splitlines()
        if tables and 'goose_db_version' not in tables:
            raise SystemExit(f'Unrecognized schema in {key}. ' + GUIDE)
        rows = sql(settings, f'SELECT version_id FROM {name}.goose_db_version '
                             'WHERE is_applied AND version_id > 0 ORDER BY version_id;') if tables else ''
        versions.append([int(line) for line in rows.splitlines()] if tables else None)
    return versions


def initialize_databases(settings):
    required = [migrations(domain) for domain in ('system', 'member')]
    actual = database_status(settings)
    fresh = actual == [None, None]
    system = settings['MYSQL_DATABASE']
    if fresh or STATE.exists():
        # Resume only the installation which started on these empty databases.
        identity = [sql(settings, 'SELECT @@server_uuid;'), system, settings['MEMBER_MYSQL_DATABASE'], required]
        token = hashlib.sha256(json.dumps(identity).encode()).hexdigest()
        if STATE.exists() and STATE.read_text() != token:
            raise SystemExit('Interrupted installation does not match this database or migration list. ' + GUIDE)
        if fresh:
            STATE.parent.mkdir(parents=True, exist_ok=True)
            with tempfile.NamedTemporaryFile(mode='w', dir=STATE.parent, delete=False) as marker:
                pending = Path(marker.name)
                marker.write(token)
            pending.replace(STATE)
        for found, expected in zip(actual, required):
            if found and found != expected[:len(found)]:
                raise SystemExit('Unexpected migration history. ' + GUIDE)
        if actual[1] is None:
            run(sys.executable, 'scripts/provision-member.py')
        if actual != required:
            run('make', '-j1', 'compose-migrate')
            actual = database_status(settings)
    if actual != required:
        raise SystemExit('Database migrations differ from this checkout. ' + GUIDE)
    ready = sql(settings, f'SELECT bootstrapped FROM {system}.policy_states WHERE id=1;')
    if ready == '0' and STATE.exists():
        run('make', '-j1', 'compose-bootstrap')
        ready = sql(settings, f'SELECT bootstrapped FROM {system}.policy_states WHERE id=1;')
    if ready != '1':
        raise SystemExit('Existing schema requires explicit administrator setup. ' + GUIDE)
    return STATE.exists()


def verify_first_login(settings):
    origin = 'http://127.0.0.1:' + settings['GATEWAY_PORT']
    connection = http.client.HTTPConnection('127.0.0.1', int(settings['GATEWAY_PORT']), timeout=10)
    headers = {'Origin': origin, 'X-CSRF': '1', 'Content-Type': 'application/json'}

    def call(method, route, data=None):
        connection.request(method, '/admin-api/v1/auth/' + route, data, headers)
        response = connection.getresponse()
        raw = response.read()
        if response.status != 200:
            raise SystemExit(f'First administrator {route} failed (HTTP {response.status}). Check make logs.')
        if route == 'login':
            headers['Cookie'] = response.getheader('Set-Cookie', '').split(';')[0]
            if not headers['Cookie']:
                raise SystemExit('First administrator login is missing the refresh cookie.')
        return json.loads(raw)['data']

    try:
        auth = call('POST', 'login', json.dumps({'username': 'admin', 'password': settings['ADMIN_BOOTSTRAP_PASSWORD']}))
        headers['Authorization'] = 'Bearer ' + auth['accessToken']
        try:
            me = call('GET', 'me')
            if not me['superAdmin'] or not me['navigation']['groups']:
                raise SystemExit('Missing initial administrator permissions or menus.')
        finally:
            call('POST', 'logout', '{}')
    finally:
        connection.close()


def ensure_images(model, rebuild):
    # Build together to share service layers. Normal starts do not change images.
    if not rebuild:
        names = [svc.get('image') or PROJECT + '-' + name
                 for name, svc in model['services'].items() if svc.get('build')]
        found = subprocess.run(['docker', 'image', 'inspect', '--format', '{{.Id}}', *names],
                               stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)
        if found.returncode == 0:
            return
    run(*COMPOSE, 'build')


def start(*, rebuild=False):
    preflight()
    run(sys.executable, 'scripts/init-env.py', stdout=subprocess.DEVNULL)
    settings = environment()
    if settings['ENV_MODE'] != 'dev':
        raise SystemExit('make up is for local development only. ' + GUIDE)
    # Validate the exact published ports, including optional services and
    # replicas. Compose interpolation must not replace credentials from dotenv.
    flag = settings['GRAFANA_ENABLED'].lower()
    if flag not in ('true', 'false'):
        raise SystemExit('GRAFANA_ENABLED must be true or false')
    profile = ['--profile', 'observability'] if flag == 'true' else []
    model = json.loads(output(*COMPOSE, *profile, 'config', '--format', 'json'))
    running = set()
    raw = output(*COMPOSE, *profile, 'ps', '--format', 'json')
    records = json.loads(raw) if raw.startswith('[') else [json.loads(line) for line in raw.splitlines()]
    for container in records:
        for port in container.get('Publishers') or []:
            running.add((container['Service'], int(port.get('PublishedPort') or 0)))
    validate(settings, model, running)
    current = release('current')
    ensure_images(model, rebuild or current is None)
    run('make', '-j1', 'infra-start')
    first = initialize_databases(settings)
    target = current
    if current is None or release_base(current) != web_base(settings):
        target = publish(settings, check=False)
    apply(settings)
    verify(settings, target)
    run('make', '-j1', 'smoke', 'logs-smoke')
    if first:
        verify_first_login(settings)
        STATE.unlink(missing_ok=True)
    print('Admin: http://127.0.0.1:' + settings['GATEWAY_PORT'] + web_base(settings))
    if first:
        print(f'Login verified. User admin, initial password in {ENV_FILE} (ADMIN_BOOTSTRAP_PASSWORD).')
    else:
        print('Use your existing administrator account. Passwords and permissions were preserved.')
    print('Logs: make logs    Stop: make compose-down')


if __name__ == '__main__':
    try:
        with deployment_lock():
            start(rebuild='--build' in sys.argv[1:])
    except (OSError, RuntimeError, http.client.HTTPException, subprocess.CalledProcessError) as err:
        raise SystemExit(f'Startup stopped: {err}. Check Docker, {ENV_FILE} and make logs.')
