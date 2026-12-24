"""Runtime policies are set in SQL, never forwarded to services or commands."""
from pathlib import Path
import runpy
import sys
import unittest
from unittest.mock import patch

ROOT = Path(__file__).resolve().parents[2]
sys.path.insert(0, str(ROOT / 'scripts'))
import env
import up


class RuntimeSettingsTests(unittest.TestCase):
    legacy = {'MEMBER_REGISTER_RATE': '7', 'MEMBER_LOGIN_RATE': '63', 'AUDIT_RETENTION_DAYS': '90'}

    def test_migration_discovery_and_service_isolation(self):
        self.assertIn(13, up.migrations('system'))
        self.assertIn(18, up.migrations('system'))
        self.assertIn(19, up.migrations('system'))
        for file in ('.env.example', 'deploy/compose/compose.yaml'):
            text = (ROOT / file).read_text()
            for key in self.legacy:
                self.assertNotIn(key, text)
        for service in ('admin-api', 'app-api', 'system-rpc', 'worker', 'member-rpc', 'scheduler'):
            self.assertFalse(self.legacy.keys() & env.service_environment(self.legacy, service).keys())

    def test_commands_do_not_import_legacy_values(self):
        for compose in (False, True):
            for command in ('migrate', 'bootstrap', 'disable'):
                args = ['system.py', *(['--compose'] if compose else []), command]
                with self.subTest(args=args), patch.object(sys, 'argv', args), \
                     patch.object(env, 'environment', return_value=dict(self.legacy, PROJECT_NAME='shop', ADMIN_BOOTSTRAP_PASSWORD='fixture')), \
                     patch('compose.check_owner', return_value={}), patch('compose.deployment', return_value=None), patch('subprocess.run') as run:
                    runpy.run_path(str(ROOT / 'scripts/system.py'))
                    call = run.call_args
                    forwarded = call.args[0] if compose else call.kwargs['env']
                    for key in self.legacy:
                        self.assertNotIn(key, forwarded)
                    self.assertEqual('ADMIN_BOOTSTRAP_PASSWORD' in call.args[0], compose and command == 'bootstrap')
