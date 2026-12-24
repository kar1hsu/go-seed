"""Prove the release rehearsal can target and remove only its own resources."""
import importlib.util
import json
import os
from pathlib import Path
import subprocess
import sys
import tempfile
import unittest
from unittest.mock import Mock, call, patch

ROOT = Path(__file__).resolve().parents[2]
sys.path.insert(0, str(ROOT / 'scripts'))
import compose
from project import MINI

spec = importlib.util.spec_from_file_location('rehearsal', ROOT / 'scripts/test-deployment.py')
rehearsal = importlib.util.module_from_spec(spec)
spec.loader.exec_module(rehearsal)


class IsolatedAcceptanceTests(unittest.TestCase):
    def setUp(self):
        tmp = tempfile.TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        self.root = Path(tmp.name).resolve()
        with patch.object(rehearsal.Deployment, 'run', side_effect=['sandbox', 'unix:///tmp/docker.sock']), \
                patch.dict(os.environ, DOCKER_HOST='tcp://remote.invalid', PROJECT_NAME='store',
                           COMPOSE_PROJECT_NAME='store', MYSQL_PASSWORD='live', MAKEFLAGS='-n',
                           AUTH_SMOKE_URL='http://production.invalid', RBAC_SMOKE_URL='http://production.invalid'):
            self.test = rehearsal.Deployment(self.root)

    def test_cannot_inherit_context_secrets_or_external_smoke_endpoints(self):
        for k in ('DOCKER_HOST', 'COMPOSE_PROJECT_NAME', 'MYSQL_PASSWORD', 'MAKEFLAGS',
                  'AUTH_SMOKE_URL', 'RBAC_SMOKE_URL'):
            self.assertNotIn(k, self.test.env)
        self.assertRegex(self.test.env['PROJECT_NAME'], '^e2e-[0-9a-f]{16}$')
        self.assertEqual(self.test.env['DOCKER_CONTEXT'], 'sandbox')
        with patch.object(rehearsal.Deployment, 'run', side_effect=['bad', 'ssh://remote.invalid']), \
                self.assertRaisesRegex(RuntimeError, 'local Docker'):
            rehearsal.Deployment(self.root)

    def test_mismatched_project_and_resource_owners_do_not_trigger_cleanup(self):
        name = self.test.project
        for kind, suffix in [('volume', '_mysql-data'), ('network', '_web'), ('container', '-admin-api-1')]:
            for row in (f'{name}{suffix}|{name}|other', f'{name}{suffix}|different|', f'store{suffix}|{name}|'):
                with self.subTest(kind=kind, row=row), patch.object(self.test, 'run', return_value=row) as run:
                    with self.assertRaisesRegex(RuntimeError, 'ownership'):
                        self.test.resources(kind)
                    self.assertEqual(run.call_count, 1)
                    self.assertEqual(run.call_args.args[:3], ('docker', kind, 'ls'))
        with patch.object(self.test, 'run', side_effect=[name + '-admin-api:latest', 'store']), \
                self.assertRaisesRegex(RuntimeError, 'image owner'):
            self.test.resources('image')
        self.test.project = 'store'
        with patch.object(self.test, 'run') as run, self.assertRaisesRegex(RuntimeError, 'Invalid fixture'):
            self.test.cleanup()
        run.assert_not_called()

    def test_rebuild_releases_only_verified_fixture_tags_before_replacement(self):
        tag = self.test.project + '-worker:latest'
        with patch.object(self.test, 'run', side_effect=['', 'store-worker:latest\n' + tag,
                                                       self.test.project, '', '']) as run:
            self.test.rebuild()
            self.assertEqual(run.call_args_list[-2:], [call('docker', 'image', 'rm', tag),
                                                       call('make', 'rebuild')])
        with patch.object(self.test, 'run', side_effect=['', tag, 'store']) as run:
            with self.assertRaisesRegex(RuntimeError, 'image owner'):
                self.test.rebuild()
            self.assertEqual(run.call_count, 3)

    def test_only_matching_volumes_are_returned(self):
        name = self.test.project
        tag = compose.checkout(self.root)
        rows = f'store_mysql-data|store|other\n{name}_mysql-data|{name}|{tag}'
        with patch.object(self.test, 'run', return_value=rows):
            self.assertEqual(self.test.resources('volume'), [name + '_mysql-data'])

    def test_unsafe_test_binding_stops_before_first_write(self):
        settings = {'MYSQL_HOST': '127.0.0.1', 'REDIS_HOST': '127.0.0.1'}
        queue = 'QUEUE' if MINI else 'RABBITMQ'
        settings[queue + '_HOST'] = '127.0.0.1'
        ports = {'mysql': 3306, 'redis': 6379, 'admin-api': 8081, 'app-api': 8080, 'rabbitmq': 5672}
        for name, port in ports.items():
            settings[name.upper().replace('-', '_') + '_PORT'] = str(port)
        if MINI:
            settings['QUEUE_PORT'] = '6379'
        self.test.config = Mock(return_value=settings)
        self.test.run = Mock()
        self.test.dc = Mock(side_effect=lambda command, service, port: '127.0.0.1:' + port)
        for key, value in (('MYSQL_HOST', 'remote.invalid'), ('ADMIN_API_PORT', '8801'), (queue + '_PORT', '9999'),
                           ('AUTH_SMOKE_URL', 'https://other.invalid'), ('RBAC_SMOKE_URL', 'http://127.0.0.1:80'),
                           ('MEMBER_SMOKE', '1')):
            with self.subTest(key=key), patch.dict(settings, {key: value}), self.assertRaises(RuntimeError):
                self.test.integration()
            self.test.run.assert_not_called()
        with patch('builtins.print'):
            self.test.integration()
        expected = ['test-auth', 'auth-smoke', 'test-rbac', 'rbac-smoke', 'test-member', 'member-smoke']
        self.assertEqual(self.test.run.call_args_list, [call('make', name) for name in expected])

    def test_browser_observes_only_its_own_gateway_with_a_minimal_stdin_payload(self):
        self.test.config = Mock(return_value=dict(ADMIN_BOOTSTRAP_PASSWORD='fixture-password', GATEWAY_PORT='21080',
                                                 ADMIN_WEB_PATH='/ops/admin', MYSQL_PASSWORD='private'))
        self.test.run = Mock()
        self.test.resources = Mock(return_value=['other-gateway-1'])
        with self.assertRaisesRegex(RuntimeError, 'Wrong gateway owner'):
            self.test.browser()
        self.test.run.assert_not_called()
        self.test.resources.return_value = [self.test.project + '-gateway-1']
        with patch('builtins.print'):
            self.test.browser()
        self.assertEqual(self.test.resources.call_args, call('container'))
        self.assertNotIn('fixture-password', str(self.test.run.call_args.args))
        self.assertEqual(json.loads(self.test.run.call_args.kwargs['stdin']),
                         dict(project=self.test.project, port='21080', base='/ops/admin/', password='fixture-password'))

    def test_web_rollout_restores_temporary_source_and_detects_restarts(self):
        source = self.root / 'web/admin/src/main.ts'
        source.parent.mkdir(parents=True)
        source.write_bytes(b'original')
        live = self.test.data / 'admin-web/live'
        live.mkdir(parents=True)
        first, second = live.parent / 'release-a', live.parent / 'release-b'
        first.mkdir()
        second.mkdir()
        (live / 'current').symlink_to(first)
        self.test.config = Mock(return_value={})
        self.test.dc = Mock(return_value='gateway\nweb')

        def run(*args):
            if args == ('make', 'web-publish'):
                self.assertIn(b'releaseProbe', source.read_bytes())
                (live / 'current').rename(live / 'previous')
                (live / 'current').symlink_to(second)
            else:
                self.assertEqual(args[:2], ('docker', 'inspect'))
                return 'gateway 1\nweb ' + ('2' if (live / 'previous').exists() else '1')

        self.test.run = Mock(side_effect=run)
        with self.assertRaisesRegex(RuntimeError, 'restarted'):
            self.test.web_rollout()
        self.assertEqual(source.read_bytes(), b'original')
        self.test.run.side_effect = ['gateway 1\nweb 2', RuntimeError('publish failed')]
        with self.assertRaisesRegex(RuntimeError, 'publish failed'):
            self.test.web_rollout()
        self.assertEqual(source.read_bytes(), b'original')

    def test_errors_report_test_names_without_subprocess_output(self):
        result = subprocess.CompletedProcess([], 1, '--- FAIL: TestLogin (2.2s)\nsecret-fixture', 'secret-fixture')
        with patch('subprocess.run', return_value=result), self.assertRaises(RuntimeError) as error:
            self.test.run('make', 'test-auth')
        self.assertIn('TestLogin', str(error.exception))
        self.assertNotIn('secret-fixture', str(error.exception))
        result.stderr = 'Browser check failed at 菜单管理\nsecret-fixture'
        with patch('subprocess.run', return_value=result), self.assertRaises(RuntimeError) as error:
            self.test.run('node', 'browser-deployment.mjs')
        self.assertIn('菜单管理', str(error.exception))
        self.assertNotIn('secret-fixture', str(error.exception))
