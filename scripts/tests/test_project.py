"""Project identity and Docker safeguards. No running daemon required."""
import os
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
import project
import web


class ProjectTests(unittest.TestCase):
    def setUp(self):
        tmp = tempfile.TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        self.root = Path(tmp.name).resolve()
        self.name = project.compose_name('store')

    def test_module_slug_and_docker_names(self):
        for module, expected in [('github.com/kar1hsu/go-seed', 'goseed'), ('example.org/demo/v3', 'demo'),
                                 ('Go_Demo', 'go-demo'), ('123demo', 'p-123demo')]:
            (self.root / 'go.mod').write_text('module ' + module + '\n')
            self.assertEqual(project.module_name(self.root), expected)
        for module in ('a' * 180, 'foo-mini', 'app', 'mini', 'root', 'guest', 'my.org/goseed'):
            (self.root / 'go.mod').write_text('module ' + module + '\n')
            name = project.module_name(self.root)
            self.assertEqual(project.module_name(self.root), name)
            self.assertNotEqual(name, module.split('/')[-1])
            self.assertLessEqual(len(project.compose_name(name) + '_member'), 32)
        for name in ('', 'Shop', 'app', 'mini', 'root', 'guest', 'store-mini', 'a' * 21, '-abc', 'a-b-', 'a--b', 'ab_c', '123', 'a/x', 'a b', 'a$HOME'):
            with self.subTest(name=name), self.assertRaisesRegex(SystemExit, 'PROJECT_NAME'):
                project.compose_name(name)
        for value in ('127.0.0', '8.8.8', '172.32.0', '192.168.2.1', '10.0.0/24', '10.0.256'):
            with self.subTest(value=value), self.assertRaisesRegex(SystemExit, 'INGRESS_PREFIX'):
                project.validate_prefix(value)
        with self.assertRaisesRegex(SystemExit, 'Duplicate'):
            project.entries('PROJECT_NAME=store\nPROJECT_NAME=shop\n')

    def test_local_web_build_requires_no_generated_environment(self):
        (self.root / 'go.mod').write_text('module example.org/apps/store/v2\n')
        with patch.dict(os.environ, PROJECT_NAME='', VITE_UNSAFE_TOKEN='secret', VITE_BUILD_REVISION='forged'):
            scoped = web.local_build_environment(self.root)
            self.assertEqual(scoped['VITE_PROJECT_NAME'], self.name)
            self.assertNotIn('VITE_UNSAFE_TOKEN', scoped)
            self.assertEqual(scoped['VITE_BUILD_REVISION'], 'local')
        with patch.dict(os.environ, PROJECT_NAME='store-dev'):
            scoped = web.local_build_environment(self.root)
            self.assertEqual(scoped['VITE_PROJECT_NAME'], project.compose_name('store-dev'))
        self.assertFalse((self.root / project.ENV_FILE).exists())

    def test_version_only_exposes_commit_and_dirty_marker(self):
        (self.root / '.git').mkdir()
        with patch('web.subprocess.check_output', side_effect=['ab123456cdef', '?? private-filename']):
            self.assertEqual(web.revision(self.root), 'ab123456cdef-dirty')
        with patch('web.subprocess.check_output', return_value='not-a-revision'):
            self.assertEqual(web.revision(self.root), 'local')

    def test_first_install_skips_busy_port_without_crossing_editions(self):
        with patch('project.available', return_value=True):
            first = project.allocate(self.name)
        with patch('project.available', side_effect=lambda n: n != int(first['MYSQL_PORT'])):
            second = project.allocate(self.name)
        self.assertTrue(set(first.values()).isdisjoint(second.values()))
        for block in (first, second):
            self.assertEqual(len(set(block.values())), len(block))
            self.assertEqual((int(block['GATEWAY_PORT']) - 20000) // 16 % 2, int(project.MINI))
        with patch('project.available', return_value=False), self.assertRaisesRegex(SystemExit, 'No free'):
            project.allocate(self.name)

    def test_compose_never_inherits_foreign_selectors_or_passwords(self):
        settings = {'PROJECT_NAME': 'store'}
        with patch.dict(os.environ, COMPOSE_PROJECT_NAME='wrong', COMPOSE_FILE='other.yml', COMPOSE_PROFILES='*',
                        MYSQL_PASSWORD='shell', CHECKOUT_ID='wrong', GATEWAY_PORT='1', PROJECT_NAME='other'):
            self.assertEqual(compose.command(settings)[3:6], [project.ENV_FILE, '-p', self.name])
            clean = compose.docker_env(settings)
            self.assertFalse({'COMPOSE_PROJECT_NAME', 'COMPOSE_FILE', 'MYSQL_PASSWORD', 'GATEWAY_PORT'} & clean.keys())
            self.assertEqual(clean['PROJECT_NAME'], 'store')
            self.assertEqual(clean['COMPOSE_PROFILES'], '')
            self.assertEqual(clean['CHECKOUT_ID'], compose.checkout(ROOT))

    def test_refuse_foreign_checkout_even_with_copied_env_or_stopped_containers(self):
        (self.root / project.ENV_FILE).write_text('PROJECT_NAME=store\n')
        other = compose.checkout(self.root / 'other')
        for inventory in (
            [[f'{self.name}_mysql-data|{self.name}|{other}']],
            [[], [f'{self.name}_ingress|{self.name}|{other}']],
            [[], [], ['db-id'], ['redis|exited|' + str(self.root / 'other/deploy/compose')]],
        ):
            with self.subTest(inventory=inventory), patch('compose.output', side_effect=inventory), \
                 self.assertRaisesRegex(SystemExit, 'another checkout'):
                compose.check_owner(self.name, self.root)
        for suffix in ('mysql-data', 'files-data', 'redis-data'):
            with patch('compose.output', return_value=[f'{self.name}_{suffix}||']), self.assertRaisesRegex(SystemExit, 'Unmanaged'):
                compose.check_owner(self.name, self.root)

    def test_starts_refuse_active_previous_task_processes_but_allow_inspection(self):
        settings = {key: 'local' for key in compose.REQUIRED_CREDENTIALS}
        (self.root / project.ENV_FILE).write_text(''.join(f'{k}={v}\n' for k, v in settings.items()))
        volumes = [f'{self.name}_mysql-data|{self.name}|{compose.checkout(self.root)}']
        for service in ('system-worker', 'system-scheduler', 'worker', 'scheduler'):
            for state in ('running', 'restarting', 'paused', 'exited', 'dead'):
                row = f'{service}|{state}|{self.root}/deploy/compose'
                with self.subTest(service=service, state=state), patch('compose.check_volumes'), \
                     patch('compose.output', side_effect=[volumes, [], ['id'], [row]] * 2):
                    compose.check_owner(self.name, self.root)
                    if service.startswith('system-') and state not in ('exited', 'dead'):
                        with self.assertRaisesRegex(SystemExit, 'Previous task processes'):
                            compose.check_owner(self.name, self.root, starting=True)
                    else:
                        compose.check_owner(self.name, self.root, starting=True)

    def test_direct_task_rollout_also_checks_previous_processes(self):
        row = f'system-worker|running|{ROOT}/deploy/compose'
        with patch('compose.environment', return_value={'PROJECT_NAME': 'store'}), \
             patch('compose.output', side_effect=[[], [], ['id'], [row]]), patch('compose.subprocess.run') as run:
            with self.assertRaisesRegex(SystemExit, 'Previous task processes'):
                compose.main(['up', '-d', '--no-deps', 'worker', 'scheduler'])
            run.assert_not_called()

    def test_status_accepts_running_previous_process_and_still_checks_data(self):
        values = {key: 'local' for key in compose.REQUIRED_CREDENTIALS}
        values.update(PROJECT_NAME='store', GATEWAY_PORT='8088', ADMIN_WEB_PATH='/admin')
        (self.root / project.ENV_FILE).write_text(''.join(f'{k}={v}\n' for k, v in values.items()))
        volumes = [f'{self.name}_mysql-data|{self.name}|{compose.checkout(self.root)}']
        row = f'system-scheduler|running|{self.root}/deploy/compose'
        original = compose.check_owner
        def checked(name, **kwargs):
            return original(name, self.root, **kwargs)
        with patch('compose.local_project', return_value=self.name), patch.object(ops, 'ROOT', self.root), \
             patch('compose.check_owner', side_effect=checked), patch('ops.environment', return_value=values), \
             patch('compose.output', side_effect=[volumes, [], ['id'], [row]] * 2), \
             patch('compose.check_volumes') as verify, patch('compose.deployment', return_value=None), \
             patch('ops.web.release', return_value=None), patch('builtins.print'), \
             patch('ops.up.inspect_stack', return_value=({}, [{'Name': 'previous', 'Service': 'system-scheduler', 'State': 'running'}])):
            ops.inspect(strict=False)
            verify.assert_called_once()

    def test_direct_task_update_prepares_log_mounts_before_compose(self):
        gid = os.getegid() or 65532
        settings = {'PROJECT_NAME': 'store', 'LOG_GID': str(gid)}
        with patch('compose.environment', return_value=settings), patch.object(compose, 'ROOT', self.root), \
             patch('compose.checked', return_value=['docker', 'compose']), patch('compose.docker_env', return_value={}), \
             patch('compose.subprocess.run') as run:
            compose.main(['ps', '-a'])
            self.assertFalse((self.root / 'logs').exists())
            compose.main(['up', '-d', '--no-deps', 'worker', 'scheduler'])
            for name in ('worker', 'scheduler'):
                directory = self.root / 'logs' / name
                self.assertEqual(directory.stat().st_gid, gid)
                self.assertEqual(directory.stat().st_mode & 0o777, 0o770)
            (self.root / 'logs' / 'worker' / 'access.log').write_text('preserve')
            compose.main(['up', '-d', '--no-deps', 'worker'])
            self.assertEqual((self.root / 'logs' / 'worker' / 'access.log').read_text(), 'preserve')
            self.assertEqual(run.call_count, 3)

    def test_existing_resources_keep_their_original_labels(self):
        (self.root / project.ENV_FILE).write_text('PROJECT_NAME=store\n')
        owner = compose.checkout(self.root)
        volumes = [f'{self.name}_mysql-data|{self.name}|', f'{self.name}_redis-data|{self.name}|{owner}',
                   f'{self.name}_unknown|{self.name}|', 'other_files-data|other|']
        networks = [f'{self.name}_default|{self.name}|', f'{self.name}_web|{self.name}|{owner}']
        with patch('compose.output', side_effect=[volumes, networks, []]):
            unmarked = compose.check_owner(self.name, self.root)
        self.assertEqual(unmarked, {'volume': {'mysql-data'}, 'network': {'default'}})
        flag, path = compose.existing_resources(unmarked, self.root)
        self.assertEqual(flag, '-f')
        self.assertEqual(Path(path).read_text(), 'volumes:\n  mysql-data:\n    labels: !reset {}\n'
                                                 'networks:\n  default:\n    labels: !reset {}\n')
        # Subsequent fresh deployments must ignore the old local override.
        self.assertEqual(compose.existing_resources({}, self.root), [])

    def test_existing_resources_refuse_symlinked_data_directory(self):
        (self.root / '.data').symlink_to(self.root)
        with self.assertRaisesRegex(SystemExit, 'symlinked'):
            compose.existing_resources({'network': {'web'}}, self.root)

    def test_same_directory_cannot_reuse_local_releases_with_other_volumes(self):
        owner = compose.checkout(self.root)
        previous = project.compose_name('previous')
        for inventory in ([[f'{previous}_mysql-data|{previous}|{owner}']],
                          [[], [f'{previous}_web|{previous}|{owner}']]):
            with patch('compose.output', side_effect=inventory), self.assertRaisesRegex(SystemExit, 'already owns'):
                compose.check_owner(self.name, self.root)

    def test_shutdown_checks_owner_then_targets_only_this_project(self):
        with patch('compose.environment', return_value={'PROJECT_NAME': 'store'}), \
             patch('compose.check_owner') as guard, patch('compose.deployment', return_value=None), patch('compose.subprocess.run') as run:
            guard.side_effect = SystemExit('foreign')
            with self.assertRaisesRegex(SystemExit, 'foreign'):
                compose.main(['--profile', '*', 'down'])
            run.assert_not_called()
            guard.side_effect = None
            guard.return_value = {}
            compose.main(['--profile', '*', 'down'])
            guard.assert_called_with(self.name, starting=False)
            args = run.call_args.args[0]
            self.assertEqual(args[3:6], [project.ENV_FILE, '-p', self.name])
            self.assertEqual(args[-3:], ['--profile', '*', 'down'])
            for selector in ['-p', '-pother', '--project-name=other', '--env-file', '-f', '-fforeign.yml']:
                with self.assertRaises(SystemExit):
                    compose.main([selector, 'down'])
            run.assert_called_once()

    def test_profiles_and_unrelated_docker_resources(self):
        self.assertEqual(compose.compose_verb(['--profile', '*', 'logs', '-f', 'redis']), 'logs')
        self.assertEqual(compose.compose_verb(['--profile=observability', 'up', '-d']), 'up')
        for args in (['down', '-pwrong'], ['up', '--env-file=other'], ['--profile', 'x', '-fother', 'up']):
            with self.assertRaises(SystemExit):
                compose.compose_verb(args)
        unrelated = f'{self.name}_test_logs|{self.name}_test|'
        with patch('compose.output', side_effect=[[unrelated], [], []]):
            compose.check_owner(self.name, self.root)

    def test_network_checks_include_overlap_and_existing_project(self):
        settings = {'PROJECT_NAME': 'store', 'INGRESS_PREFIX': '10.240.80'}
        with patch('compose.output', side_effect=[['net'], [self.name + '_ingress 10.240.80.0/28', 'unrelated 172.16.0.0/16']]):
            compose.check_network(settings)
        for row in ('other 10.240.0.0/16', self.name + '_ingress 10.240.81.0/28'):
            with patch('compose.output', side_effect=[['net'], [row]]), self.assertRaisesRegex(SystemExit, 'INGRESS_PREFIX'):
                compose.check_network(settings)

    def test_only_explicit_up_accepts_a_data_change(self):
        (self.root / 'Makefile').write_bytes((ROOT / 'Makefile').read_bytes())
        (self.root / 'scripts').mkdir()
        (self.root / 'scripts/up.py').write_text('import os\nprint("confirm=" + os.getenv("CONFIRM_DATA_CHANGE", ""))\n')
        def invoke(*args):
            # Nested GNU Make prints directory messages on Linux. Inspect
            # only the probe output, including when invoked from make test.
            return subprocess.check_output(
                ['make', '-s', '--no-print-directory', *args], cwd=self.root, text=True,
                env=dict(os.environ, CONFIRM_DATA_CHANGE='inherited', MAKEFLAGS='', MAKELEVEL='1')).strip()
        self.assertEqual(invoke('up'), 'confirm=')
        self.assertEqual(invoke('up', 'CONFIRM_DATA_CHANGE=store'), 'confirm=store')
        self.assertEqual(invoke('rebuild', 'CONFIRM_DATA_CHANGE=store'), 'confirm=')
        self.assertEqual(invoke('up', 'CONFIRM_DATA_CHANGE=$(shell touch PWN)'), 'confirm=$(shell touch PWN)')
        self.assertFalse((self.root / 'PWN').exists())

    def test_make_treats_project_name_as_data(self):
        (self.root / 'Makefile').write_bytes((ROOT / 'Makefile').read_bytes())
        (self.root / 'scripts').mkdir()
        (self.root / 'scripts/init-env.py').write_text('import os\nprint(os.environ["PROJECT_NAME"])\n')
        result = subprocess.check_output(['make', 'init', 'PROJECT_NAME=$(shell touch PWN)'], cwd=self.root, text=True)
        self.assertIn('$(shell touch PWN)', result)
        self.assertFalse((self.root / 'PWN').exists())
