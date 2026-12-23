"""Require a successful named HTTP test without printing sensitive Go output."""
import json
import subprocess

from project import ROOT


def run_http(args, package, test, env):
    result = subprocess.run([*args, '-json', '-run', f'^{test}$', package], cwd=ROOT, env=env,
                            capture_output=True, text=True, errors='replace')
    # A skipped test and an empty -run match both return exit code zero.
    if result.returncode:
        raise SystemExit(f'--- FAIL: {test} (go test exit {result.returncode})')
    outcomes = []
    for line in result.stdout.split('\n'):
        if not line:
            continue
        try:
            event = json.loads(line)
        except json.JSONDecodeError:
            raise SystemExit(f'--- FAIL: {test} (invalid go test output)') from None
        if isinstance(event, dict) and event.get('Test') == test and event.get('Action') in ('pass', 'skip', 'fail'):
            outcomes.append(event['Action'])
    if outcomes != ['pass']:
        reason = 'skipped' if outcomes == ['skip'] else 'expected one passing test'
        raise SystemExit(f'--- FAIL: {test} ({reason})')
    print(f'PASS {test}')
