"""Runtime policies are imported once, never injected into serving processes."""
from pathlib import Path
import os
import runpy
import sys
import tempfile
import unittest
from unittest.mock import patch

ROOT = Path(__file__).resolve().parents[2]
sys.path.insert(0, str(ROOT / 'scripts'))
import env
import up


class RuntimeSettingsTests(unittest.TestCase):
    legacy = {'MEMBER_REGISTER_RATE': '7', 'MEMBER_LOGIN_RATE': '63', 'AUDIT_RETENTION_DAYS': '90'}

    def test_legacy_import_uses_only_the_deployment_file(self):
        with tempfile.TemporaryDirectory() as folder, patch.dict(os.environ, self.legacy):
            root = Path(folder)
            (root / '.env.example').write_text((ROOT / '.env.example').read_text())
            (root / env.ENV_FILE).write_text('MEMBER_LOGIN_RATE=25\n')
            settings = env.environment(root)
            self.assertEqual({k: settings[k] for k in self.legacy if k in settings}, {'MEMBER_LOGIN_RATE': '25'})

    def test_migration_discovery_and_service_isolation(self):
        self.assertIn(13, up.migrations('system'))
        for file in ('.env.example', 'deploy/compose/compose.yaml'):
            text = (ROOT / file).read_text()
            for key in self.legacy:
                self.assertNotIn(key, text)
        for service in ('admin-api', 'app-api', 'system-rpc', 'system-worker', 'member-rpc', 'system-scheduler'):
            self.assertFalse(self.legacy.keys() & env.service_environment(self.legacy, service).keys())

    def test_only_migrate_imports_legacy_values(self):
        for compose in (False, True):
            for command in ('migrate', 'bootstrap', 'sync-resources'):
                args = ['system.py', *(['--compose'] if compose else []), command]
                with self.subTest(args=args), patch.object(sys, 'argv', args), \
                     patch.object(env, 'environment', return_value=dict(self.legacy)), \
                     patch('subprocess.run') as run:
                    runpy.run_path(str(ROOT / 'scripts/system.py'))
                    call = run.call_args
                    forwarded = call.args[0] if compose else call.kwargs['env']
                    for key in self.legacy:
                        self.assertEqual(key in forwarded, command == 'migrate')
                    self.assertEqual('ADMIN_BOOTSTRAP_PASSWORD' in call.args[0], compose and command == 'bootstrap')
