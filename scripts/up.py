"""First install and subsequent local starts. Never upgrade a populated deployment."""
import hashlib
from contextlib import nullcontext
import http.client
import json
import os
from pathlib import Path
import re
import socket
import subprocess
import sys
import tempfile

import compose
from env import ENV_FILE, environment
from project import compose_name
from stack import apply
from web import ROOT, WEB, deployment_lock, switching, release, release_base, verify, web_base

STATE = WEB.parent / 'installing'
GUIDE = compose.GUIDE


def run(*args, **kwargs):
    return subprocess.run(args, check=True, text=True, cwd=ROOT, **kwargs)


def output(*args, **kwargs):
    return run(*args, stdout=subprocess.PIPE, **kwargs).stdout.strip()


def preflight(*, confirm_data_change=None):
    if sys.version_info < (3, 10):
        raise SystemExit('make up requires Python 3.10 or newer.')
    for key in ('MAKEFLAGS', 'MFLAGS', 'MAKEOVERRIDES', 'CONFIRM_DATA_CHANGE'):
        os.environ.pop(key, None)
    run('docker', 'compose', 'version')
    path = ROOT / ENV_FILE
    if any(p.is_symlink() for p in (path, ROOT / '.data', WEB.parent, WEB, STATE)):
        raise SystemExit(f'Refusing symlinked {ENV_FILE} or deployment directory.')
    project = compose.local_project(ROOT)
    if confirm_data_change and confirm_data_change != project:
        raise SystemExit('CONFIRM_DATA_CHANGE must match the full Compose project name.')
    compose.check_owner(project, ROOT, starting=True, confirm_data_change=confirm_data_change)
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
    args = [*compose.command(settings), 'exec', '-T', '-e', 'MYSQL_PWD', 'mysql', 'mysql', '-uroot', '-NB']
    return output(*args, input=query + '\n', env=compose.docker_env(settings, MYSQL_PWD=settings['MYSQL_ROOT_PASSWORD']))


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


def database_identity(settings):
    return [sql(settings, 'SELECT @@server_uuid;'), settings['MYSQL_DATABASE'], settings['MEMBER_MYSQL_DATABASE']]


def database_plan(settings, actual, required, *, established=False):
    """Purely inspect install state. Only initialize_databases may apply the plan."""
    fresh = actual == [None, None]
    if fresh and established:
        raise SystemExit('Established deployment points to empty databases. ' + GUIDE)
    if fresh or STATE.exists():
        # Resume only the installation which started on these empty databases.
        identity = [*database_identity(settings), required]
        token = hashlib.sha256(json.dumps(identity).encode()).hexdigest()
        if STATE.exists() and STATE.read_text() != token:
            raise SystemExit('Interrupted installation does not match this database or migration list. ' + GUIDE)
        # A crash after recording ready can leave a valid marker behind.
        # Only a first installation may use it to complete a partial schema.
        if not established:
            for found, expected in zip(actual, required):
                if found and found != expected[:len(found)]:
                    raise SystemExit('Unexpected migration history. ' + GUIDE)
            return token
    if actual != required:
        raise SystemExit('Database migrations differ from this checkout. ' + GUIDE)
    if bootstrap_status(settings) != '1':
        raise SystemExit('Existing schema requires explicit administrator setup. ' + GUIDE)
    return None


def bootstrap_status(settings):
    system = settings['MYSQL_DATABASE']
    return sql(settings, f'SELECT bootstrapped FROM {system}.policy_states WHERE id=1;')


def initialize_databases(settings, *, established=False):
    required = [migrations(domain) for domain in ('system', 'member')]
    actual = database_status(settings)
    token = database_plan(settings, actual, required, established=established)
    if token is None:
        return False
    if not STATE.exists():
        STATE.parent.mkdir(parents=True, exist_ok=True)
        with tempfile.NamedTemporaryFile(mode='w', dir=STATE.parent, delete=False) as marker:
            pending = Path(marker.name)
            marker.write(token)
        pending.replace(STATE)
    if actual != required:
        if actual[1] is None:
            run(sys.executable, 'scripts/provision-member.py')
        run('make', '-j1', 'compose-migrate')
        actual = database_status(settings)
    if actual != required:
        raise SystemExit('Database migrations differ from this checkout. ' + GUIDE)
    ready = bootstrap_status(settings)
    if ready == '0' and STATE.exists():
        run('make', '-j1', 'compose-bootstrap')
        ready = bootstrap_status(settings)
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


def ensure_images(settings, model, rebuild):
    # Build together to share service layers. Normal starts do not change images.
    if not rebuild:
        names = [svc.get('image') or model['name'] + '-' + name
                 for name, svc in model['services'].items() if svc.get('build')]
        found = subprocess.run(['docker', 'image', 'inspect', '--format', '{{.Id}}', *names],
                               stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)
        if found.returncode == 0:
            return
    run(*compose.command(settings), 'build', env=compose.docker_env(settings))


def launch(settings, cmd, current, first, *, publish_web=False, was_running=False, images=None, confirm_data_change=None):
    changed_path = current is not None and release_base(current) != web_base(settings)
    switch = publish_web or current is None or changed_path
    pending = switching(settings, check=False) if switch else nullcontext(current)
    attempted = False
    try:
        with pending as target:
            attempted = True
            apply(settings, cmd)
            verify(settings, target)
            run('make', '-j1', 'smoke', 'logs-smoke')
            if first:
                verify_first_login(settings)
            compose.remember(compose_name(settings['PROJECT_NAME']), ROOT, mysql=database_identity(settings),
                             images=images, settings=settings, confirm_data_change=confirm_data_change)
    except BaseException:
        # switching has already put both old references back. Nginx reads its
        # prefix at container creation, so also restore the old serving path.
        if attempted and changed_path and release('current') == current:
            previous = release_base(current).rstrip('/') or '/'
            try:
                if was_running:
                    run(*cmd, 'up', '-d', '--no-deps', '--no-build', '--wait', 'admin-web',
                        env=compose.docker_env(settings, ADMIN_WEB_PATH=previous))
                    verify(dict(settings, ADMIN_WEB_PATH=previous), current)
                else:
                    run(*cmd, 'stop', 'admin-web', env=compose.docker_env(settings))
            except (OSError, RuntimeError, SystemExit, http.client.HTTPException, subprocess.CalledProcessError) as err:
                print(f'Old web release restored. Check admin-web at {previous}: {err}', file=sys.stderr)
        raise


def inspect_stack(settings, cmd, *, check_ports=True, env=None):
    # Validate the exact published ports, including optional services and
    # replicas. Compose interpolation must not replace credentials from dotenv.
    flag = settings['GRAFANA_ENABLED'].lower()
    if flag not in ('true', 'false'):
        raise SystemExit('GRAFANA_ENABLED must be true or false')
    profile = ['--profile', 'observability'] if flag == 'true' else []
    if env is None:
        env = compose.docker_env(settings)
    model = json.loads(output(*cmd, *profile, 'config', '--format', 'json', env=env))
    if model['name'] != compose_name(settings['PROJECT_NAME']):
        raise SystemExit('Unexpected Compose project.')
    running = set()
    raw = output(*cmd, '--profile', '*', 'ps', '-a', '--format', 'json', env=env)
    records = json.loads(raw) if raw.startswith('[') else [json.loads(line) for line in raw.splitlines()]
    for container in records:
        if container['State'] != 'running':
            continue
        for port in container.get('Publishers') or []:
            running.add((container['Service'], int(port.get('PublishedPort') or 0)))
    if check_ports:
        validate(settings, model, running)
    return model, records


def start(*, rebuild=False, publish_web=False):
    # Only make up may authorize a planned change, never a maintenance subprocess.
    confirm = os.environ.pop('CONFIRM_DATA_CHANGE', None)
    if confirm and (rebuild or publish_web):
        raise SystemExit('Use make up for a planned deployment identity change.')
    preflight(confirm_data_change=confirm)
    run(sys.executable, 'scripts/init-env.py', stdout=subprocess.DEVNULL)
    settings = environment()
    if settings['ENV_MODE'] != 'dev':
        raise SystemExit('make up is for local development only. ' + GUIDE)
    cmd = compose.checked(settings, starting=True, confirm_data_change=confirm)
    env = compose.docker_env(settings)
    model, records = inspect_stack(settings, cmd)
    current = release('current')
    ensure_images(settings, model, rebuild or current is None)
    # Image builds may take minutes. Check again immediately before touching the volumes.
    compose.check_owner(model['name'], starting=True, creating=True, confirm_data_change=confirm)
    run(*cmd, 'up', '-d', '--wait', *compose.INFRA, env=env)
    compose.remember(model['name'], ROOT)
    record = compose.deployment(model['name'], ROOT)
    if record and record['stage'] == 'ready' and record['mysql'] != database_identity(settings):
        raise SystemExit('MySQL identity or database names changed. ' + GUIDE)
    established = compose.established(model['name'], ROOT, record)
    stale_marker = established and STATE.exists()
    first = initialize_databases(settings, established=established)
    launch(settings, cmd, current, first, publish_web=publish_web, confirm_data_change=confirm,
           images={service: model['services'][service]['image'] for service in compose.INFRA},
           was_running=any(c['Service'] == 'admin-web' and c['State'] == 'running' for c in records))
    if first or stale_marker:
        STATE.unlink(missing_ok=True)
    print('Compose project: ' + model['name'])
    print('Admin: http://127.0.0.1:' + settings['GATEWAY_PORT'] + web_base(settings))
    if first:
        print(f'Login verified. User admin, initial password in {ENV_FILE} (ADMIN_BOOTSTRAP_PASSWORD).')
    else:
        print('Use your existing administrator account. Passwords and permissions were preserved.')
    print('Logs: make logs    Stop: make compose-down')


if __name__ == '__main__':
    try:
        with deployment_lock(), compose.project_lock(compose.local_project()):
            start(rebuild='--build' in sys.argv[1:], publish_web='--publish-web' in sys.argv[1:])
    except (OSError, RuntimeError, http.client.HTTPException, subprocess.CalledProcessError) as err:
        raise SystemExit(f'Startup stopped: {err}. Check Docker, {ENV_FILE} and make logs.')
