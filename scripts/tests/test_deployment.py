"""Local deployment guards and Vue release consistency. No Docker daemon needed."""
import contextlib
import io
import json
from pathlib import Path
import socket
import subprocess
import sys
import tempfile
import unittest
from unittest.mock import patch, call

ROOT = Path(__file__).resolve().parents[2]
sys.path.insert(0, str(ROOT / 'scripts'))
import compose
import up
import web


class DeploymentTests(unittest.TestCase):
    def setUp(self):
        temp = tempfile.TemporaryDirectory()
        self.addCleanup(temp.cleanup)
        self.root = Path(temp.name)
        self.state = self.root / 'installing'
        project = compose.compose_name('goseed')
        self.volume = [f'{project}_mysql-data|{project}|']
        self.cfg = {'MYSQL_DATABASE': 'goseed_system', 'MEMBER_MYSQL_DATABASE': 'goseed_member'}
        self.expected = [[1, 2, 12], [1, 2]]
        for mock in (patch.object(up, 'STATE', self.state),
                     patch.object(up, 'migrations', side_effect=lambda d: self.expected[0 if d == 'system' else 1])):
            mock.start()
            self.addCleanup(mock.stop)

    def test_existing_install_does_not_write_or_regrant(self):
        with patch.object(up, 'database_status', return_value=self.expected), \
             patch.object(up, 'sql', return_value='1'), patch.object(up, 'run') as run:
            self.assertFalse(up.initialize_databases(self.cfg))
            run.assert_not_called()
        for status in (([1, 2], [1, 2]), ([1, 2, 10, 12], [1, 2]), (None, [1, 2]), ([1, 2, 12], None), ([], []), self.expected):
            with self.subTest(status=status), patch.object(up, 'database_status', return_value=list(status)), \
                 patch.object(up, 'sql', return_value='0'), patch.object(up, 'run') as run:
                with self.assertRaises(SystemExit):
                    up.initialize_databases(self.cfg)
                run.assert_not_called()

    def test_partial_first_install_resumes_only_on_same_database(self):
        with patch.object(up, 'database_status', return_value=[None, None]), \
             patch.object(up, 'sql', return_value='instance-1'), \
             patch.object(up, 'run', side_effect=subprocess.CalledProcessError(1, 'migrate')):
            with self.assertRaises(subprocess.CalledProcessError):
                up.initialize_databases(self.cfg)
        self.assertTrue(self.state.exists())
        for uid, status in [('instance-2', [[1], None]), ('instance-1', [[1, 3], None])]:
            with patch.object(up, 'database_status', return_value=status), \
                 patch.object(up, 'sql', return_value=uid), patch.object(up, 'run') as run:
                with self.assertRaises(SystemExit):
                    up.initialize_databases(self.cfg)
                run.assert_not_called()
        with patch.object(up, 'database_status', side_effect=[[[1, 2], None], self.expected]), \
             patch.object(up, 'sql', side_effect=['instance-1', '0', '1']), patch.object(up, 'run') as run:
            self.assertTrue(up.initialize_databases(self.cfg))
            self.assertEqual(run.call_args_list, [call(sys.executable, 'scripts/provision-member.py'),
                                                  call('make', '-j1', 'compose-migrate'),
                                                  call('make', '-j1', 'compose-bootstrap')])
        with patch.object(up, 'database_status', return_value=self.expected), \
             patch.object(up, 'sql', side_effect=['instance-1', '1']), patch.object(up, 'run') as run:
            self.assertTrue(up.initialize_databases(self.cfg))
            run.assert_not_called()

    def test_unknown_or_unreadable_database_is_not_empty(self):
        with patch.object(up, 'sql', return_value='unrelated_table'), self.assertRaises(SystemExit):
            up.database_status(self.cfg)
        with patch.object(up, 'sql', side_effect=subprocess.CalledProcessError(1, 'mysql')), \
             self.assertRaises(subprocess.CalledProcessError):
            up.database_status(self.cfg)
        with patch.object(up, 'sql') as sql, self.assertRaises(SystemExit):
            up.database_status(dict(self.cfg, MYSQL_DATABASE="db'`"))
        sql.assert_not_called()

    def test_checks_the_gateway_origin_and_port_before_start(self):
        origin = 'http://127.0.0.1:12345'
        settings = {'ADMIN_ALLOWED_ORIGINS': origin, 'MEMBER_ALLOWED_ORIGINS': origin, 'GATEWAY_PORT': '12345'}
        model = {'services': {'gateway': {'ports': [{'published': '12345'}]}}}
        running = {('gateway', 12345)}
        up.validate(settings, model, running)
        for key in ('ADMIN_ALLOWED_ORIGINS', 'MEMBER_ALLOWED_ORIGINS'):
            with self.assertRaisesRegex(SystemExit, key):
                up.validate(dict(settings, **{key: 'http://other'}), model, running)
        with patch.object(socket, 'socket') as new:
            sock = new.return_value.__enter__.return_value
            sock.bind.side_effect = OSError(48, 'busy')
            with self.assertRaisesRegex(SystemExit, 'gateway port 12345'):
                up.validate(settings, model, set())
            sock.setsockopt.assert_called_once_with(socket.SOL_SOCKET, socket.SO_REUSEADDR, 1)

    def test_credentials_missing_aborts_before_initialization(self):
        (self.root / '.env.example').write_text('ENV_MODE=dev\n')
        with patch.object(up, 'ROOT', self.root), patch.dict(up.os.environ, clear=True), \
             patch.object(up, 'run') as run, patch.object(compose, 'output', side_effect=[self.volume, [], []]):
            with self.assertRaisesRegex(SystemExit, 'Restore'):
                up.start()
            self.assertEqual(run.call_args_list, [call('docker', 'compose', 'version')])
        self.assertFalse((self.root / up.ENV_FILE).exists())

    def test_existing_deployment_cannot_fall_back_to_default_root_password(self):
        template = (ROOT / '.env.example').read_text()
        (self.root / '.env.example').write_text(template)
        (self.root / up.ENV_FILE).write_text(template.replace('MYSQL_ROOT_PASSWORD=root\n', ''))
        settings = {line.split('=')[0]: 'filled' for line in template.splitlines() if '=' in line}
        settings.update(MYSQL_ROOT_PASSWORD='root', ENV_MODE='dev')
        with patch.object(up, 'ROOT', self.root), patch.object(up, 'environment', return_value=settings), \
             patch.dict(up.os.environ, clear=True), patch.object(up, 'run'), \
             patch.object(compose, 'output', side_effect=[self.volume, [], []]), \
             self.assertRaisesRegex(SystemExit, 'incomplete credentials'):
            up.preflight()

    def test_no_rebuild_on_regular_start(self):
        settings = {'PROJECT_NAME': 'shop'}
        model = {'name': compose.compose_name('shop'), 'services': {'admin-web': {'build': {'context': '.'}}, 'mysql': {'image': 'mysql'}}}
        with patch.object(subprocess, 'run') as inspect, patch.object(up, 'run') as run:
            inspect.return_value.returncode = 0
            up.ensure_images(settings, model, False)
            run.assert_not_called()
            self.assertIn(model['name'] + '-admin-web', inspect.call_args.args[0])
            inspect.return_value.returncode = 1
            up.ensure_images(settings, model, False)
            up.ensure_images(settings, model, True)
            self.assertEqual(run.call_args_list, [call(*compose.command(settings), 'build', env=compose.docker_env(settings))] * 2)

    def test_refresh_headers_and_cookie_match_both_public_contracts(self):
        prefix = 'mini_' if up.ENV_FILE == '.env.mini' else ''
        for app, name, base in [('admin', 'Admin', '/admin-api/v1'), ('app', 'Member', '/api/v1')]:
            with self.subTest(app=app):
                spec = json.loads((ROOT / 'docs/openapi' / (app + '.openapi.json')).read_text())
                params = spec['paths'][base + '/auth/refresh']['post']['parameters']
                headers = {p['name']: p for p in params if p['in'] == 'header'}
                self.assertEqual(set(headers), {'X-Refresh-Key', 'X-CSRF'})
                self.assertFalse(headers['X-Refresh-Key'].get('required', False))
                self.assertTrue(headers['X-CSRF']['required'])
                self.assertEqual(headers['X-CSRF']['schema']['enum'], ['1'])
                cookie = spec['components']['securitySchemes'][name + 'Refresh']
                self.assertEqual(cookie['in'], 'cookie')
                self.assertEqual(cookie['name'], prefix + name.lower() + '_refresh')

    def test_failed_gateway_check_does_not_disclose_password(self):
        secret = 'never-echo-bootstrap-password'
        with patch.object(up.http.client, 'HTTPConnection') as conn:
            conn.return_value.getresponse.return_value.status = 503
            with self.assertRaises(SystemExit) as caught:
                up.verify_first_login({'GATEWAY_PORT': '12345', 'ADMIN_BOOTSTRAP_PASSWORD': secret})
            self.assertNotIn(secret, str(caught.exception))
            conn.return_value.close.assert_called_once()


class WebTests(unittest.TestCase):
    def setUp(self):
        temp = tempfile.TemporaryDirectory()
        self.addCleanup(temp.cleanup)
        root = Path(temp.name)
        for mock in (patch.object(web, 'ROOT', root), patch.object(web, 'WEB', root / '.data/admin-web'),
                     patch.object(web, 'verify'), contextlib.redirect_stdout(io.StringIO())):
            mock.__enter__()
            self.addCleanup(mock.__exit__, None, None, None)
        web.WEB.mkdir(parents=True)
        self.settings = {'ADMIN_WEB_PATH': '/admin', 'PROJECT_NAME': 'shop'}

    def release(self, tag, base='/admin/'):
        path = web.WEB / 'staged'
        (path / 'assets').mkdir(parents=True)
        (path / 'assets' / (tag + '.js')).write_text(tag)
        (path / 'index.html').write_text(f'<script src="{base}assets/{tag}.js"></script>')
        digest, _ = web.inspect_dist(path)
        return path.rename(web.WEB / ('release-' + digest))

    def test_web_paths_are_canonical_and_cannot_shadow_api_or_probe(self):
        for value, expected in [('/', '/'), ('/admin', '/admin/'), ('/ops/v1-console_2/', '/ops/v1-console_2/')]:
            self.assertEqual(web.web_base({'ADMIN_WEB_PATH': value}), expected)
            self.assertEqual(web.release_base(self.release(value.split('/')[-1] or 'entry', expected)), expected)
        for value in ('', 'login', '//', '/a//b', '/a/../b', '/ops.x', '/a?b', '/a$1', '/a#b', '/a b',
                      '/api', '/api/v1', '/admin-api/', '/admin-api/v1', '/healthz', '/readyz/x'):
            with self.subTest(path=value), self.assertRaisesRegex(SystemExit, 'ADMIN_WEB_PATH'):
                web.web_base({'ADMIN_WEB_PATH': value})

    def test_path_change_requires_up_and_disallows_cross_path_rollback(self):
        a, b = self.release('a'), self.release('b', '/ops/console/')
        settings = dict(self.settings, ADMIN_WEB_PATH='/ops/console')
        with patch.object(web, 'build', side_effect=[a, b]) as build:
            web.publish(self.settings, check=False)
            with self.assertRaisesRegex(SystemExit, 'make up'):
                web.publish(settings)
            self.assertEqual(web.release('current'), a)
            web.publish(settings, check=False)
            build.assert_called_with('/ops/console/', compose.compose_name('shop'))
            with self.assertRaisesRegex(SystemExit, 'different ADMIN_WEB_PATH'):
                web.publish(settings, rollback=True)
            self.assertEqual(web.release('current'), b)
            self.assertEqual(web.release('previous'), a)
        html = b / 'index.html'
        html.write_text(html.read_text() + '<link href="/admin/assets/style.css">')
        with self.assertRaisesRegex(SystemExit, 'inconsistent asset paths'):
            web.inspect_dist(b)

    def test_rollback_and_failed_check_preserve_both_releases(self):
        a, b, c = [self.release(name) for name in 'abc']
        with patch.object(web, 'build', side_effect=[a, b, b, c, c]):
            web.publish(self.settings, check=False)
            web.publish(self.settings)
            web.publish(self.settings)
            self.assertEqual(web.release('previous'), a)
            self.assertEqual(web.release('current'), b)
            web.verify.side_effect = RuntimeError('health failed')
            with self.assertRaises(RuntimeError):
                web.publish(self.settings)
            self.assertEqual(web.release('current'), b)
            self.assertEqual(web.release('previous'), a)
            web.verify.side_effect = None
            web.publish(self.settings, rollback=True)
            self.assertEqual(web.release('current'), a)
            self.assertEqual(web.release('previous'), b)
            web.publish(self.settings)
            self.assertFalse(b.exists())
            self.assertEqual(web.release('previous'), a)
            self.assertEqual(web.release('current'), c)

    def test_interrupted_publish_restores_pair_and_rejects_corrupt_rollback(self):
        a, b, c = [self.release(name) for name in 'abc']
        with patch.object(web, 'build', side_effect=[a, b, c]):
            web.publish(self.settings, check=False)
            web.publish(self.settings)
            active = web.live_directory()
            def interrupt(settings, target):
                self.assertEqual(web.release('current'), c)
                self.assertEqual(web.release('previous'), b)
                raise KeyboardInterrupt
            web.verify.side_effect = interrupt
            with self.assertRaises(KeyboardInterrupt):
                web.publish(self.settings)
            self.assertEqual(web.live_directory(), active)
            self.assertEqual(web.release('current'), b)
            self.assertEqual(web.release('previous'), a)
            (a / 'assets/a.js').write_text('corrupt')
            with self.assertRaisesRegex(SystemExit, 'integrity'):
                web.publish(self.settings, rollback=True)
            self.assertEqual(web.live_directory(), active)

    def test_refuse_broken_or_untrusted_releases_and_concurrent_switch(self):
        with self.assertRaises(SystemExit):
            web.publish(self.settings, rollback=True)
        (web.WEB / 'live').symlink_to('..')
        with self.assertRaises(SystemExit):
            web.release('current')
        invalid = web.WEB / 'invalid'
        invalid.mkdir()
        (invalid / 'index.html').write_text('<script src="/assets/absent.js"></script>')
        with self.assertRaises(SystemExit):
            web.inspect_dist(invalid)
        with web.deployment_lock(), self.assertRaises(SystemExit), web.deployment_lock():
            self.fail('concurrent deployment unexpectedly accepted')
