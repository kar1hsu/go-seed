"""Exercise the CLI without a running API, local settings or credentials."""
from contextlib import redirect_stderr, redirect_stdout
import io
import json
from pathlib import Path
import runpy
import subprocess
import sys
import unittest
from unittest.mock import patch

SCRIPTS = Path(__file__).resolve().parents[1]
sys.path.insert(0, str(SCRIPTS))
from http_smoke import run_http
from project import MINI


class HttpSmokeTests(unittest.TestCase):
    cases = [
        ('auth', 'TestHTTPAuthLifecycle', 'AUTH_SMOKE_URL', './services/system/internal/application/auth'),
        ('rbac', 'TestHTTPManagement', 'RBAC_SMOKE_URL', './services/system/internal/application/management'),
        ('member', 'TestHTTPMember', 'MEMBER_SMOKE', './services/member/internal/application/account'),
    ]

    def test_http_runs_exact_test_with_empty_override_and_redacts_go_output(self):
        for name, test, key, package in self.cases:
            output = io.StringIO()
            events = [dict(Test=test, Action='output', Output='private-fixture'),
                      dict(Test=test, Action='pass'), dict(Action='pass')]
            result = subprocess.CompletedProcess([], 0, '\n'.join(map(json.dumps, events)), 'private-fixture')
            settings = {'ADMIN_API_PORT': '23456', key: ''}
            with self.subTest(name=name), patch('env.environment', return_value=settings), \
                    patch.object(sys, 'argv', [name, '--http']), patch('subprocess.run', return_value=result) as run, \
                    redirect_stdout(output), redirect_stderr(output):
                runpy.run_path(str(SCRIPTS / f'test-{name}.py'))
                command = run.call_args.args[0]
                self.assertIn('-race', command)
                self.assertEqual(command[-4:], ['-json', '-run', f'^{test}$', package])
                self.assertEqual(run.call_args.kwargs['env'][key], '1' if name == 'member' else 'http://127.0.0.1:23456')
                self.assertTrue(run.call_args.kwargs['capture_output'])
                self.assertEqual(output.getvalue(), f'PASS {test}\n')

    def test_skip_empty_match_other_tests_and_process_failures_never_pass(self):
        test = 'TestHTTPMember'
        passed = json.dumps(dict(Test=test, Action='pass'))
        for status, stdout in [
            (0, ''), (0, '{"Action":"pass"}'), (0, json.dumps(dict(Test=test, Action='skip'))),
            (0, json.dumps(dict(Test=test + '/child', Action='pass'))),
            (0, 'private-fixture'), (1, passed), (1, 'private-fixture'),
        ]:
            result = subprocess.CompletedProcess([], status, stdout, 'private-fixture')
            with self.subTest(status=status, stdout=stdout), patch('subprocess.run', return_value=result), \
                    self.assertRaisesRegex(SystemExit, test) as failure:
                run_http(['go', 'test'], './test', test, {})
            self.assertNotIn('private-fixture', str(failure.exception))

    def test_non_http_suites_keep_their_packages_and_flags(self):
        extra = {'auth': ['./pkg/dbx'], 'member': ['./pkg/authlimit'], 'rbac': ['./services/system/worker']}
        if not MINI:
            extra['rbac'] += ['./services/system/scheduler/internal/schedule', './pkg/taskx']
        for name, _, _, package in self.cases:
            with self.subTest(name=name), patch('env.environment', return_value={}), \
                    patch.object(sys, 'argv', [name]), patch('subprocess.run') as run:
                runpy.run_path(str(SCRIPTS / f'test-{name}.py'))
                flags = ['go', 'test', '-race', '-count=1', '-tags=integration']
                if name == 'rbac':
                    flags.append('-timeout=20m')
                self.assertEqual(run.call_args.args[0], [*flags, package, *extra[name]])
                self.assertTrue(run.call_args.kwargs['check'])
