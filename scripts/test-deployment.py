"""Exercise the real local Make targets in a disposable checkout and Compose project."""
import http.client
import json
import os
from pathlib import Path
import re
import secrets
import shutil
import subprocess
import sys
import tempfile

import compose
from project import ENV_FILE, MINI, ROOT, compose_name, entries
import up
import web


def require(condition, message):
    if not condition:
        raise RuntimeError(message)


def sources(destination):
    # Include new source files being developed. Never stage user state, the Git
    # database, local credentials, package caches or files through symlinks.
    fixed = ['Makefile', 'go.mod', 'go.sum', '.dockerignore', '.env.example',
             'docs/openapi/admin.openapi.json', 'docs/openapi/app.openapi.json']
    fixed += ['web/admin/' + name for name in ('index.html', 'package.json', 'pnpm-lock.yaml', 'pnpm-workspace.yaml',
                                               'tsconfig.json', 'vite.config.ts', 'scripts/prepare-pdf-assets.mjs',
                                               'public/seed.svg')]
    fixed += ['scripts/' + name + '.py' for name in ('backup', 'compose', 'env', 'http_smoke', 'init-env', 'logs-smoke', 'member',
                                                      'ops', 'project', 'provision-member', 'smoke', 'stack', 'system',
                                                      'test-auth', 'test-rbac', 'test-member', 'up', 'web')]
    areas = {'apps': {'.go', '.yaml'}, 'cmd': {'.go'}, 'pkg': {'.go'},
             'services': {'.go', '.sql', '.conf', '.json', '.yaml'}, 'tests/fixtures': {'.go'},
             'deploy': {'.Dockerfile', '.yaml', '.sh', '.envsh', '.conf', '.alloy'},
             'web/admin/src': {'.ts', '.vue', '.css', '.svg'}}
    for area, suffixes in areas.items():
        for directory, children, files in os.walk(ROOT / area):
            children[:] = [name for name in children if not name.startswith('.') and name not in
                           ('node_modules', 'dist', 'coverage', 'logs', 'pdfjs', '__pycache__')]
            for name in files:
                if not name.startswith('.') and Path(name).suffix in suffixes:
                    fixed.append((Path(directory) / name).relative_to(ROOT))
    for name in fixed:
        source = ROOT / name
        require(source.resolve() == source and source.is_file(), f'Invalid deployment input: {name}')
        (destination / name).parent.mkdir(parents=True, exist_ok=True)
        shutil.copy2(source, destination / name)


class Deployment:
    def __init__(self, root):
        self.root = root
        self.data = compose.data_dir(root)
        self.base = 'e2e-' + secrets.token_hex(8)
        self.project = compose_name(self.base)
        # Do not inherit arbitrary Make flags, Compose selectors or a remote engine.
        self.env = {k: os.environ[k] for k in ('HOME', 'USER', 'LOGNAME', 'PATH', 'LANG', 'TMPDIR',
                                              'GOTOOLCHAIN', 'GOCACHE', 'GOMODCACHE') if k in os.environ}
        self.env.update(PROJECT_NAME=self.base, PYTHONDONTWRITEBYTECODE='1')
        context = self.run('docker', 'context', 'show')
        host = self.run('docker', 'context', 'inspect', context, '--format', '{{.Endpoints.docker.Host}}')
        require(host.startswith('unix://'), 'Deployment acceptance requires a local Docker socket.')
        self.env['DOCKER_CONTEXT'] = context

    def run(self, *args, stdin='', reject=None):
        # Logs may include credentials or HTTP response bodies. Report only the stage.
        result = subprocess.run(args, cwd=self.root, env=self.env, input=stdin, text=True,
                                capture_output=True, errors='replace')
        if reject:
            require(result.returncode and reject in result.stdout + result.stderr, f'Expected rejection: {reject}')
        else:
            if result.returncode:
                # Report failing test names but never log request bodies or credentials.
                names = re.findall(r'^\s*--- FAIL: (Test\w+)', result.stdout + result.stderr, re.M)
                tests = ' ' + ', '.join(sorted(set(names))) if names else ''
                if match := re.search(r'^Browser check failed at ([\u4e00-\u9fff]{2,12})$', result.stderr, re.M):
                    tests += ' ' + match[1]
                raise RuntimeError(f'Failed: {" ".join(args[:3])} (exit {result.returncode}){tests}')
        return result.stdout.strip()

    def dc(self, *args, stdin=''):
        return self.run(sys.executable, 'scripts/compose.py', *args, stdin=stdin)

    def resources(self, kind):
        # Images use Compose's project label. Runtime resources must also
        # belong to this checkout, including the workdir for each container.
        require(re.fullmatch(r'e2e-[a-f0-9]{16}(-mini)?', self.project), 'Invalid fixture identity.')
        label = 'com.docker.compose.project'
        if kind == 'image':
            tags = self.run('docker', 'image', 'ls', '--format', '{{.Repository}}:{{.Tag}}').splitlines()
            names = [tag for tag in tags if tag.startswith(self.project + '-')]
            for tag in names:
                owner = self.run('docker', 'image', 'inspect', '--format', '{{index .Config.Labels "' + label + '"}}', tag)
                require(owner == self.project and tag.endswith(':latest'), 'Unexpected image owner or tag.')
            return names
        if kind == 'container':
            key, owner = label + '.working_dir', str(self.root / 'deploy/compose')
            flags, field, prefix = ['-a'], '{{.Names}}', self.project + '-'
        else:
            key, owner = compose.OWNER, compose.checkout(self.root)
            flags, field, prefix = [], '{{.Name}}', self.project + '_'
        fmt = field + '|{{.Label "' + label + '"}}|{{.Label "' + key + '"}}'
        names = []
        for row in self.run('docker', kind, 'ls', *flags, '--format', fmt).splitlines():
            name, group, marker = row.split('|')
            if name.startswith(prefix) or group == self.project:
                require(name.startswith(prefix) and group == self.project and marker == owner,
                        f'Unexpected {kind} ownership. Refusing to operate on {name}.')
                names.append(name)
        return names

    def cleanup(self):
        containers, networks = self.resources('container'), self.resources('network')
        if containers or networks:
            self.run('make', 'compose-down')
        for kind in ('network', 'volume', 'image'):
            names = self.resources(kind)
            if names:
                self.run('docker', kind, 'rm', *names)
        self.check_empty()

    def check_empty(self):
        for kind in ('container', 'network', 'volume', 'image'):
            require(not self.resources(kind), f'Fixture {kind} already exists or was not removed.')

    def rebuild(self):
        # Reusing the same Compose tags would leave the first build untagged.
        require(not self.resources('container'), 'Stop the test deployment before rebuilding.')
        images = self.resources('image')
        if images:
            self.run('docker', 'image', 'rm', *images)
        self.run('make', 'rebuild')

    def config(self):
        settings = entries((self.root / ENV_FILE).read_text())
        require(settings['PROJECT_NAME'] == self.base, 'Unexpected project in generated config.')
        require(self.dc('port', 'gateway', '80') == '127.0.0.1:' + settings['GATEWAY_PORT'],
                'Gateway does not belong to fixture.')
        return settings

    def gateway_rotation(self):
        # Exercise the shipped script and nginx reopen without mounting any host logs.
        image = self.project + '-gateway:latest'
        require(image in self.resources('image'), 'Wrong gateway image owner.')
        self.run('docker', 'run', '--rm', '--network', 'none', '--entrypoint', 'sh',
                 '-e', 'LOG_MAX_SIZE_MB=1', '-e', 'LOG_MAX_BACKUPS=2', '-e', 'LOG_KEEP_DAYS=1',
                 image, '-ec', """
            mkdir -p /var/log/goseed
            cd /var/log/goseed
            echo 'events {} http {access_log /var/log/goseed/access.log; server {listen 8080; return 200 ok;}}' > /etc/nginx/nginx.conf
            nginx
            echo previous > access.log.1
            echo excess > access.log.3
            touch -t 200001010000 error.log.1 error.log.1.keep
            dd if=/dev/zero bs=1024 count=1024 >> access.log 2>/dev/null
            /docker-entrypoint.d/40-rotate-logs.sh --once
            test -s access.log.1
            test "$(cat access.log.2)" = previous
            test ! -e access.log.3
            test ! -e error.log.1
            test -e error.log.1.keep
            for attempt in 1 2 3 4 5; do
                wget -qO /dev/null http://127.0.0.1:8080/
                if [ -s access.log ]; then exit 0; fi
                sleep 1
            done
            exit 1
        """)
        print('PASS gateway log rotation, age and count limits, and writing after reopen', flush=True)

    def browser(self):
        settings = self.config()
        require(self.project + '-gateway-1' in self.resources('container'), 'Wrong gateway owner.')
        # Pass only the fixture's bootstrap password, never a dotenv or command-line secret.
        payload = dict(project=self.project, port=settings['GATEWAY_PORT'], base=web.web_base(settings),
                       password=settings['ADMIN_BOOTSTRAP_PASSWORD'])
        self.run('node', str(ROOT / 'web/admin/scripts/browser-deployment.mjs'), stdin=json.dumps(payload))
        print('PASS real browser login, navigation, list requests and logout via isolated gateway', flush=True)

    def integration(self):
        settings = self.config()
        require(not {'AUTH_SMOKE_URL', 'RBAC_SMOKE_URL', 'MEMBER_SMOKE'}.intersection(settings),
                'The deployment fixture must not override HTTP smoke targets.')
        # Check all published endpoints before letting host-side fixtures
        # open connections, including the separate account and queue paths.
        endpoints = [('mysql', 3306, 'MYSQL'), ('redis', 6379, 'REDIS'),
                     ('admin-api', 8081, 'ADMIN_API'), ('app-api', 8080, 'APP_API')]
        endpoints.append(('redis', 6379, 'QUEUE') if MINI else ('rabbitmq', 5672, 'RABBITMQ'))
        for service, port, key in endpoints:
            if service not in ('admin-api', 'app-api'):
                require(settings[key + '_HOST'] == '127.0.0.1', 'Integration tests require loopback hosts.')
            require(self.dc('port', service, str(port)) == '127.0.0.1:' + settings[key + '_PORT'],
                    f'Unexpected {key} binding outside deployment fixture.')
        for name in ('auth', 'rbac', 'member'):
            print(f'Running {name} integration and HTTP smoke with Go race detection ...', flush=True)
            self.run('make', 'test-' + name)
            self.run('make', name + '-smoke')
            print(f'PASS {name} integration and HTTP smoke in isolated project', flush=True)

    def markers(self, value, *, write=False):
        settings = self.config()
        for field in ('MYSQL_DATABASE', 'MEMBER_MYSQL_DATABASE'):
            name = settings[field]
            require(re.fullmatch(r'[a-z0-9_]+', name), 'Invalid test database name.')
            table = name + '.deployment_probe'
            sql = (f'CREATE TABLE IF NOT EXISTS {table} (id INT PRIMARY KEY, marker VARCHAR(32));'
                   f"REPLACE INTO {table} VALUES (1,'{value}');") if write else ''
            result = self.dc('exec', '-T', 'mysql', 'sh', '-ec', 'MYSQL_PWD="$MYSQL_ROOT_PASSWORD" exec mysql -uroot -NB',
                             stdin=sql + f'SELECT marker FROM {table} WHERE id=1;\n')
            require(result == value, f'Unexpected {field} sentinel.')
        redis = ['exec', '-T', 'redis', 'sh', '-ec',
                 'if [ -n "$REDIS_PASSWORD" ]; then export REDISCLI_AUTH="$REDIS_PASSWORD"; fi; '
                 'exec redis-cli -e --raw "$@"', 'redis-cli']
        if write:
            self.dc(*redis, 'SET', self.project, value)
        require(self.dc(*redis, 'GET', self.project) == value, 'Unexpected Redis sentinel.')
        if MINI:
            queue = [*redis, '-n', settings['QUEUE_DB']]
            if write:
                self.dc(*queue, 'SET', self.project + ':queue', value)
            require(self.dc(*queue, 'GET', self.project + ':queue') == value, 'Unexpected queue DB sentinel.')
        else:
            rabbit = ['exec', '-T', 'rabbitmq', 'rabbitmqctl', '-q']
            if write:
                self.dc(*rabbit, 'add_vhost', self.project + '-' + value)
            vhosts = set(self.dc(*rabbit, 'list_vhosts', 'name').splitlines())
            require(self.project + '-backup' in vhosts and
                    (self.project + '-newer' in vhosts) == (value == 'newer'), 'Unexpected RabbitMQ state.')
        record = compose.deployment(self.project, self.root)
        volume = compose.volume_name(self.project, 'files-data', record)
        require(volume in self.resources('volume'), 'Missing files volume.')
        service = self.dc('ps', '-q', 'system-rpc')
        mount = '{{range .Mounts}}{{if eq .Destination "/app/data/files"}}{{.Name}}{{end}}{{end}}'
        require(self.run('docker', 'inspect', '--format', mount, service) == volume, 'Wrong files volume mounted.')
        script = ('mkdir -p 20260101 && cat > 20260101/probe && ' if write else '') + 'cat 20260101/probe'
        result = self.run('docker', 'run', '--rm', '--pull=never', '--network=none', '--read-only', '-i',
                          '--user=65532:65532', '--mount', f'type=volume,src={volume},dst=/data,volume-nocopy',
                          '-w', '/data', '--entrypoint', 'sh', record['images']['redis'], '-ec', script, stdin=value)
        require(result == value, 'Unexpected file sentinel.')

    def web_rollout(self):
        """Both sides of a release switch must serve assets to already open tabs."""
        settings = self.config()
        live = self.data / 'admin-web/live'
        original = (live / 'current').resolve(strict=True)

        def processes():
            ids = self.dc('ps', '-q', 'gateway', 'admin-web').splitlines()
            require(len(ids) == 2, 'Expected a running gateway and admin-web.')
            state = self.run('docker', 'inspect', '--format', '{{.Id}} {{.State.StartedAt}}', *ids)
            return sorted(state.splitlines())

        def check_pair(current, previous):
            require((live / 'current').resolve(strict=True) == current and
                    (live / 'previous').resolve(strict=True) == previous, 'Unexpected web release pair.')
            require(processes() == before, 'Frontend publication restarted the gateway or admin-web.')
            # The publish command already checks the new HTML and bundle. Fetch
            # an entry script only the previous release can possibly provide.
            old = next((link[1:] for link in web.inspect_dist(previous)[1]
                        if link.endswith('.js') and not (current / link[1:]).exists()), None)
            require(old, 'Expected a distinct previous entry script.')
            conn = http.client.HTTPConnection('127.0.0.1', int(settings['GATEWAY_PORT']), timeout=10)
            try:
                conn.request('GET', web.web_base(settings) + old)
                response = conn.getresponse()
                require(response.status == 200 and response.read() == (previous / old).read_bytes(),
                        'The gateway did not retain the previous bundle.')
            finally:
                conn.close()

        before = processes()
        source = self.root / 'web/admin/src/main.ts'
        require(self.root != ROOT and source.resolve() == source, 'Expected a disposable Vue checkout.')
        content = source.read_bytes()
        try:
            source.write_bytes(content + b"\ndocument.documentElement.dataset.releaseProbe = 'ready'\n")
            self.run('make', 'web-publish')
        finally:
            source.write_bytes(content)
        published = (live / 'current').resolve(strict=True)
        check_pair(published, original)
        self.run('make', 'web-rollback')
        check_pair(original, published)
        print('PASS web publication and rollback kept both processes and the previous bundle', flush=True)

    def faults(self):
        pending = self.root / 'services/system/migrations/99999_pending.sql'
        require(not pending.exists(), 'Pending migration fixture conflicts with an existing file.')
        pending.write_text('-- synthetic unreleased migration\n')
        try:
            for target in ('preflight', 'up'):
                self.run('make', target, reject='Database migrations differ')
        finally:
            pending.unlink()
        print('PASS refused an unreviewed database upgrade', flush=True)
        settings = self.config()
        live = self.data / 'admin-web/live'
        original = live.resolve(strict=True)
        # Fail after the new release passed gateway validation. Only the scratch
        # checkout is edited, leaving the source and the Dockerfiles untouched.
        config, probe = self.root / ENV_FILE, self.root / 'scripts/logs-smoke.py'
        old_config, old_probe = config.read_text(), probe.read_text()
        try:
            config.write_text(re.sub(r'^ADMIN_WEB_PATH=.*$', 'ADMIN_WEB_PATH=/acceptance', old_config, flags=re.M))
            probe.write_text("raise SystemExit('expected deployment probe failure')\n")
            self.run('make', 'up', reject='expected deployment probe failure')
        finally:
            probe.write_text(old_probe)
            config.write_text(old_config)
        require(live.resolve(strict=True) == original, 'Web links did not roll back.')
        web.verify(settings, (live / 'current').resolve(strict=True))
        print('PASS restored previous web path and gateway assets after a late failure', flush=True)

    def exercise(self):
        print(f'Isolated deployment {self.project}: preflight, first build and login', flush=True)
        self.run('make', 'preflight')
        require(not (self.root / ENV_FILE).exists() and not self.data.exists(), 'Preflight wrote deployment state.')
        require('Login verified' in self.run('make', 'up'), 'First install did not exercise login.')
        require(self.config().get('REDIS_PASSWORD'), 'First install did not set a Redis password.')
        plain = ['exec', '-T', 'redis', 'redis-cli', '--raw']
        require('NOAUTH' in self.dc(*plain, 'PING'), 'Default Redis accepted an unauthenticated client.')
        self.markers('backup', write=True)
        # Rehearse both a legacy passwordless configuration and a custom password on the same data.
        path = self.root / ENV_FILE
        for password in ('', secrets.token_urlsafe(24) + ' #$"\\:end'):
            line = f"REDIS_PASSWORD='{password}'" if password else 'REDIS_PASSWORD='
            content, count = re.subn(r'^REDIS_PASSWORD=.*$', lambda _: line, path.read_text(), flags=re.M)
            require(count == 1, 'Missing or ambiguous Redis password setting.')
            path.write_text(content)
            self.run('make', 'up')
            require(self.config().get('REDIS_PASSWORD') == password, 'Startup changed the Redis password.')
            reply = self.dc(*plain, 'PING')
            require('NOAUTH' in reply if password else reply == 'PONG', 'Unexpected Redis authentication mode.')
            self.markers('backup')
        require('NOAUTH' in self.dc('exec', '-T', '-e', 'REDISCLI_AUTH=wrong', 'redis', 'redis-cli', '--raw', 'PING'),
                'Redis accepted an incorrect password.')
        up.verify_first_login(self.config())
        print('PASS Redis default authentication, legacy passwordless mode, custom password and data retention', flush=True)
        self.run('make', 'status')
        print('PASS first login, health, logging and persistent data on repeated startup', flush=True)
        self.gateway_rotation()
        self.web_rollout()
        if '--integration' in sys.argv:
            self.browser()
            self.integration()
        self.faults()
        self.run('make', 'backup', reject='make compose-down')
        self.run('make', 'compose-down')
        self.run('make', 'backup')
        archive, = (self.data / 'backups').iterdir()
        backup = 'BACKUP=' + str(archive.relative_to(self.root))
        confirm = 'CONFIRM=' + self.project
        self.run('make', 'verify-backup', backup)
        self.run('make', 'restore', backup, reject=confirm)
        self.rebuild()
        self.markers('backup')
        print('PASS rebuilt services and Vue with existing data', flush=True)
        self.markers('newer', write=True)
        self.run('make', 'restore', backup, confirm, reject='make compose-down')
        print('PASS cold backup, integrity checks, confirmation and live operations blocked', flush=True)
        for target, expected in [('restore', 'backup'), ('restore-rollback', 'newer')]:
            self.run('make', 'compose-down')
            self.run('make', target, confirm, *([backup] if target == 'restore' else []))
            self.run('make', 'preflight', 'up')
            self.markers(expected)
            up.verify_first_login(self.config())
            print(f'PASS {target}: login, both databases, Redis, queue state, files and service readiness', flush=True)


def main():
    with tempfile.TemporaryDirectory(prefix='deployment-acceptance-') as temporary:
        directory = Path(temporary).resolve()
        sources(directory)
        test = Deployment(directory)
        test.check_empty()
        try:
            test.exercise()
        finally:
            test.cleanup()
        print('PASS removed fixture containers, networks, volumes and local image tags')


if __name__ == '__main__':
    try:
        main()
    except (RuntimeError, OSError, ValueError, KeyError) as error:
        raise SystemExit(f'Deployment acceptance failed: {error}')
