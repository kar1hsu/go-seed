"""Cold backup and rollback checks with synthetic data only."""
from contextlib import ExitStack
from io import BytesIO
import json
import os
from pathlib import Path
import subprocess
import sys
import tarfile
import tempfile
import unittest
from unittest.mock import patch

ROOT = Path(__file__).resolve().parents[2]
sys.path.insert(0, str(ROOT / 'scripts'))
import backup
import compose
import ops
import up
from env import validate_local
from project import ENV_FILE, MINI, entries


class DeploymentChecks(unittest.TestCase):
    def test_first_install_preflight_is_read_only(self):
        with tempfile.TemporaryDirectory() as work:
            root = Path(work)
            (root / '.env.example').write_bytes((ROOT / '.env.example').read_bytes())
            with patch.dict(ops.os.environ, PROJECT_NAME='shop'), patch('project.available', return_value=True):
                settings, cmd, env = ops.preview(root)
            self.assertEqual(set(root.iterdir()), {root / '.env.example'})
            self.assertEqual(env['ADMIN_TOKEN_PRIVATE_KEY'], 'preflight')
            self.assertFalse(settings['ADMIN_TOKEN_PRIVATE_KEY'])
            self.assertEqual(cmd[3], '.env.example')
            self.assertEqual(cmd[5], compose.compose_name('shop'))
            self.assertIn('127.0.0.1:' + settings['GATEWAY_PORT'], settings['ADMIN_ALLOWED_ORIGINS'])

    def test_init_and_preflight_require_valid_credentials_and_gid(self):
        for password, gid in [('admin', '10'), ('password', '0'), ('password', 'abc'), ('password', '-1')]:
            with self.assertRaises(SystemExit):
                validate_local(dict(ADMIN_BOOTSTRAP_PASSWORD=password, LOG_GID=gid))

    def test_exited_container_does_not_own_an_active_port(self):
        settings = dict(GRAFANA_ENABLED='false', PROJECT_NAME='sample')
        model = dict(name=compose.compose_name('sample'), services={})
        rows = [dict(Service='app-api', State=state, Publishers=[dict(PublishedPort=port)])
                for state, port in [('running', 7000), ('exited', 7001)]]
        for ps in (json.dumps(rows), '\n'.join(map(json.dumps, rows))):
            with patch.object(up, 'output', side_effect=[json.dumps(model), ps]), patch.object(up, 'validate') as check:
                self.assertEqual(up.inspect_stack(settings, ['compose'], env={}), (model, rows))
                check.assert_called_once_with(settings, model, {('app-api', 7000)})

    def test_recovery_requires_fresh_command_line_confirmations(self):
        with tempfile.TemporaryDirectory() as work:
            root = Path(work)
            (root / 'Makefile').write_bytes((ROOT / 'Makefile').read_bytes())
            (root / 'scripts').mkdir()
            for script in ('backup.py', 'ops.py'):
                (root / 'scripts' / script).write_text(
                    'import os\nprint(os.getenv("CONFIRM", "") + "|" + os.getenv("WITHOUT_ROLLBACK", ""))\n')

            def invoke(*args):
                return subprocess.check_output(
                    ['make', '-s', '--no-print-directory', *args], cwd=root, text=True,
                    env=dict(os.environ, CONFIRM='store', WITHOUT_ROLLBACK='1', MAKEFLAGS='')).strip()

            for target in ('restore', 'restore-rollback', 'adopt-infra'):
                with self.subTest(target=target):
                    self.assertEqual(invoke(target), '|')
                    self.assertEqual(invoke(target, 'CONFIRM=store'), 'store|')
            self.assertEqual(invoke('restore', 'CONFIRM=store', 'WITHOUT_ROLLBACK=1'), 'store|1')

    def test_make_rebuild_and_untrusted_arguments(self):
        with tempfile.TemporaryDirectory() as work:
            root = Path(work)
            (root / 'Makefile').write_bytes((ROOT / 'Makefile').read_bytes())
            (root / 'scripts').mkdir()
            (root / 'scripts/backup.py').write_text('import os\nprint(os.environ["BACKUP"],os.environ["CONFIRM"])')
            output = subprocess.check_output(['make', '-n', 'rebuild'], text=True, cwd=root)
            self.assertIn('scripts/up.py --build --publish-web', output)
            value = '$(shell touch bad)'
            result = subprocess.check_output(['make', 'restore', 'BACKUP=' + value, 'CONFIRM=' + value],
                                             text=True, cwd=root)
            self.assertIn(value + ' ' + value, result)
            self.assertFalse((root / 'bad').exists())


def archive(file, files):
    with tarfile.open(file, 'w:gz') as tar:
        for name, payload in files.items():
            item = tarfile.TarInfo(name)
            if payload is None:
                item.type = tarfile.SYMTYPE
                item.linkname = '/etc'
            else:
                item.size = len(payload)
            tar.addfile(item, BytesIO(payload or b''))
    file.chmod(0o600)


class RecoveryTests(unittest.TestCase):
    def setUp(self):
        stack = ExitStack()
        self.addCleanup(stack.close)
        self.root = Path(stack.enter_context(tempfile.TemporaryDirectory()))
        self.project = compose.compose_name('trial')
        self.directory = self.root / 'backup'
        self.directory.mkdir(mode=0o700)
        self.uuid = '11111111-2222-4333-8444-555555555555'
        self.settings = entries((ROOT / '.env.example').read_text())
        for key in compose.REQUIRED_CREDENTIALS + ['ADMIN_TOKEN_PUBLIC_KEY', 'MEMBER_TOKEN_PUBLIC_KEY']:
            self.settings[key] = 'private'
        self.settings.update(PROJECT_NAME='trial', MYSQL_DATABASE='s', MEMBER_MYSQL_DATABASE='m')
        self.env = self.directory / 'settings.env'
        self.env.write_text(''.join(f'{k}={v}\n' for k, v in self.settings.items()))
        self.env.chmod(0o600)
        self.files = {
            'files-data': {'20270101/example': b'attachment'},
            'mysql-data': {'auto.cnf': f'[auto]\nserver-uuid={self.uuid}\n'.encode(),
                           'mysql.ibd': b'system', 'ibdata1': b'data',
                           's/goose_db_version.ibd': b'v1', 'm/goose_db_version.ibd': b'v1'},
            'redis-data': {'appendonlydir/appendonly.aof.manifest': b'file part seq 1 type i startoffset 0 endoffset 71\n',
                           'appendonlydir/part': b''},
            'rabbitmq-data': {'.erlang.cookie': b'fixture', 'mnesia/rabbit@trial-rabbitmq/state': b'fixture'},
        }
        for key in backup.VOLUMES:
            archive(self.directory / (key + '.tar.gz'), self.files[key])
        self.manifest = dict(version=1, project=self.project, edition=backup.EDITION, images=backup.images(),
                             mysql=[self.uuid, 's', 'm'])
        self.save_manifest()
        self.local = self.root / ENV_FILE
        self.local.write_bytes(self.env.read_bytes())
        stack.enter_context(patch('backup.ROOT', self.root))
        stack.enter_context(patch('backup.images', return_value=self.manifest['images']))
        (self.root / '.env.example').write_bytes((ROOT / '.env.example').read_bytes())
        self.volume_map = {compose.volume_name(self.project, k): 'old' for k in backup.VOLUMES}
        self.transfers = []
        self.generation = 'r' + 'a' * 16
        stack.enter_context(patch('backup.secrets.token_hex', return_value='a' * 16))
        stack.enter_context(patch('compose.output', side_effect=self.docker))
        stack.enter_context(patch('backup.transfer', side_effect=self.transfer))
        stack.enter_context(patch('backup.up_pending', return_value=False))
        # Keep even a successful simulated restore confined to a temporary directory.
        for name in ['deployment', 'save_record', 'check_owner', 'remember']:
            func = getattr(compose, name)
            stack.enter_context(patch.object(compose, name, side_effect=self.scoped(func)))
        stack.enter_context(patch('builtins.print'))

    def scoped(self, func):
        def run(*args, **kwargs):
            if len(args) == 1:
                kwargs['root'] = self.root
            return func(*args, **kwargs)
        return run

    def save_manifest(self):
        self.manifest['sha256'] = {name: backup.digest(self.directory / name) for name in backup.FILES}
        file = self.directory / 'manifest.json'
        file.write_text(json.dumps(self.manifest))
        file.chmod(0o600)

    def docker(self, kind, *args):
        if kind in ('ps', 'network'):
            return []
        self.assertEqual(kind, 'volume')
        if args[0] == 'ls':
            if '--format' in args:
                return [f'{name}|{self.project}|{compose.checkout(self.root)}' for name in self.volume_map]
            return list(self.volume_map)
        if args[0] == 'create':
            self.assertNotIn(args[-1], self.volume_map)
            self.assertIn('io.goseed.restore=' + self.generation, args)
            self.volume_map[args[-1]] = 'new'
            return [args[-1]]
        self.assertEqual(args[0], 'inspect')
        if 'Labels' in args[2]:
            return [self.generation]
        return [f'{name}|{self.volume_map[name]}' for name in args[3:]]

    def transfer(self, name, file, *, restore):
        self.assertTrue(restore)
        self.assertEqual(self.volume_map[name], 'new')
        self.transfers.append(name)

    def restore(self):
        backup.restore(self.project, self.directory, self.project)

    def remember(self):
        compose.remember(self.project, mysql=self.manifest['mysql'])

    def test_verification_and_explicit_confirmation_precede_all_writes(self):
        backup.verify(self.directory, self.project)
        for confirmation in [None, '', 'yes', 'wrong']:
            with self.assertRaisesRegex(SystemExit, 'CONFIRM='):
                backup.restore(self.project, self.directory, confirmation)
        with self.assertRaisesRegex(SystemExit, 'Incompatible'):
            backup.verify(self.directory, 'wrong')
        self.manifest['edition'] = 'full' if MINI else 'mini'
        self.save_manifest()
        with self.assertRaisesRegex(SystemExit, 'Incompatible'):
            self.restore()
        self.assertEqual(len(self.volume_map), len(backup.VOLUMES))

    def test_checksum_permissions_symlinks_and_incomplete_credentials(self):
        self.env.chmod(0o644)
        with self.assertRaisesRegex(SystemExit, 'private'):
            self.restore()
        self.env.chmod(0o600)
        self.env.write_text(self.env.read_text().replace('ADMIN_RPC_SECRET=private', 'ADMIN_RPC_SECRET='))
        with self.assertRaisesRegex(SystemExit, 'checksum'):
            self.restore()
        self.save_manifest()
        with self.assertRaisesRegex(SystemExit, 'credentials'):
            self.restore()
        self.env.unlink()
        self.env.symlink_to(self.local)
        with self.assertRaisesRegex(SystemExit, 'symlinked'):
            self.restore()

    def test_corrupt_archives_are_rejected_even_if_hash_matches(self):
        for key, files in [('files-data', {'../outside': b'bad'}), ('files-data', {'link': None}),
                           ('redis-data', {'appendonlydir/appendonly.aof.manifest': b'file gone seq 1 type i\n'}),
                           ('mysql-data', dict(self.files['mysql-data'], ibdata1=b'')),
                           ('rabbitmq-data', {'mnesia/state': b'wrong'})]:
            with self.subTest(key=key):
                path = self.directory / (key + '.tar.gz')
                archive(path, files)
                with self.assertRaises(SystemExit):
                    backup.verify_archive(path, key, self.settings)
        self.assertFalse((self.root / 'outside').exists())

    def test_live_or_attached_volumes_cannot_be_used(self):
        for results in ([['container']], [[], ['volume'], ['other']]):
            with patch.object(compose, 'output', side_effect=results), self.assertRaises(SystemExit):
                backup.offline(self.project)

    def test_legacy_data_requires_a_rollback_record_before_switching(self):
        with self.assertRaisesRegex(SystemExit, 'legacy'):
            self.restore()
        self.assertFalse(self.transfers)
        compose.check_owner(self.project, starting=True)

    def test_damaged_unregistered_volumes_are_retained_during_explicit_recovery(self):
        existing = self.volume_map.copy()
        with self.assertRaisesRegex(SystemExit, 'CONFIRM='):
            backup.restore(self.project, self.directory, 'wrong', without_rollback=True)
        self.assertFalse(self.transfers)
        backup.restore(self.project, self.directory, self.project, without_rollback=True)
        record = compose.deployment(self.project)
        self.assertNotIn('previous', record)
        self.assertTrue(existing.items() <= self.volume_map.items())
        self.assertEqual(record['generation'], self.generation)
        compose.check_owner(self.project, starting=True)

    def test_backup_settings_must_explicitly_name_both_databases_and_queue(self):
        text = self.env.read_text()
        for key in ['MYSQL_DATABASE', 'MEMBER_MYSQL_DATABASE', 'QUEUE_NAME', 'APP_NAMESPACE']:
            with self.subTest(key=key):
                self.env.write_text(''.join(row for row in text.splitlines(keepends=True)
                                            if not row.startswith(key + '=')))
                self.save_manifest()
                with self.assertRaisesRegex(SystemExit, 'credentials or identities'):
                    self.restore()
        self.assertFalse(self.transfers)

    def test_rollback_uses_original_identity_when_current_env_is_lost(self):
        original = self.local.read_text().replace('MYSQL_DATABASE=s\n', 'MYSQL_DATABASE=old_system\n')
        original = original.replace('MEMBER_MYSQL_DATABASE=m\n', 'MEMBER_MYSQL_DATABASE=old_member\n')
        self.local.write_text(original)
        compose.remember(self.project, mysql=[self.uuid, 'old_system', 'old_member'])
        previous = compose.deployment(self.project)
        self.local.unlink()
        self.restore()
        selected = compose.deployment(self.project)
        self.assertEqual(selected['previous'], previous)
        self.assertNotEqual(selected['dataIdentity'], previous['dataIdentity'])
        with self.assertRaisesRegex(SystemExit, 'identity changed'):
            backup.rollback(self.project, self.project)
        self.assertEqual(compose.deployment(self.project), selected)
        self.local.write_text(original)
        backup.rollback(self.project, self.project)
        self.assertEqual(compose.deployment(self.project), previous)
        compose.check_owner(self.project, starting=True)

    def test_previous_queue_settings_survive_restore_and_successful_restart(self):
        old = self.local.read_text().replace('QUEUE_NAME=' + self.settings['QUEUE_NAME'], 'QUEUE_NAME=old_queue')
        self.local.write_text(old)
        self.remember()
        self.local.write_text(self.env.read_text())
        with self.assertRaisesRegex(SystemExit, 'identity changed'):
            backup.backup(self.project)
        self.restore()
        self.remember()
        with self.assertRaisesRegex(SystemExit, 'identity changed'):
            backup.rollback(self.project, self.project)
        self.local.write_text(old)
        backup.rollback(self.project, self.project)
        compose.check_owner(self.project, starting=True)

    def test_wrong_generation_settings_cannot_start_or_replace_the_registered_identity(self):
        self.remember()
        self.restore()
        active = compose.deployment(self.project)
        for key in ['QUEUE_NAME', 'QUEUE_DB' if MINI else 'RABBITMQ_VHOST', 'APP_NAMESPACE',
                    'ADMIN_TOKEN_PRIVATE_KEY', 'STORAGE_DRIVER']:
            with self.subTest(key=key), patch.dict(up.os.environ, CONFIRM_DATA_CHANGE=self.project):
                value = '3' if key == 'QUEUE_DB' else 'changed'
                self.local.write_text(self.env.read_text().replace(key + '=' + self.settings[key], key + '=' + value))
                for flags in (dict(starting=True), dict(starting=True, confirm_data_change='wrong')):
                    with self.assertRaisesRegex(SystemExit, 'identity changed'):
                        compose.check_owner(self.project, **flags)
                with self.assertRaisesRegex(SystemExit, 'identity changed'):
                    compose.checked(self.settings, maintenance=True)
                with self.assertRaisesRegex(SystemExit, 'identity changed'):
                    self.remember()
                self.assertNotIn('CONFIRM_DATA_CHANGE', compose.docker_env(self.settings))
                self.assertEqual(compose.deployment(self.project), active)
        self.local.write_text(self.env.read_text() + 'ADMIN_WEB_PATH=/office\nGATEWAY_PORT=30123\n')
        compose.check_owner(self.project, starting=True)
        self.remember()
        self.assertEqual(compose.deployment(self.project), active)

    def test_confirmed_change_does_not_allow_missing_keys_database_or_volume_changes(self):
        self.remember()
        before = compose.deployment(self.project)
        flags = dict(starting=True, confirm_data_change=self.project)
        for key, value, reason in [('QUEUE_NAME', '', 'Incomplete'), ('MYSQL_DATABASE', 'other', 'Database names')]:
            self.local.write_text(self.env.read_text().replace(key + '=' + self.settings[key], key + '=' + value))
            with self.assertRaisesRegex(SystemExit, reason):
                compose.check_owner(self.project, **flags)
        self.local.write_text(self.env.read_text().replace('STORAGE_DRIVER=local', 'STORAGE_DRIVER=s3'))
        compose.check_owner(self.project, **flags)
        self.volume_map[compose.volume_name(self.project, 'files-data')] = 'replaced'
        with self.assertRaisesRegex(SystemExit, 'Replaced data volumes'):
            compose.check_owner(self.project, **flags)
        self.assertEqual(compose.deployment(self.project), before)

    def test_only_confirmed_up_can_record_a_planned_rotation_after_success(self):
        self.remember()
        before = compose.deployment(self.project)
        self.local.write_text(self.env.read_text().replace('ADMIN_REFRESH_KEY=private', 'ADMIN_REFRESH_KEY=rotated'))
        new = entries(self.local.read_text())
        model = dict(name=self.project, services={k: {'image': v} for k, v in before['images'].items()})
        with ExitStack() as stack:
            stack.enter_context(patch.dict(up.os.environ, clear=True))
            stack.enter_context(patch.object(up, 'ROOT', self.root))
            stack.enter_context(patch.object(up, 'WEB', self.root / 'web'))
            stack.enter_context(patch.object(up, 'STATE', self.root / 'installing'))
            stack.enter_context(patch.object(up, 'environment', return_value=new))
            stack.enter_context(patch.object(up, 'inspect_stack', return_value=(model, [])))
            stack.enter_context(patch.object(up, 'database_identity', return_value=before['mysql']))
            stack.enter_context(patch.object(up, 'initialize_databases', return_value=False))
            stack.enter_context(patch.object(up, 'release_base', return_value='/admin/'))
            stack.enter_context(patch.object(up, 'verify', side_effect=[RuntimeError('gateway'), None]))
            stack.enter_context(patch.object(compose, 'check_network'))
            stack.enter_context(patch.object(compose, 'existing_resources', return_value=[]))
            for name in ('ensure_images', 'release', 'apply'):
                stack.enter_context(patch.object(up, name))
            run = stack.enter_context(patch.object(up, 'run'))
            run.side_effect = lambda *a, **kw: self.assertNotIn('CONFIRM_DATA_CHANGE', up.os.environ)
            for confirmation, error in [('', 'identity changed'), ('wrong', 'full Compose')]:
                up.os.environ['CONFIRM_DATA_CHANGE'] = confirmation
                with self.assertRaisesRegex(SystemExit, error):
                    up.start()
            self.assertTrue(all(call.args == ('docker', 'compose', 'version') for call in run.call_args_list))
            up.os.environ['CONFIRM_DATA_CHANGE'] = self.project
            with self.assertRaisesRegex(RuntimeError, 'gateway'):
                up.start()
            self.assertEqual(compose.deployment(self.project), before)
            with self.assertRaisesRegex(SystemExit, 'identity changed'):
                up.start()
            up.os.environ['CONFIRM_DATA_CHANGE'] = self.project
            up.start()
            self.assertEqual(compose.deployment(self.project), dict(before, dataIdentity=compose.data_identity(new)))
            compose.check_owner(self.project, starting=True)

    def test_unrecorded_complete_legacy_volumes_are_never_a_new_deployment(self):
        self.assertFalse(compose.legacy_web(self.root))
        compose.check_owner(self.project, starting=True)
        compose.remember(self.project)
        self.assertIsNone(compose.deployment(self.project))
        existing = compose.established(self.project, self.root)
        self.assertTrue(existing)
        with patch.object(up, 'run') as run, patch.object(up, 'sql') as sql:
            for found, reason in [([None, None], 'empty databases'), ([[1], None], 'migrations differ')]:
                with patch.object(up, 'STATE', self.root / 'installing'), self.assertRaisesRegex(SystemExit, reason):
                    up.database_plan(self.settings, found, [[1], [1]], established=existing)
            run.assert_not_called()
            sql.assert_not_called()
        (compose.data_dir(self.root)).mkdir(parents=True)
        (compose.data_dir(self.root) / 'installing').touch()
        self.assertFalse(compose.established(self.project, self.root))

    def test_image_change_refused_before_start_and_original_record_retained(self):
        self.remember()
        before = compose.deployment(self.project)
        for service in compose.INFRA:
            images = {**before['images'], service: 'new:unreviewed'}
            with self.subTest(service=service), patch.object(compose, 'infrastructure_images', return_value=images), \
                    patch.object(compose, 'environment', return_value=self.settings), patch('compose.subprocess.run') as run:
                for command in [['up', '-d', *compose.INFRA], ['restart', service]]:
                    with self.assertRaisesRegex(SystemExit, 'Infrastructure versions changed'):
                        compose.main(command)
                run.assert_not_called()
                with self.assertRaisesRegex(SystemExit, 'Infrastructure versions changed'):
                    compose.check_owner(self.project, starting=True)
            self.assertEqual(compose.deployment(self.project), before)

    def next_generation(self):
        self.generation = 'r' + 'b' * 16
        backup.secrets.token_hex.return_value = 'b' * 16

    def test_lost_record_with_ambiguous_volumes_requires_explicit_restore(self):
        self.remember()
        self.restore()
        original = self.volume_map.copy()
        (compose.data_dir(self.root) / 'deployment.json').unlink()
        with self.assertRaisesRegex(SystemExit, 'without a deployment record'):
            compose.check_owner(self.project, starting=True)
        with self.assertRaisesRegex(SystemExit, 'without a deployment record'):
            backup.backup(self.project)
        self.next_generation()
        self.restore()
        selected = compose.deployment(self.project)
        self.assertEqual(selected['generation'], self.generation)
        self.assertNotIn('previous', selected)
        self.assertTrue(original.items() <= self.volume_map.items())
        compose.check_owner(self.project, starting=True)

    def test_failed_second_restore_keeps_both_active_and_rollback_records(self):
        self.remember()
        self.restore()
        before = compose.deployment(self.project)
        self.next_generation()
        with patch.object(Path, 'replace', side_effect=OSError('disk full')), self.assertRaisesRegex(OSError, 'disk full'):
            self.restore()
        self.assertEqual(compose.deployment(self.project), before)
        backup.rollback(self.project, self.project)
        self.assertNotIn('generation', compose.deployment(self.project))

    def test_only_one_rollback_and_matching_queue_identity_allowed(self):
        self.remember()
        self.restore()
        first = self.generation
        self.next_generation()
        self.restore()
        before = compose.deployment(self.project)
        self.assertNotIn('previous', before['previous'])
        for key in ['APP_NAMESPACE', 'QUEUE_NAME', 'QUEUE_DB' if MINI else 'RABBITMQ_VHOST']:
            value = '3' if key == 'QUEUE_DB' else 'changed'
            self.local.write_text(self.env.read_text().replace(key + '=' + self.settings[key], key + '=' + value))
            with self.assertRaisesRegex(SystemExit, 'identity changed'):
                backup.rollback(self.project, self.project)
            self.assertEqual(compose.deployment(self.project), before)
        self.local.write_text(self.env.read_text().replace('ADMIN_WEB_PATH=/admin', 'ADMIN_WEB_PATH=/other'))
        backup.rollback(self.project, self.project)
        self.assertEqual(compose.deployment(self.project)['generation'], first)
        with self.assertRaisesRegex(SystemExit, 'No previous'):
            backup.rollback(self.project, self.project)

    def test_interrupted_restore_never_selects_partial_data(self):
        self.remember()
        self.assertIsNone(compose.deployment(self.project).get('generation'))
        with patch.object(backup, 'transfer', side_effect=[None, OSError('disk full')]), self.assertRaises(OSError):
            self.restore()
        self.assertIsNone(compose.deployment(self.project).get('generation'))
        compose.check_owner(self.project, starting=True)

    def test_restore_uses_fresh_volumes_and_rollback_reselects_the_original(self):
        self.remember()
        self.restore()
        selected = compose.deployment(self.project)
        self.assertEqual(selected['generation'], self.generation)
        self.assertEqual(len(self.transfers), len(backup.VOLUMES))
        compose.check_owner(self.project, starting=True)
        _, overlay = compose.existing_resources({}, self.root, selected)
        for key in backup.VOLUMES:
            self.assertIn('name: ' + compose.volume_name(self.project, key, selected), Path(overlay).read_text())
            self.assertEqual(self.volume_map[compose.volume_name(self.project, key)], 'old')
        with self.assertRaisesRegex(SystemExit, 'CONFIRM'):
            backup.rollback(self.project, 'no')
        backup.rollback(self.project, self.project)
        self.assertNotIn('generation', compose.deployment(self.project))
        with self.assertRaisesRegex(SystemExit, 'No previous'):
            backup.rollback(self.project, self.project)

    def test_restore_missing_env_and_volumes(self):
        self.local.unlink()
        self.volume_map.clear()
        self.restore()
        self.assertEqual(self.local.read_bytes(), self.env.read_bytes())
        self.assertEqual(self.local.stat().st_mode & 0o777, 0o600)
        compose.check_owner(self.project, starting=True)

    def test_changed_environment_is_not_overwritten(self):
        self.local.write_text(self.local.read_text().replace('MYSQL_PASSWORD=private', 'MYSQL_PASSWORD=different'))
        with self.assertRaisesRegex(SystemExit, 'Conflicting'):
            self.restore()
        self.assertFalse(self.transfers)
