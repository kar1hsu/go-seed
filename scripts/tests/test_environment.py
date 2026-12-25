import base64
import importlib.util
import json
import os
import runpy
from pathlib import Path
import shutil
import stat
import subprocess
import sys
import tempfile
import unittest
from unittest.mock import patch

ROOT = Path(__file__).resolve().parents[2]
sys.path.insert(0, str(ROOT / 'scripts'))
import compose
from project import ENV_FILE, MINI, compose_name
from env import SERVICE_CONFIGS, environment, prepare_logs, service_environment, validate_local
import stack
spec = importlib.util.spec_from_file_location('init_env', ROOT / 'scripts/init-env.py')
init_env = importlib.util.module_from_spec(spec)
spec.loader.exec_module(init_env)


class DevelopmentChecks(unittest.TestCase):
    def setUp(self):
        directory = tempfile.TemporaryDirectory()
        self.addCleanup(directory.cleanup)
        self.root = Path(directory.name)
        (self.root / 'scripts').mkdir()

    def test_foreign_log_group_blocks_start_but_not_offline_verification(self):
        settings = dict(ADMIN_BOOTSTRAP_PASSWORD='temporary', LOG_GID='48129')
        with patch('os.geteuid', return_value=501), patch('os.getegid', return_value=20), \
             patch('os.getgroups', return_value=[20, 101]):
            validate_local(settings, archive=True)
            with self.assertRaisesRegex(SystemExit, 'LOG_GID'):
                validate_local(settings)
            with self.assertRaisesRegex(SystemExit, 'LOG_GID'):
                prepare_logs(self.root, 48129)
            self.assertFalse((self.root / 'logs').exists())
            validate_local(dict(settings, LOG_GID='101'))

    def test_failed_log_chown_leaves_no_unwritable_directory_on_retry(self):
        logs = self.root / 'logs'
        existing = logs / 'admin-api'
        existing.mkdir(parents=True)
        file = existing / 'access.log'
        file.write_text('keep')
        gid = logs.stat().st_gid + 1
        with patch('os.getgroups', return_value=[gid]), patch('os.chown') as chown:
            chown.side_effect = PermissionError('denied')
            with self.assertRaises(PermissionError):
                prepare_logs(self.root, gid)
            self.assertFalse((logs / 'app-api').exists())
            chown.side_effect = None
            prepare_logs(self.root, gid)
        self.assertEqual((logs / 'app-api').stat().st_mode & 0o777, 0o770)
        self.assertEqual(file.read_text(), 'keep')

    def test_doctor_only_reports_missing_ai_references(self):
        shutil.copy(ROOT / 'scripts/doctor.sh', self.root / 'scripts')
        (self.root / 'tools').mkdir()
        # Keep this test independent of local tool versions and a running daemon.
        versions = (ROOT / 'tools/versions.env').read_text()
        (self.root / 'tools/versions.env').write_text(versions + """
go() { echo "go$GO_VERSION"; }
goctl() { echo "goctl version $GOCTL_VERSION"; }
protoc() { echo "libprotoc $PROTOC_VERSION"; }
protoc-gen-go() { echo "protoc-gen-go v$PROTOC_GEN_GO_VERSION"; }
protoc-gen-go-grpc() { echo "protoc-gen-go-grpc $PROTOC_GEN_GO_GRPC_VERSION"; }
node() { echo "v$NODE_VERSION"; }
pnpm() { echo "$PNPM_VERSION"; }
docker() { return 0; }
""")
        entries = ('.ai-context/go-zero/00-instructions.md', '.agents/skills/zero-skills/SKILL.md')
        command = ['bash', 'scripts/doctor.sh']
        for installed in ((), entries[:1], entries[1:], entries):
            with self.subTest(installed=installed):
                for name in installed:
                    entry = self.root / name
                    entry.parent.mkdir(parents=True, exist_ok=True)
                    entry.touch()
                output = subprocess.check_output(command, cwd=self.root, text=True)
                for name in entries:
                    self.assertEqual(name in output, name not in installed)
                    (self.root / name).unlink(missing_ok=True)
        with (self.root / 'tools/versions.env').open('a') as config:
            config.write('go() { echo wrong-version; }\n')
        result = subprocess.run(command, cwd=self.root, capture_output=True, text=True)
        self.assertNotEqual(result.returncode, 0)
        self.assertIn('wrong-version', result.stderr)

    def test_only_task_registry_composes_domain_jobs(self):
        check = self.root / 'scripts/check.py'
        shutil.copy(ROOT / 'scripts/check.py', check)
        for source, dependency, allowed in [
            ('services/worker/internal/svc', 'services/internal/jobs', True),
            ('services/scheduler', 'services/scheduler/internal/config', True),
            ('services/internal/jobs', 'services/report/jobs', True),
            ('services/internal/jobs', 'services/system/internal/model', False),
            ('services/worker', 'services/system/jobs', False),
            ('services/scheduler/internal/svc', 'services/system/rpc/system', False),
            ('services/system/jobs', 'services/internal/jobs', False),
            ('apps/admin/api', 'services/system/jobs', False),
            ('pkg/taskx', 'services/system/jobs', False),
        ]:
            imports = f'example.com/demo/{source} example.com/demo/{dependency}'
            with self.subTest(source=source, dependency=dependency), patch('builtins.print'), \
                 patch('subprocess.check_output', side_effect=['', imports, 'example.com/demo']):
                if allowed:
                    runpy.run_path(str(check))
                else:
                    with self.assertRaises(SystemExit):
                        runpy.run_path(str(check))

    def test_project_rules_are_independent_of_framework_link_checks(self):
        check = self.root / 'scripts/check.py'
        shutil.copy(ROOT / 'scripts/check.py', check)
        for name in ('AGENTS.md', 'AGENTS.override.md'):
            (self.root / name).write_text('[Team guide](private.md)')
        with patch('subprocess.check_output', return_value=''), patch('builtins.print'):
            runpy.run_path(str(check))
            (self.root / 'README.md').write_text('[Missing](missing.md)')
            with self.assertRaisesRegex(SystemExit, 'Broken relative link: README.md'):
                runpy.run_path(str(check))


class EnvironmentTests(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.tool_dir = tempfile.TemporaryDirectory()
        cls.keygen = str(Path(cls.tool_dir.name) / 'keygen')
        subprocess.run(['go', 'build', '-o', cls.keygen, './cmd/keygen'], cwd=ROOT, check=True)

    @classmethod
    def tearDownClass(cls):
        cls.tool_dir.cleanup()

    def setUp(self):
        clean = patch.dict(os.environ, PROJECT_NAME='')
        clean.start()
        self.addCleanup(clean.stop)
        self.directory = tempfile.TemporaryDirectory()
        self.addCleanup(self.directory.cleanup)
        self.root = Path(self.directory.name)
        (self.root / '.env.example').write_text((ROOT / '.env.example').read_text())
        command = patch.object(init_env, 'key_command', return_value=[self.keygen])
        command.start()
        self.addCleanup(command.stop)

    def test_renamed_module_scopes_compose_and_host_settings(self):
        (self.root / 'go.mod').write_text('module example.com/team/shop/v2\n')
        path = self.root / ENV_FILE
        # A copied example also picks up automatic defaults without overriding edits.
        path.write_text((self.root / '.env.example').read_text().replace('ADMIN_WEB_PATH=/admin', 'ADMIN_WEB_PATH=/ops'))
        init_env.initialize(self.root)
        first = path.read_bytes()
        env = environment(self.root)
        project = 'shop-mini' if MINI else 'shop'
        sql = project.replace('-', '_')
        self.assertEqual(env['PROJECT_NAME'], 'shop')
        self.assertEqual(env['APP_NAMESPACE'], project)
        web = service_environment(dict(env, VITE_PRIVATE_TOKEN='never'), 'web')
        self.assertEqual(web['VITE_PROJECT_NAME'], project)
        self.assertNotIn('VITE_PRIVATE_TOKEN', web)
        self.assertEqual(env['ADMIN_WEB_PATH'], '/ops')
        self.assertEqual(env['MYSQL_DATABASE'], sql + '_system')
        self.assertEqual(env['MYSQL_USER'], sql)
        self.assertEqual(env['MEMBER_MYSQL_DATABASE'], sql + '_member')
        self.assertEqual(env['MEMBER_MYSQL_USER'], sql + '_member')
        self.assertEqual(env['QUEUE_NAME'], sql + '_dev_tasks')
        if MINI:
            self.assertEqual(env['QUEUE_PORT'], env['REDIS_PORT'])
        else:
            self.assertEqual(env['RABBITMQ_USER'], sql)
        for domain in ('ADMIN', 'MEMBER'):
            self.assertIn('http://127.0.0.1:' + env['GATEWAY_PORT'], env[domain + '_ALLOWED_ORIGINS'].split(','))
        for service in ('admin-api', 'app-api'):
            self.assertEqual(service_environment(env, service)['PROJECT_NAME'], 'shop')
        clean = compose.docker_env(env)
        cmd = ['docker', 'compose', '--env-file', str(path), '-f', str(ROOT / 'deploy/compose/compose.yaml')]
        model = json.loads(subprocess.check_output(cmd + ['--profile', 'observability', 'config', '--format', 'json'], env=clean))
        self.assertEqual(model['name'], project)
        for resource in [*model['networks'].values(), *model['volumes'].values()]:
            self.assertTrue(resource['name'].startswith(project + '_'))
            self.assertEqual(resource['labels'][compose.OWNER], compose.checkout(ROOT))
        gateway = env['INGRESS_PREFIX'] + '.2'
        services = model['services']
        self.assertEqual(model['networks']['ingress']['ipam']['config'][0]['subnet'], env['INGRESS_PREFIX'] + '.0/28')
        self.assertEqual(services['gateway']['networks']['ingress']['ipv4_address'], gateway)
        for service in ('admin-api', 'app-api'):
            runtime = services[service]['environment']
            self.assertEqual(runtime['PROJECT_NAME'], 'shop')
            self.assertEqual(runtime['TRUSTED_PROXY_CIDRS'], gateway + '/32')
        for service in ('alloy', 'grafana'):
            self.assertEqual(services[service]['environment']['LOG_PROJECT'], project)
        self.assertEqual(services['grafana']['environment']['GF_AUTH_LOGIN_COOKIE_NAME'], project + '_grafana_session')
        for key, svc in [('GATEWAY_PORT', 'gateway'), ('MYSQL_PORT', 'mysql'), ('REDIS_PORT', 'redis'),
                         ('ADMIN_API_PORT', 'admin-api'), ('APP_API_PORT', 'app-api'), ('GRAFANA_PORT', 'grafana')]:
            self.assertEqual(str(services[svc]['ports'][0]['published']), env[key])
        (self.root / 'go.mod').write_text('module new-location\n')
        init_env.initialize(self.root)
        self.assertEqual(first, path.read_bytes())
        with patch.dict(os.environ, PROJECT_NAME='foreign'), self.assertRaisesRegex(SystemExit, 'belongs to'):
            init_env.initialize(self.root)
        self.assertEqual(first, path.read_bytes())

    def test_existing_queue_and_task_ports_survive_reinitialization(self):
        (self.root / 'go.mod').write_text('module example.com/team/store\n')
        init_env.initialize(self.root)
        path = self.root / ENV_FILE
        values = environment(self.root)
        previous = values['QUEUE_NAME'].removesuffix('_tasks') + '_system'
        path.write_text(path.read_text().replace('QUEUE_NAME=' + values['QUEUE_NAME'], 'QUEUE_NAME=' + previous))
        init_env.initialize(self.root)
        actual = environment(self.root)
        self.assertEqual(actual['QUEUE_NAME'], previous)
        for name in ('worker', 'scheduler'):
            scoped = service_environment(actual, name)
            key = name.upper() + '_PORT'
            self.assertEqual(scoped[key], values[key])
            if name == 'worker' or MINI:
                self.assertEqual(scoped['QUEUE_NAME'], previous)

    def test_preserve_existing_resource_definitions_in_compose(self):
        init_env.initialize(self.root)
        settings = environment(self.root)
        args = ['docker', 'compose', '--env-file', str(self.root / ENV_FILE),
                '-f', str(ROOT / 'deploy/compose/compose.yaml')]
        override = compose.existing_resources({'network': {'default', 'web', 'ingress'},
                                               'volume': {'mysql-data'}}, self.root)
        model = json.loads(subprocess.check_output([*args, *override, 'config', '--format', 'json'],
                                                    env=compose.docker_env(settings)))
        for resource in [*model['networks'].values(), model['volumes']['mysql-data']]:
            self.assertNotIn(compose.OWNER, resource.get('labels', {}))
        self.assertTrue(model['networks']['web']['internal'])
        self.assertEqual(model['networks']['ingress']['ipam']['config'][0]['subnet'], settings['INGRESS_PREFIX'] + '.0/28')
        self.assertEqual(model['volumes']['redis-data']['labels'][compose.OWNER], compose.checkout(ROOT))

    def test_explicit_name_and_ports_override_automatic_selection(self):
        path = self.root / ENV_FILE
        path.write_text('PROJECT_NAME=shop-ci\nGATEWAY_PORT=45001\nQUEUE_NAME=custom_system\n'
                        'INGRESS_PREFIX=192.168.109\nAPP_NAMESPACE=override\nREDIS_PORT=45002\n')
        init_env.initialize(self.root)
        env = environment(self.root)
        self.assertEqual(env['APP_NAMESPACE'], 'override')
        self.assertEqual(env['QUEUE_NAME'], 'custom_system')
        self.assertEqual(env['INGRESS_PREFIX'], '192.168.109')
        self.assertEqual(env['REDIS_PORT'], '45002')
        if MINI:
            self.assertEqual(env['QUEUE_PORT'], '45002')
        for kind in ('ADMIN', 'MEMBER'):
            self.assertIn('http://127.0.0.1:45001', env[kind + '_ALLOWED_ORIGINS'])

    def test_legacy_install_keeps_credentials_and_all_existing_identifiers(self):
        path = self.root / ENV_FILE
        init_env.initialize(self.root)
        old = '\n'.join(line for line in path.read_text().splitlines()
                        if not line.startswith(('PROJECT_NAME=', 'INGRESS_PREFIX=', 'GRAFANA_COOKIE_NAME='))) + '\n'
        path.write_text(old)
        (self.root / 'go.mod').write_text('module example.org/team/renamed\n')
        self.assertEqual(environment(self.root)['PROJECT_NAME'], 'goseed')
        init_env.initialize(self.root)
        updated = init_env.entries(path.read_text())
        self.assertEqual(updated['PROJECT_NAME'], 'goseed')
        for key, value in init_env.entries(old).items():
            self.assertEqual(updated[key], value, key)

    def test_local_password_defaults_are_development_only(self):
        init_env.initialize(self.root)
        path = self.root / ENV_FILE
        text = path.read_text()
        values = init_env.entries(text)
        self.assertEqual(values['ADMIN_BOOTSTRAP_PASSWORD'], 'admin123')
        self.assertEqual(values['MYSQL_ROOT_PASSWORD'], 'root')
        self.assertEqual(values['ADMIN_WEB_PATH'], '/admin')
        self.assertNotEqual(values['MYSQL_PASSWORD'], values['MEMBER_MYSQL_PASSWORD'])
        self.assertGreaterEqual(len(values['MEMBER_MYSQL_PASSWORD']), 20)
        production = text.replace('ENV_MODE=dev', 'ENV_MODE=pro')
        for key, config in (('ADMIN_BOOTSTRAP_PASSWORD', production),
                            ('MYSQL_ROOT_PASSWORD', production.replace('BOOTSTRAP_PASSWORD=admin123', 'BOOTSTRAP_PASSWORD=changed-password'))):
            with self.subTest(key=key), self.assertRaisesRegex(SystemExit, key):
                path.write_text(config)
                init_env.initialize(self.root)
            self.assertEqual(path.read_text(), config)

    def test_bootstrap_password_bounds(self):
        path = self.root / ENV_FILE
        for password in ['admin', '字' * 7, '字' * 25, 'a' * 73]:
            text = f'ENV_MODE=dev\nADMIN_BOOTSTRAP_PASSWORD={password}\n'
            path.write_text(text)
            with self.assertRaisesRegex(SystemExit, 'ADMIN_BOOTSTRAP_PASSWORD'):
                init_env.initialize(self.root)
            self.assertEqual(path.read_text(), text)
        path.write_text('ADMIN_BOOTSTRAP_PASSWORD=' + '字' * 8 + '\n')
        init_env.initialize(self.root)
        self.assertEqual(init_env.entries(path.read_text())['ADMIN_BOOTSTRAP_PASSWORD'], '字' * 8)

    def test_env_mode_matches_across_processes_and_compose(self):
        path = self.root / ENV_FILE
        path.write_text('ENV_MODE=pro\nMYSQL_ROOT_PASSWORD=nondefault-root\nADMIN_BOOTSTRAP_PASSWORD=nondefault-login\n')
        init_env.initialize(self.root)
        source = environment(self.root)
        clean = {k: v for k, v in os.environ.items() if k not in init_env.entries(path.read_text())}
        command = ['docker', 'compose', '--env-file', str(path), '-f', str(ROOT / 'deploy/compose/compose.yaml')]
        services = json.loads(subprocess.check_output(command + ['config', '--format', 'json'], env=clean))['services']
        for name in (*stack.TRACED, 'worker', 'scheduler'):
            with self.subTest(service=name):
                self.assertEqual(service_environment(source, name)['ENV_MODE'], 'pro')
                self.assertEqual(services[name]['environment']['ENV_MODE'], 'pro')
        for name in ('member-command', 'system-command'):
            self.assertEqual(service_environment(source, name)['ENV_MODE'], 'pro')
        self.assertNotIn('ENV_MODE', service_environment(source, 'web'))
        for name in ('admin-web', 'gateway', 'mysql', 'redis'):
            self.assertNotIn('ENV_MODE', services[name].get('environment', {}))

    def test_file_log_limits_are_scoped_and_validated(self):
        keys = {'LOG_MAX_SIZE_MB': '17', 'LOG_MAX_BACKUPS': '2', 'LOG_KEEP_DAYS': '3'}
        path = self.root / ENV_FILE
        path.write_text(''.join(f'{k}={v}\n' for k, v in keys.items()))
        init_env.initialize(self.root)
        settings = environment(self.root)
        saved = init_env.entries(path.read_text())
        clean = {k: v for k, v in os.environ.items() if k not in saved and not k.startswith('COMPOSE_')}
        cmd = ['docker', 'compose', '--env-file', str(path), '-f', str(ROOT / 'deploy/compose/compose.yaml'),
               'config', '--format', 'json']
        services = json.loads(subprocess.check_output(cmd, env=clean))['services']
        for name in SERVICE_CONFIGS:
            actual = service_environment(settings, name)
            self.assertEqual({k: actual[k] for k in keys}, keys)
            if name in ('worker', 'scheduler'):
                self.assertEqual(services[name]['build']['target'], 'task')
        for name in ('web', 'system-command', 'member-command'):
            self.assertFalse(keys.keys() & service_environment(settings, name).keys())
        for name, service in services.items():
            actual = service.get('environment', {})
            expected = keys if name in SERVICE_CONFIGS or name == 'gateway' else {}
            self.assertEqual({k: actual[k] for k in keys if k in actual}, expected, name)
        for key, bad in [('LOG_KEEP_DAYS', '0'), ('LOG_MAX_SIZE_MB', '10241'),
                         ('LOG_MAX_BACKUPS', '1001'), ('LOG_KEEP_DAYS', '01'), ('LOG_MAX_SIZE_MB', '')]:
            original = f'{key}={bad}\n'
            path.write_text(original)
            with self.assertRaisesRegex(SystemExit, key):
                init_env.initialize(self.root)
            self.assertEqual(path.read_text(), original)
            with self.assertRaisesRegex(SystemExit, key):
                environment(self.root)

    def test_fresh_redis_password_is_random_and_stable(self):
        init_env.initialize(self.root)
        first = (self.root / ENV_FILE).read_bytes()
        source = environment(self.root)
        password = source['REDIS_PASSWORD']
        self.assertRegex(password, r'^[A-Za-z0-9_-]{43}$')
        for key in ('MYSQL_PASSWORD', 'MEMBER_MYSQL_PASSWORD', 'RABBITMQ_PASSWORD'):
            self.assertNotEqual(password, source.get(key))
        if MINI:
            for name in ('worker', 'scheduler'):
                self.assertEqual(service_environment(source, name)['QUEUE_PASSWORD'], password)
        init_env.initialize(self.root)
        self.assertEqual((self.root / ENV_FILE).read_bytes(), first)
        other = self.root / 'other'
        other.mkdir()
        shutil.copy(self.root / '.env.example', other)
        init_env.initialize(other)
        self.assertNotEqual(environment(other)['REDIS_PASSWORD'], password)

    def test_existing_passwordless_redis_stays_passwordless(self):
        path = self.root / ENV_FILE
        for original in ('REDIS_PASSWORD=\n', 'ENV_MODE=dev\n', (self.root / '.env.example').read_text()):
            with self.subTest(original=original.splitlines()[0]):
                path.write_text(original)
                init_env.initialize(self.root)
                source = environment(self.root)
                self.assertEqual(source['REDIS_PASSWORD'], '')
                if MINI:
                    self.assertEqual(source['QUEUE_PASSWORD'], '')

    def test_custom_redis_password_is_preserved_and_scoped_to_redis_clients(self):
        path = self.root / ENV_FILE
        password = 'cache #$"\\:end'
        path.write_text(f"REDIS_PASSWORD='{password}'\n")
        init_env.initialize(self.root)
        with patch.dict(os.environ, REDIS_PASSWORD='foreign', QUEUE_PASSWORD='foreign'):
            source = environment(self.root)
            command = ['docker', 'compose', '--env-file', str(path), '-f', str(ROOT / 'deploy/compose/compose.yaml'),
                       '--profile', 'observability', 'config', '--format', 'json']
            services = json.loads(subprocess.check_output(command, env=compose.docker_env(source)))['services']
        self.assertEqual(source['REDIS_PASSWORD'], password)
        clients = {'system-rpc': 'REDIS_PASSWORD', 'member-rpc': 'REDIS_PASSWORD',
                   'scheduler': 'QUEUE_PASSWORD' if MINI else 'REDIS_PASSWORD'}
        if MINI:
            clients['worker'] = 'QUEUE_PASSWORD'
        for name in (*stack.TRACED, 'worker', 'scheduler', 'web', 'system-command', 'member-command'):
            values = service_environment(source, name)
            expected = {clients[name]: password} if name in clients else {}
            self.assertEqual({k: v for k, v in values.items() if k in ('REDIS_PASSWORD', 'QUEUE_PASSWORD')},
                             expected, name)
        clients['redis'] = 'REDIS_PASSWORD'
        for name, service in services.items():
            # Compose escapes dollars for interpolation when it serializes the model.
            values = service.get('environment', {})
            expected = {clients[name]: password} if name in clients else {}
            actual = {k: v.replace('$$', '$') for k, v in values.items() if k in ('REDIS_PASSWORD', 'QUEUE_PASSWORD')}
            self.assertEqual(actual, expected, name)
            for key in ('command', 'healthcheck'):
                self.assertNotIn(password, str(service.get(key, '')).replace('$$', '$'), name)

    def test_migration_commands_do_not_receive_redis_credentials(self):
        init_env.initialize(self.root)
        source = dict(environment(self.root), REDIS_PASSWORD='cache-secret', QUEUE_PASSWORD='queue-secret')
        for domain in ('member', 'system'):
            script = ROOT / 'scripts' / (domain + '.py')
            with self.subTest(domain=domain), patch.object(sys, 'argv', [str(script), '--compose', 'migrate']), \
                 patch('env.environment', return_value=source), patch('compose.checked', return_value=['docker', 'compose']), \
                 patch('subprocess.run') as run:
                runpy.run_path(str(script))
                command = run.call_args.args[0]
                self.assertIn('REDIS_PASSWORD=', command)
                self.assertNotIn('cache-secret', command)
                self.assertNotIn('REDIS_PASSWORD', run.call_args.kwargs['env'])

    def test_namespace_and_web_path_reach_only_their_consumers(self):
        path = self.root / ENV_FILE
        path.write_text('APP_NAMESPACE=demo-shop\nADMIN_WEB_PATH=/ops/console/\n')
        init_env.initialize(self.root)
        source = environment(self.root)
        self.assertEqual(service_environment(source, 'web')['ADMIN_WEB_PATH'], '/ops/console')
        self.assertNotIn('APP_NAMESPACE', service_environment(source, 'web'))
        clean = {k: v for k, v in os.environ.items() if k not in init_env.entries(path.read_text())}
        command = ['docker', 'compose', '--env-file', str(path), '-f', str(ROOT / 'deploy/compose/compose.yaml')]
        services = json.loads(subprocess.check_output(command + ['config', '--format', 'json'], env=clean))['services']
        for name in stack.TRACED:
            self.assertEqual(service_environment(source, name)['APP_NAMESPACE'], 'demo-shop')
            self.assertEqual(services[name]['environment']['APP_NAMESPACE'], 'demo-shop')
            self.assertNotIn('ADMIN_WEB_PATH', services[name]['environment'])
        self.assertEqual(services['admin-web']['environment']['ADMIN_WEB_PATH'], '/ops/console/')
        self.assertNotIn('APP_NAMESPACE', services['admin-web']['environment'])
        self.assertNotIn('ADMIN_WEB_PATH', services['gateway'].get('environment', {}))
        for name in ('', '_app', 'a:b', '123demo', 'a' * 49):
            with self.subTest(name=name), self.assertRaisesRegex(SystemExit, 'APP_NAMESPACE'):
                path.write_text(f'APP_NAMESPACE={name}\n')
                init_env.initialize(self.root)

    def test_member_provisioning_accepts_custom_project_and_rejects_unsafe_names(self):
        base = dict(PROJECT_NAME='shop', MYSQL_DATABASE='shop_system', MYSQL_USER='shop', MYSQL_ROOT_PASSWORD='root',
                    MEMBER_MYSQL_DATABASE='shop_member', MEMBER_MYSQL_USER='shop_member',
                    MEMBER_MYSQL_PASSWORD='generated-test-only-password')
        script = str(ROOT / 'scripts/provision-member.py')
        with patch('env.environment', return_value=base.copy()), patch('builtins.print'), patch('compose.check_owner', return_value={}), patch('compose.deployment', return_value=None), \
             patch('subprocess.run') as run:
            run.return_value.returncode = 0
            runpy.run_path(script)
            self.assertIn('CREATE DATABASE IF NOT EXISTS `shop_member`', run.call_args.kwargs['input'])
            self.assertNotIn(base['MEMBER_MYSQL_PASSWORD'], run.call_args.args[0])
        for key, value in [('MEMBER_MYSQL_DATABASE', 'mysql'), ('MEMBER_MYSQL_USER', 'root'),
                           ('MEMBER_MYSQL_DATABASE', 'invalid`_member'), ('MEMBER_MYSQL_USER', 'a' * 26 + '_member'),
                           ('MYSQL_DATABASE', 'shop_member'), ('MYSQL_USER', 'shop_member')]:
            with self.subTest(key=key, value=value), patch('env.environment', return_value={**base, key: value}), \
                 patch('subprocess.run') as run, self.assertRaises(SystemExit):
                runpy.run_path(script)
            run.assert_not_called()

    def test_initialization_preserves_keys_passwords_and_custom_values(self):
        path = self.root / ENV_FILE
        path.write_text('MYSQL_PASSWORD="keep this password"\nADMIN_BOOTSTRAP_PASSWORD=unchanged\nTZ=UTC\nCUSTOM_VALUE=keep\nADMIN_TOKEN_SECRET=legacy-secret\n')
        init_env.initialize(self.root)
        first = path.read_text()
        values = init_env.entries(first)
        self.assertEqual(values['MYSQL_PASSWORD'], 'keep this password')
        self.assertEqual(values['ADMIN_BOOTSTRAP_PASSWORD'], 'unchanged')
        self.assertEqual(values['GRAFANA_ADMIN_USER'], 'admin')
        self.assertTrue(values['GRAFANA_ADMIN_PASSWORD'])
        self.assertTrue(values['RABBITMQ_PASSWORD'])
        self.assertNotIn(values['RABBITMQ_PASSWORD'], [values['GRAFANA_ADMIN_PASSWORD'], values['MYSQL_PASSWORD']])
        self.assertNotEqual(values['GRAFANA_ADMIN_PASSWORD'], values['ADMIN_BOOTSTRAP_PASSWORD'])
        self.assertEqual(values['TZ'], 'UTC')
        self.assertEqual(values['CUSTOM_VALUE'], 'keep')
        for prefix, ports in [('ADMIN', ['WEB_PORT','GATEWAY_PORT','ADMIN_API_PORT']), ('MEMBER',['GATEWAY_PORT','APP_API_PORT'])]:
            self.assertEqual(set(values[prefix + '_ALLOWED_ORIGINS'].split(',')),
                             {f'http://{host}:{values[key]}' for host in ('127.0.0.1','localhost') for key in ports})
        self.assertEqual(values['ADMIN_TOKEN_SECRET'], 'legacy-secret')
        self.assertEqual(stat.S_IMODE(path.stat().st_mode), 0o600)
        self.assertNotEqual(values['ADMIN_TOKEN_PUBLIC_KEY'], values['MEMBER_TOKEN_PUBLIC_KEY'])
        self.assertNotEqual(values['ADMIN_REFRESH_KEY'], values['MEMBER_REFRESH_KEY'])
        for domain in ('ADMIN', 'MEMBER'):
            for suffix, size in [('TOKEN_PRIVATE_KEY', 64), ('TOKEN_PUBLIC_KEY', 32), ('REFRESH_KEY', 32)]:
                value = values[f'{domain}_{suffix}']
                self.assertEqual(len(base64.urlsafe_b64decode(value + '=' * (-len(value) % 4))), size)
        init_env.initialize(self.root)
        self.assertEqual(path.read_text(), first)

    def test_grafana_uses_configured_credentials_only_in_its_own_container(self):
        path = self.root / ENV_FILE
        path.write_text('GRAFANA_ADMIN_USER=observer\nGRAFANA_ADMIN_PASSWORD="custom test password"\n')
        init_env.initialize(self.root)
        env = {k: v for k, v in os.environ.items() if not k.startswith('GRAFANA_ADMIN_')}
        cmd = ['docker', 'compose', '--env-file', str(path), '-f', str(ROOT / 'deploy/compose/compose.yaml')]
        services = json.loads(subprocess.check_output(
            cmd + ['--profile', 'observability', 'config', '--format', 'json'], env=env))['services']
        grafana = services['grafana']['environment']
        self.assertEqual(grafana['GF_SECURITY_ADMIN_USER'], 'observer')
        self.assertEqual(grafana['GF_SECURITY_ADMIN_PASSWORD'], 'custom test password')
        self.assertEqual(grafana['GF_AUTH_ANONYMOUS_ENABLED'], 'false')
        self.assertEqual(grafana['GF_AUTH_DISABLE_LOGIN_FORM'], 'false')
        for name, service in services.items():
            if name != 'grafana':
                self.assertNotIn('custom test password', service.get('environment', {}).values(), name)

        # An older .env without Grafana credentials still supports the default profile.
        path.write_text('\n'.join(line for line in path.read_text().splitlines()
                                  if not line.startswith('GRAFANA_ADMIN_')) + '\n')
        self.assertNotIn('grafana', subprocess.check_output(cmd + ['config', '--services'], env=env, text=True).splitlines())

    def test_corrupt_existing_pair_does_not_rewrite_env(self):
        init_env.initialize(self.root)
        path = self.root / ENV_FILE
        values = init_env.entries(path.read_text())
        broken = path.read_text().replace(values['ADMIN_TOKEN_PUBLIC_KEY'], values['MEMBER_TOKEN_PUBLIC_KEY'])
        path.write_text(broken)
        with self.assertRaises(SystemExit):
            init_env.initialize(self.root)
        self.assertEqual(path.read_text(), broken)

    def test_private_material_only_reaches_its_issuer(self):
        init_env.initialize(self.root)
        source = {**os.environ, **init_env.entries((self.root / ENV_FILE).read_text()),
                  'ADMIN_TOKEN_SECRET': 'old', 'MEMBER_TOKEN_SECRET': 'old', 'UNRELATED_SECRET': 'hidden'}
        allowed = {
            'system-rpc': {'ADMIN_TOKEN_PUBLIC_KEY', 'ADMIN_TOKEN_PRIVATE_KEY', 'ADMIN_REFRESH_KEY'},
            'member-rpc': {'MEMBER_TOKEN_PUBLIC_KEY', 'MEMBER_TOKEN_PRIVATE_KEY', 'MEMBER_REFRESH_KEY'},
            'admin-api': {'ADMIN_TOKEN_PUBLIC_KEY'},
            'app-api': {'MEMBER_TOKEN_PUBLIC_KEY'},
            'worker': set(), 'scheduler': set(), 'web': set(),
            'system-command': set(), 'member-command': set(),
        }
        credentials = {key for key in source if '_TOKEN_' in key or key.endswith('_REFRESH_KEY')}
        for service, expected in allowed.items():
            with self.subTest(service=service):
                actual = service_environment(source, service)
                self.assertEqual(set(actual) & credentials, expected)
                self.assertNotIn('UNRELATED_SECRET', actual)
                self.assertEqual('RABBITMQ_PASSWORD' in actual, service == 'worker')
                self.assertNotIn('ADMIN_BOOTSTRAP_PASSWORD', actual)
                self.assertNotIn('MYSQL_ROOT_PASSWORD', actual)
                self.assertEqual(actual['TZ'], source['TZ'])
                self.assertIn('PATH', actual)
        for command, domain in [('system-command', 'SYSTEM'), ('member-command', 'MEMBER')]:
            scoped = service_environment(source, command)
            # The config loader interpolates the whole YAML before selecting
            # MySQL fields; missing address variables previously produced ':'.
            for field in (domain + '_RPC_HOST', domain + '_RPC_PORT', 'REDIS_HOST', 'REDIS_PORT'):
                self.assertTrue(scoped.get(field), command + ' is missing ' + field)
            self.assertFalse(any('SECRET' in key for key in scoped))
        web = service_environment(source, 'web')
        self.assertFalse(any('PASSWORD' in key or 'SECRET' in key or key.endswith('_KEY') for key in web))

    def test_cross_domain_public_key_cannot_be_used_for_refresh(self):
        init_env.initialize(self.root)
        path = self.root / ENV_FILE
        values = init_env.entries(path.read_text())
        broken = path.read_text().replace(values['ADMIN_REFRESH_KEY'], values['MEMBER_TOKEN_PUBLIC_KEY'])
        path.write_text(broken)
        with self.assertRaises(SystemExit):
            init_env.initialize(self.root)
        self.assertEqual(path.read_text(), broken)

    def test_host_trace_endpoint_overrides_dotenv_without_reaching_containers(self):
        init_env.initialize(self.root)
        dotenv = self.root / ENV_FILE
        dotenv.write_text(dotenv.read_text() + '\nOTEL_ENDPOINT=127.0.0.1:14317\n')
        with patch.dict(os.environ, clear=True):
            self.assertEqual(environment(self.root)['OTEL_ENDPOINT'], '127.0.0.1:14317')
        for override in ('127.0.0.1:54317', ''):
            with self.subTest(override=override), patch.dict(os.environ, OTEL_ENDPOINT=override):
                source = environment(self.root)
                for name in ('admin-api', 'app-api', 'system-rpc', 'member-rpc'):
                    self.assertEqual(service_environment(source, name)['OTEL_ENDPOINT'], override)
                self.assertNotIn('OTEL_ENDPOINT', service_environment(source, 'web'))

        cmd = ['docker', 'compose', '--env-file', str(dotenv), '-f', str(ROOT / 'deploy/compose/compose.yaml'),
               '--profile', 'observability', 'config', '--format', 'json']
        for container_endpoint in ('', 'alloy:4317', 'internal-collector:4317'):
            with self.subTest(container_endpoint=container_endpoint):
                shell = dict(os.environ, OTEL_ENDPOINT='127.0.0.1:54317',
                             COMPOSE_OTEL_ENDPOINT=container_endpoint)
                services = json.loads(subprocess.check_output(cmd, env=shell, text=True))['services']
                for name in ('admin-api', 'app-api', 'system-rpc', 'member-rpc'):
                    self.assertEqual(services[name]['environment']['OTEL_ENDPOINT'], container_endpoint)

    def test_compose_observability_and_dependencies_restart_with_applications(self):
        raw = subprocess.check_output([
            'docker', 'compose', '--env-file', '/dev/null', '-f', str(ROOT / 'deploy/compose/compose.yaml'),
            '--profile', 'observability', 'config', '--no-interpolate', '--no-normalize', '--format', 'json',
        ], text=True)
        services = json.loads(raw)['services']
        for name in ('alloy', 'loki', 'tempo', 'grafana', 'mysql', 'redis', 'rabbitmq'):
            self.assertEqual(services[name]['restart'], 'unless-stopped', name)

    def test_replica_counts_survive_regular_and_observability_up(self):
        init_env.initialize(self.root)
        dotenv = self.root / ENV_FILE
        clean = {k: v for k, v in os.environ.items() if k not in init_env.entries(dotenv.read_text())}
        cmd = ['docker', 'compose', '--env-file', str(dotenv), '-f', str(ROOT / 'deploy/compose/compose.yaml')]
        for worker, scheduler in [(1, 1), (3, 2)]:
            if worker != 1:
                dotenv.write_text(dotenv.read_text().replace('WORKER_REPLICAS=1', 'WORKER_REPLICAS=3')
                                  .replace('SCHEDULER_REPLICAS=1', 'SCHEDULER_REPLICAS=2'))
                init_env.initialize(self.root)
            for profile in [[], ['--profile', 'observability']]:
                raw = subprocess.check_output(cmd + profile + ['config', '--format', 'json'], env=clean, text=True)
                services = json.loads(raw)['services']
                self.assertEqual(services['worker']['deploy']['replicas'], worker)
                self.assertEqual(services['scheduler']['deploy']['replicas'], scheduler)

    def test_compose_key_distribution_matches_local_processes(self):
        # Structural check uses Compose's actual YAML merger/interpolator, without
        # starting containers and without printing secrets to the test output.
        init_env.initialize(self.root)
        env_file = str(self.root / ENV_FILE)
        clean = {key: value for key, value in os.environ.items() if key not in init_env.entries((ROOT / '.env.example').read_text())}
        output = subprocess.check_output(['docker', 'compose', '--env-file', env_file, '-f', str(ROOT / 'deploy/compose/compose.yaml'), 'config', '--format', 'json'], env=clean, text=True)
        services = json.loads(output)['services']
        source = init_env.entries((self.root / ENV_FILE).read_text())
        for name, config in SERVICE_CONFIGS.items():
            with self.subTest(name=name):
                app = services[name]
                directory = Path(config).parent.parent.as_posix()
                self.assertTrue((ROOT / config).is_file())
                self.assertEqual(app['build']['args']['SERVICE_PATH'], directory)
                self.assertEqual(app['command'], ['-f', config])
        for name in ('worker', 'scheduler'):
            with self.subTest(name=name):
                app = services[name]
                self.assertEqual(SERVICE_CONFIGS[name], f'services/{name}/etc/{name}.yaml')
                self.assertTrue((ROOT / 'services' / name / 'main.go').is_file())
                self.assertNotIn('system-rpc', app['depends_on'])
                self.assertFalse({'ADMIN_RPC_SECRET', 'MEMBER_SYSTEM_RPC_SECRET'} & app['environment'].keys())
                self.assertIn(name.upper() + '_PORT', service_environment(source, name))
        self.assertEqual(services['worker']['environment']['QUEUE_NAME'], source['QUEUE_NAME'])
        if MINI:
            self.assertEqual(services['scheduler']['environment']['QUEUE_NAME'], source['QUEUE_NAME'])
            self.assertNotIn('MYSQL_PASSWORD', services['scheduler']['environment'])
        else:
            self.assertNotIn('RABBITMQ_PASSWORD', services['scheduler']['environment'])
        for name, service in services.items():
            self.assertEqual(source['RABBITMQ_PASSWORD'] in service.get('environment', {}).values(),
                             name in ('rabbitmq', 'worker'), name)
        for name in ('worker', 'scheduler'):
            ports = services[name]['ports']
            self.assertEqual(ports[0]['host_ip'], '127.0.0.1')
            self.assertFalse(ports[0].get('published'))
            self.assertNotIn('container_name', services[name])
        self.assertIn('rabbitmq', services['worker']['depends_on'])
        self.assertIn('redis', services['scheduler']['depends_on'])
        self.assertIn('mysql', services['scheduler']['depends_on'])
        for service in ('system-rpc', 'member-rpc', 'admin-api', 'app-api', 'worker', 'scheduler'):
            actual = services[service]['environment']
            expected = service_environment(source, service)
            keys = lambda env: {key for key in env if '_TOKEN_' in key or key.endswith('_REFRESH_KEY')}
            self.assertEqual(keys(actual), keys(expected))

    def test_compose_group_file_logs_and_observability_isolation(self):
        other = self.root / ('.env' if ENV_FILE == '.env.mini' else '.env.mini')
        other.write_text('ADMIN_BOOTSTRAP_PASSWORD=must-not-inherit\n')
        with self.assertRaises(SystemExit):
            environment(self.root)
        init_env.initialize(self.root)
        with patch.dict(os.environ, clear=True):
            values = environment(self.root)
        self.assertNotEqual(values['ADMIN_BOOTSTRAP_PASSWORD'], 'must-not-inherit')
        self.assertEqual(other.read_text(), 'ADMIN_BOOTSTRAP_PASSWORD=must-not-inherit\n')
        self.assertEqual(values['GRAFANA_ENABLED'], 'false')
        PROJECT = compose_name('goseed')
        self.assertEqual(compose.command(values)[3:6], [ENV_FILE, '-p', PROJECT])
        self.assertEqual(stat.S_IMODE((self.root / 'logs').stat().st_mode), 0o700)
        for name in (*stack.TRACED, 'worker', 'scheduler'):
            directory = self.root / 'logs' / name
            self.assertTrue(directory.is_dir())
            self.assertEqual(directory.stat().st_gid, int(values['LOG_GID']))
            self.assertFalse(directory.stat().st_mode & stat.S_IWOTH)
        clean = {k: v for k, v in os.environ.items() if not k.startswith('COMPOSE_')
                 and k not in init_env.entries((self.root / ENV_FILE).read_text())}
        cmd = ['docker','compose','--env-file',str(self.root / ENV_FILE),'-f',str(ROOT/'deploy/compose/compose.yaml')]
        for enabled in [False, True]:
            raw = subprocess.check_output(cmd + (['--profile', 'observability'] if enabled else []) +
                                          ['config','--format','json'], env=clean)
            config = json.loads(raw)
            self.assertEqual(config['name'], PROJECT)
            services = config['services']
            gateway, web = services['gateway'], services['admin-web']
            self.assertEqual(set(web['networks']), {'web'})
            self.assertTrue(config['networks']['web']['internal'])
            self.assertEqual(set(gateway['networks']), {'ingress', 'web'})
            self.assertFalse(web.get('ports'))
            self.assertEqual(web['build']['target'], 'server')
            self.assertEqual(gateway['build']['dockerfile'], 'deploy/docker/gateway.Dockerfile')
            mount, = web['volumes']
            self.assertTrue(mount['read_only'])
            self.assertEqual(mount['target'], '/srv/admin')
            self.assertEqual(Path(mount['source']), ROOT / '.data' / 'admin-web')
            self.assertFalse(any(dep.get('restart') for dep in gateway['depends_on'].values()))
            self.assertEqual(set(services).intersection(stack.OBSERVABILITY),
                             set(stack.OBSERVABILITY) if enabled else set())
            for service in (*stack.TRACED,'worker','scheduler','gateway'):
                mounts = [v for v in services[service]['volumes'] if v['type']=='bind']
                self.assertEqual(len(mounts), 1)
                self.assertEqual(Path(mounts[0]['source']), ROOT/'logs'/service)
                self.assertFalse(mounts[0].get('read_only', False))
                if service != 'gateway':
                    self.assertEqual(services[service]['environment']['LOG_MODE'], 'file')
                    self.assertEqual(services[service]['group_add'], [values['LOG_GID']])
                    self.assertEqual(mounts[0]['target'], '/app/logs/' + service)
            for service, port in {'gateway': '8088', 'admin-api': '8081', 'app-api': '8080', 'mysql': '13306', 'redis': '16379'}.items():
                self.assertEqual(str(services[service]['ports'][0]['published']),port)
            if enabled:
                alloy = services['alloy']
                self.assertEqual(alloy['environment']['LOG_PROJECT'], PROJECT)
                self.assertNotIn(b'docker.sock', raw)
                read = next(v for v in alloy['volumes'] if v['target'] == '/logs')
                self.assertEqual(Path(read['source']), ROOT/'logs')
                self.assertFalse(any(v['source'].endswith('/docker-logs.alloy') for v in alloy['volumes']))
                collector = next(v for v in alloy['volumes'] if v['target'].endswith('/logs.alloy'))
                self.assertTrue(collector['read_only'])
                self.assertIn('loki.source.file', Path(collector['source']).read_text())
                datasource = next(v for v in services['grafana']['volumes'] if v['target'].endswith('/goseed.yaml'))
                self.assertEqual(services['grafana']['environment']['LOG_PROJECT'], PROJECT)
                self.assertIn('compose_project="${LOG_PROJECT}"', Path(datasource['source']).read_text())
                self.assertTrue(read['read_only'])
                self.assertEqual(str(services['grafana']['ports'][0]['published']), values['GRAFANA_PORT'])

    def test_switch_reconciles_containers_and_trace_endpoint(self):
        init_env.initialize(self.root)
        values = environment(self.root)
        base = [*compose.command(values), '-f', 'compose-existing.yaml']
        for flag, endpoint, expected in [
            ('false', '', ''), ('true', '', 'alloy:4317'),
            ('false', 'alloy:4317', ''), ('false', 'collector:4317', 'collector:4317'),
        ]:
            with self.subTest(flag=flag, endpoint=endpoint), patch.object(stack, 'ROOT', self.root), \
                 patch.object(stack.subprocess, 'run') as run:
                stack.apply(dict(values, GRAFANA_ENABLED=flag, COMPOSE_OTEL_ENDPOINT=endpoint), base)
                start = run.call_args_list[0]
                self.assertEqual(start.args[0][:len(base)], base)
                self.assertIn('up', start.args[0])
                self.assertEqual('--profile' in start.args[0],flag == 'true')
                self.assertEqual(start.kwargs['env']['COMPOSE_OTEL_ENDPOINT'],expected)
                self.assertEqual(run.call_count,1 if flag == 'true' else 2)
                if flag == 'false':
                    self.assertIn('stop',run.call_args.args[0])
        with patch.object(stack, 'ROOT', self.root), patch.object(stack.subprocess, 'run') as run:
            run.return_value.stdout = 'admin-api\nsystem-rpc\ngateway\n'
            stack.apply(dict(values, GRAFANA_ENABLED='true'), base, disable=True)
            refresh = run.call_args_list[1]
            self.assertEqual(refresh.kwargs['env']['COMPOSE_OTEL_ENDPOINT'], '')
            self.assertIn('admin-api', refresh.args[0])
            self.assertNotIn('app-api', refresh.args[0])
            self.assertNotIn('gateway', refresh.args[0])
            self.assertIn('stop',run.call_args.args[0])
        with self.assertRaises(SystemExit):
            stack.apply(dict(values, GRAFANA_ENABLED='typo'), base)
