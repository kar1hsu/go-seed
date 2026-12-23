"""Exercise destructive failure paths with simulated Docker and temporary release links only."""
from contextlib import ExitStack
from pathlib import Path
import subprocess
import sys
import tempfile
import unittest
from unittest.mock import patch

ROOT = Path(__file__).resolve().parents[2]
sys.path.insert(0, str(ROOT / 'scripts'))
import compose
import ops
import up
import web


class DataGuards(unittest.TestCase):
    def setUp(self):
        tmp = tempfile.TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        self.root = Path(tmp.name).resolve()
        self.data = compose.data_dir(self.root)
        env = patch.dict(up.os.environ, PROJECT_NAME='')
        env.start()
        self.addCleanup(env.stop)
        self.project = compose.compose_name('test')
        self.db = ['instance-1', 'system', 'member']
        template = (ROOT / '.env.example').read_text()
        (self.root / compose.ENV_FILE).write_text(''.join(
            f'{key}=fixture\n' for key in compose.entries(template)
            if key not in ('PROJECT_NAME', 'STORAGE_DRIVER', 'MYSQL_DATABASE', 'MEMBER_MYSQL_DATABASE')
        ) + 'PROJECT_NAME=test\nSTORAGE_DRIVER=local\nMYSQL_DATABASE=system\nMEMBER_MYSQL_DATABASE=member\n')
        self.volumes = {self.project + '_' + key: 'original' for key in compose.DATA_VOLUMES}
        mock = patch.object(compose, 'output', side_effect=self.docker)
        mock.start()
        self.addCleanup(mock.stop)

    def docker(self, kind, *args):
        if kind in ('ps', 'network'):
            return []
        self.assertEqual(kind, 'volume')
        if args[0] == 'ls':
            if '-q' in args:
                return list(self.volumes)
            return [f'{name}|{self.project}|' for name in self.volumes]
        self.assertEqual(args[0], 'inspect')
        return [f'{name}|{self.volumes[name]}' for name in args[3:]]

    def check(self):
        compose.check_owner(self.project, self.root, starting=True)

    def test_each_missing_volume_stops_start_before_initialization(self):
        for name in list(self.volumes):
            with self.subTest(name=name), patch.dict(self.volumes):
                del self.volumes[name]
                with self.assertRaisesRegex(SystemExit, name):
                    self.check()
                compose.check_owner(self.project, self.root)  # inspection/recovery still possible
        self.assertFalse(self.data.exists())

    def test_record_survives_shutdown_and_blocks_loss_or_replacement(self):
        compose.remember(self.project, self.root, mysql=self.db)
        record = self.data / 'deployment.json'
        before = record.read_bytes()
        self.assertNotIn(b'fixture', before)
        self.assertEqual(record.stat().st_mode & 0o777, 0o600)
        self.check()
        for name in self.volumes:
            with self.subTest(name=name), patch.dict(self.volumes, {name: 'replaced'}):
                with self.assertRaisesRegex(SystemExit, 'Replaced'):
                    self.check()
        self.volumes.clear()
        with patch.object(up, 'ROOT', self.root), patch.object(up, 'run') as run:
            with self.assertRaisesRegex(SystemExit, 'Missing data volumes'):
                up.start()
            self.assertEqual(run.call_count, 1)
            self.assertEqual(run.call_args.args, ('docker', 'compose', 'version'))
        self.assertEqual(record.read_bytes(), before)
        with self.assertRaisesRegex(SystemExit, 'mismatched'):
            compose.deployment('another', self.root)
        record.write_text('invalid')
        with self.assertRaisesRegex(SystemExit, 'Invalid'):
            self.check()
        record.unlink()
        record.symlink_to(self.root / 'missing')
        with self.assertRaisesRegex(SystemExit, 'symlinked'):
            self.check()

    def test_initial_infra_can_expand_but_cannot_downgrade_ready(self):
        name = self.project + '_files-data'
        del self.volumes[name]
        compose.remember(self.project, self.root)
        self.check()
        with patch.dict(self.volumes, clear=True), self.assertRaisesRegex(SystemExit, 'Missing'):
            self.check()
        self.volumes[name] = 'original'
        compose.remember(self.project, self.root, mysql=self.db)
        compose.remember(self.project, self.root)
        self.assertEqual(compose.deployment(self.project, self.root)['stage'], 'ready')
        del self.volumes[name]
        with self.assertRaisesRegex(SystemExit, 'files-data'):
            self.check()

    def test_legacy_host_only_requires_an_explicit_matching_project(self):
        del self.volumes[self.project + '_files-data']
        with self.assertRaisesRegex(SystemExit, 'files-data'):
            self.check()
        path = self.root / compose.ENV_FILE
        path.write_text(path.read_text().replace('ENV_MODE=fixture', 'ENV_MODE=dev'))
        for name in (None, '', 'another'):
            with self.assertRaisesRegex(SystemExit, 'CONFIRM'):
                ops.adopt_infra(self.project, name, self.root)
        self.assertFalse(self.data.exists())
        before = self.volumes.copy()
        ops.adopt_infra(self.project, self.project, self.root)
        self.assertEqual(before, self.volumes)
        self.assertEqual(compose.deployment(self.project, self.root)['stage'], 'infra')
        self.check()
        with self.assertRaisesRegex(SystemExit, 'already has'):
            ops.adopt_infra(self.project, self.project, self.root)
        del self.volumes[self.project + '_mysql-data']
        with self.assertRaisesRegex(SystemExit, 'Missing'):
            self.check()

    def test_legacy_host_only_never_claims_a_partial_or_complete_deployment(self):
        path = self.root / compose.ENV_FILE
        def adopt():
            ops.adopt_infra(self.project, self.project, self.root)
        with self.assertRaisesRegex(SystemExit, 'credentials'):
            adopt()
        path.write_text(path.read_text().replace('ENV_MODE=fixture', 'ENV_MODE=dev'))
        with self.assertRaisesRegex(SystemExit, 'only the original'):
            adopt()
        del self.volumes[self.project + '_files-data']
        with patch.dict(self.volumes, clear=True), self.assertRaisesRegex(SystemExit, 'only the original'):
            adopt()
        with patch.dict(self.volumes, {self.project + '_r1234567890abcdef_mysql-data': 'other'}), \
                self.assertRaisesRegex(SystemExit, 'only the original'):
            adopt()
        with patch.object(compose, 'output', side_effect=lambda *a: ['admin-api'] if a[:2] == ('ps', '-a')
                          else self.docker(*a)), self.assertRaisesRegex(SystemExit, 'application containers'):
            adopt()
        (self.data / 'admin-web/live').mkdir(parents=True)
        with self.assertRaisesRegex(SystemExit, 'already has'):
            adopt()
        self.assertFalse((self.data / 'deployment.json').exists())

    def test_new_install_can_retry_interrupted_infra_only(self):
        with patch.dict(self.volumes, clear=True):
            compose.check_owner(self.project, self.root, starting=True, creating=True)
            self.assertEqual(compose.deployment(self.project, self.root)['stage'], 'creating')
            self.volumes[self.project + '_mysql-data'] = 'original'
            self.check()
            self.volumes.update({self.project + '_' + key: 'original' for key in compose.INFRA_VOLUMES})
            self.check()
            compose.remember(self.project, self.root)
            self.assertEqual(compose.deployment(self.project, self.root)['stage'], 'infra')
            self.volumes.clear()
            with self.assertRaisesRegex(SystemExit, 'Missing'):
                self.check()

    def test_legacy_release_and_interrupted_install_are_not_new(self):
        self.volumes.clear()
        self.check()  # make init alone has never created any Docker data
        (self.data / 'admin-web').mkdir(parents=True)
        link = self.data / 'admin-web/live'
        link.symlink_to('pair-older')
        with self.assertRaisesRegex(SystemExit, 'Missing'):
            self.check()
        link.unlink()
        (self.data / 'installing').write_text('in-progress')
        with self.assertRaisesRegex(SystemExit, 'Missing'):
            self.check()
        self.volumes.update({self.project + '_' + key: 'original' for key in compose.INFRA_VOLUMES})
        self.check()

    def test_renamed_database_detected_before_mysql_starts(self):
        compose.remember(self.project, self.root, mysql=self.db)
        path = self.root / compose.ENV_FILE
        path.write_text(path.read_text().replace('DATABASE=member', 'DATABASE=wrong'))
        with self.assertRaisesRegex(SystemExit, 'Database names changed'):
            self.check()

    def test_established_empty_databases_do_not_bootstrap(self):
        with patch.object(up, 'database_status', return_value=[None, None]), patch.object(up, 'run') as run, \
             patch.object(up, 'sql') as sql, self.assertRaisesRegex(SystemExit, 'empty databases'):
            up.initialize_databases({}, established=True)
        run.assert_not_called()
        sql.assert_not_called()

    def test_strict_preflight_refuses_empty_schemas_on_unrecorded_legacy_volumes(self):
        with patch.object(ops, 'ROOT', self.root), patch.object(up, 'database_status', return_value=[None, None]), \
             patch.object(up, 'run') as run, patch('builtins.print'), \
             self.assertRaisesRegex(SystemExit, 'empty databases'):
            ops.describe_db({'PROJECT_NAME': 'test'}, None, strict=True)
        run.assert_not_called()
        self.assertFalse(self.data.exists())

    def test_status_names_the_active_and_recorded_previous_generation(self):
        with patch('builtins.print') as output:
            ops.describe_data(dict(stage='ready'))
            output.assert_any_call('Active generation: original')
            self.assertEqual(output.call_count, 2)
            ops.describe_data(dict(stage='ready', generation='r' + 'a' * 16, previous=dict(stage='ready')))
            output.assert_any_call('Active generation: r' + 'a' * 16)
            output.assert_any_call('Previous generation recorded: original')


class InstallMarkers(unittest.TestCase):
    def setUp(self):
        stack = ExitStack()
        self.addCleanup(stack.close)
        self.root = Path(stack.enter_context(tempfile.TemporaryDirectory()))
        self.settings = dict(PROJECT_NAME='test', ENV_MODE='dev', GATEWAY_PORT='8100', ADMIN_WEB_PATH='/admin')
        self.record = dict(stage='ready', mysql=['instance-1', 'system', 'member'])
        self.expected = [[1, 2], [1]]
        self.state = compose.data_dir(self.root) / 'installing'
        self.state.parent.mkdir(parents=True)
        stack.enter_context(patch.object(ops, 'ROOT', self.root))
        stack.enter_context(patch.object(up, 'ROOT', self.root))
        stack.enter_context(patch.object(up, 'STATE', self.state))
        stack.enter_context(patch.object(up, 'database_identity', return_value=self.record['mysql']))
        migrations = dict(zip(('system', 'member'), self.expected))
        stack.enter_context(patch.object(up, 'migrations', side_effect=migrations.__getitem__))
        self.status = stack.enter_context(patch.object(up, 'database_status', return_value=self.expected))
        self.bootstrap = stack.enter_context(patch.object(up, 'bootstrap_status', return_value='1'))
        self.run = stack.enter_context(patch.object(up, 'run'))
        self.output = stack.enter_context(patch('builtins.print'))
        self.marker = up.database_plan(self.settings, [None, None], self.expected)
        self.state.write_text(self.marker)

    def test_ready_marker_never_authorizes_migrations_or_bootstrap(self):
        for actual, bootstrapped, error in [
            ([None, None], '1', 'empty databases'), ([[1, 2], None], '1', 'migrations differ'),
            ([[1], [1]], '1', 'migrations differ'), (self.expected, '0', 'administrator setup'),
        ]:
            with self.subTest(actual=actual, bootstrapped=bootstrapped):
                self.status.return_value = actual
                self.bootstrap.return_value = bootstrapped
                with self.assertRaisesRegex(SystemExit, error):
                    ops.describe_db(self.settings, self.record, strict=True)
                with self.assertRaisesRegex(SystemExit, error):
                    up.initialize_databases(self.settings, established=True)
                self.run.assert_not_called()
                self.assertEqual(self.state.read_text(), self.marker)

    def test_ready_marker_must_still_match_the_database(self):
        self.state.write_text('wrong')
        with self.assertRaisesRegex(SystemExit, 'does not match'):
            ops.describe_db(self.settings, self.record, strict=True)
        with self.assertRaisesRegex(SystemExit, 'does not match'):
            up.initialize_databases(self.settings, established=True)
        self.run.assert_not_called()
        self.assertEqual(self.state.read_text(), 'wrong')

    def test_initial_install_can_resume_after_publishing_the_web_release(self):
        live = self.state.parent / 'admin-web/live'
        live.parent.mkdir()
        live.symlink_to('pair-first')
        self.status.return_value = [[1], None]
        ops.describe_db(self.settings, dict(stage='infra'), strict=True)
        self.output.assert_any_call('First installation will resume during make up.')
        self.run.assert_not_called()
        self.assertEqual(self.state.read_text(), self.marker)

    def prepare_start(self, record):
        stack = ExitStack()
        self.addCleanup(stack.close)
        model = dict(name=compose.compose_name('test'), services={k: {'image': k} for k in compose.INFRA})
        for name in ('preflight', 'ensure_images', 'apply', 'release'):
            stack.enter_context(patch.object(up, name))
        for name in ('checked', 'docker_env', 'check_owner', 'remember'):
            stack.enter_context(patch.object(compose, name))
        stack.enter_context(patch.object(up, 'release_base', return_value='/admin/'))
        stack.enter_context(patch.object(up, 'environment', return_value=self.settings))
        stack.enter_context(patch.object(up, 'inspect_stack', return_value=(model, [])))
        stack.enter_context(patch.object(compose, 'deployment', return_value=record))
        return stack.enter_context(patch.object(up, 'verify_first_login'))

    def test_no_install_when_only_legacy_volumes_remain(self):
        self.state.unlink()
        self.prepare_start(None)
        self.status.return_value = [None, None]
        names = [compose.volume_name(compose.compose_name('test'), key) for key in compose.DATA_VOLUMES]
        with patch.object(up, 'release', return_value=None), patch.object(compose, 'output', return_value=names), \
             patch.object(up, 'launch') as launch, self.assertRaisesRegex(SystemExit, 'empty databases'):
            up.start()
        launch.assert_not_called()
        self.assertFalse(self.state.exists())
        self.assertEqual(self.run.call_count, 2)  # init-env and infrastructure only

    def test_ready_marker_cleared_only_after_success_without_first_login(self):
        ops.describe_db(self.settings, self.record, strict=True)
        self.assertEqual(self.state.read_text(), self.marker)
        self.assertFalse(up.initialize_databases(self.settings, established=True))
        self.run.assert_not_called()
        login = self.prepare_start(self.record)
        with patch.object(up, 'verify', side_effect=[RuntimeError('gateway'), None]):
            with self.assertRaisesRegex(RuntimeError, 'gateway'):
                up.start()
            self.assertEqual(self.state.read_text(), self.marker)
            up.start()
            self.assertFalse(self.state.exists())
            login.assert_not_called()


class PathChanges(unittest.TestCase):
    def setUp(self):
        stack = ExitStack()
        self.addCleanup(stack.close)
        self.root = Path(stack.enter_context(tempfile.TemporaryDirectory()))
        stack.enter_context(patch.object(web, 'ROOT', self.root))
        stack.enter_context(patch.object(web, 'WEB', self.root / 'admin-web'))
        self.settings = dict(ADMIN_WEB_PATH='/admin', PROJECT_NAME='shop')
        self.targets = []
        for name, prefix in [('a', '/admin/'), ('b', '/admin/'), ('c', '/ops/')]:
            directory = web.WEB / name
            (directory / 'assets').mkdir(parents=True)
            (directory / 'assets/main.js').write_text(name)
            (directory / 'index.html').write_text(f'<script src="{prefix}assets/main.js"></script>')
            self.targets.append(directory.rename(web.WEB / ('release-' + web.inspect_dist(directory)[0])))
        stack.enter_context(patch.object(web, 'build', side_effect=self.targets))
        stack.enter_context(patch('builtins.print'))
        for _ in range(2):
            web.publish(self.settings, check=False)
        self.pair = web.live_directory()
        self.settings['ADMIN_WEB_PATH'] = '/ops'
        self.apply = stack.enter_context(patch.object(up, 'apply'))
        self.verify = stack.enter_context(patch.object(up, 'verify'))
        self.run = stack.enter_context(patch.object(up, 'run'))
        stack.enter_context(patch.object(up, 'database_identity'))
        self.remember = stack.enter_context(patch.object(compose, 'remember'))

    def launch(self, running=True):
        up.launch(self.settings, ['docker', 'compose'], self.targets[1], False, was_running=running)

    def assert_restored(self):
        self.assertEqual(web.live_directory(), self.pair)
        self.assertEqual(web.release('current'), self.targets[1])
        self.assertEqual(web.release('previous'), self.targets[0])
        self.remember.assert_not_called()
        self.assertEqual(self.settings['ADMIN_WEB_PATH'], '/ops')

    def test_failed_compose_restores_both_links_and_running_prefix(self):
        def fail(*args):
            self.assertEqual(web.release('current'), self.targets[2])
            raise subprocess.CalledProcessError(1, 'compose')
        self.apply.side_effect = fail
        with self.assertRaises(subprocess.CalledProcessError):
            self.launch()
        self.assert_restored()
        self.assertEqual(self.run.call_args.args[-1], 'admin-web')
        self.assertIn('--no-deps', self.run.call_args.args)
        self.assertEqual(self.run.call_args.kwargs['env']['ADMIN_WEB_PATH'], '/admin')
        self.assertEqual(self.verify.call_args.args[1], self.targets[1])

    def test_verify_failure_does_not_start_previously_stopped_web(self):
        self.verify.side_effect = RuntimeError('bad gateway')
        with self.assertRaisesRegex(RuntimeError, 'bad gateway'):
            self.launch(False)
        self.assert_restored()
        self.assertEqual(self.run.call_args.args[-2:], ('stop', 'admin-web'))

    def test_interrupted_smoke_rolls_back(self):
        self.run.side_effect = [KeyboardInterrupt, None]
        with self.assertRaises(KeyboardInterrupt):
            self.launch()
        self.assert_restored()

    def test_success_keeps_only_the_new_pair(self):
        self.launch()
        self.assertNotEqual(web.live_directory(), self.pair)
        self.assertEqual(web.release('current'), self.targets[2])
        self.assertEqual(web.release('previous'), self.targets[1])
        self.assertFalse(self.targets[0].exists())
        self.remember.assert_called_once()

    def test_cleanup_failure_does_not_revert_a_published_prefix(self):
        with patch('web.shutil.rmtree', side_effect=OSError('locked')), patch('web.sys.stderr'):
            self.launch()
        self.assertEqual(web.release('current'), self.targets[2])
        self.assertEqual(web.release('previous'), self.targets[1])
        self.assertEqual(self.run.call_count, 1)
