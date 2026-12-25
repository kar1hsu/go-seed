"""Exercise runtime image ownership and cleanup without a Docker daemon."""
import importlib.util
from pathlib import Path
import subprocess
import sys
import unittest
from unittest.mock import patch

ROOT = Path(__file__).resolve().parents[2]
sys.path.insert(0, str(ROOT / 'scripts'))
spec = importlib.util.spec_from_file_location('runtime_images', ROOT / 'scripts/test-runtime.py')
runtime = importlib.util.module_from_spec(spec)
spec.loader.exec_module(runtime)


class RuntimeImageTests(unittest.TestCase):
    def test_select_task_stage_only_for_worker_and_scheduler(self):
        for name, config in runtime.SERVICE_CONFIGS.items():
            with self.subTest(name=name), patch('subprocess.check_output', side_effect=['', 'mine', 'mine']), \
                    patch('subprocess.run') as run:
                path = Path(config).parent.parent.as_posix()
                with runtime.runtime_image(path):
                    build = run.call_args.args[0]
                    target = 'task' if name in ('worker', 'scheduler') else 'backend'
                    self.assertEqual(build[build.index('--target') + 1], target)
                    self.assertIn('SERVICE_PATH=' + path, build)

    def test_remove_only_owned_tag_after_success_or_failure(self):
        for failure in ('none', 'build', 'verify'):
            with self.subTest(failure=failure), patch('subprocess.check_output') as lookup, \
                    patch('subprocess.run') as run:
                lookup.side_effect = ['', 'sha256:fixture', 'sha256:fixture']
                if failure == 'build':
                    run.side_effect = [subprocess.CalledProcessError(1, 'build'), None]
                try:
                    with runtime.runtime_image('services/worker') as image:
                        self.assertEqual(image, 'sha256:fixture')
                        if failure == 'verify':
                            raise subprocess.CalledProcessError(1, 'verify')
                except subprocess.CalledProcessError as error:
                    self.assertEqual(error.cmd, failure)
                else:
                    self.assertEqual(failure, 'none')
                build, cleanup = [call.args[0] for call in run.call_args_list]
                tag = build[build.index('--tag') + 1]
                self.assertRegex(tag, r'^goseed-runtime-test:[a-f0-9]{32}$')
                owner = build[build.index('--label') + 1]
                self.assertTrue(owner.endswith('=' + tag.split(':')[1]))
                self.assertIn('reference=' + tag, lookup.call_args.args[0])
                self.assertIn('label=' + owner, lookup.call_args.args[0])
                self.assertEqual(cleanup, ['docker', 'image', 'rm', tag])

    def test_preexisting_or_reassigned_tag_is_not_removed(self):
        with patch('subprocess.check_output', return_value='foreign'), patch('subprocess.run') as run:
            with self.assertRaisesRegex(RuntimeError, 'already exists'), runtime.runtime_image('services/worker'):
                self.fail('must not use preexisting image')
            run.assert_not_called()
        for current in ('', 'replacement'):
            with patch('subprocess.check_output', side_effect=['', 'mine', current]), patch('subprocess.run') as run:
                with runtime.runtime_image('services/worker') as image:
                    self.assertEqual(image, 'mine')
                self.assertEqual(run.call_count, 1)
                self.assertEqual(run.call_args.args[0][:2], ['docker', 'build'])
