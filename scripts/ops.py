"""Read-only deployment checks and explicit registration of legacy development volumes."""
import json
import os
import subprocess
import sys

import compose
from env import admin_web_path, app_namespace, environment, validate_local
from project import ROOT, ENV_FILE, MINI, compose_name, entries, local_defaults
import up
import web


def version():
    package = json.loads((ROOT / 'web/admin/package.json').read_text())
    print(f'Admin {package["version"]} ({"Mini" if MINI else "Full"})  source {web.revision()}')
    for domain in ('system', 'member'):
        print(f'{domain} migration target: {up.migrations(domain)[-1]}')


def preview(root=ROOT):
    """Resolve first-install defaults without creating credentials, dotenv or host directories."""
    template = entries((root / '.env.example').read_text())
    path = root / ENV_FILE
    saved = entries(path.read_text()) if path.exists() else {}
    defaults, inherited = local_defaults(root, template, saved)
    values = {**defaults, **{k: v for k, v in saved.items() if v and k not in inherited and k in template}}
    app_namespace(values['APP_NAMESPACE'])
    values['ADMIN_WEB_PATH'] = admin_web_path(values['ADMIN_WEB_PATH'])
    values['GRAFANA_ENABLED'] = os.getenv('GRAFANA_ENABLED', values['GRAFANA_ENABLED'])
    # Compose only renders a model and lists containers. No secret is generated
    # for unset fields and no environment is printed or sent to a container.
    fields = {k: v for k, v in values.items() if v}
    for k in template:
        if k.endswith(('_PASSWORD', '_SECRET', '_KEY')):
            fields[k] = 'preflight'
    command = compose.command(values)
    command[command.index('--env-file') + 1] = '.env.example'
    return values, command, compose.docker_env(values, **fields)


def describe_db(settings, record, *, strict):
    if record and record['stage'] == 'ready' and up.database_identity(settings) != record['mysql']:
        raise SystemExit('MySQL identity or database names changed. ' + compose.GUIDE)
    actual = up.database_status(settings)
    expected = [up.migrations(domain) for domain in ('system', 'member')]
    for domain, found, required in zip(('system', 'member'), actual, expected):
        print(f'{domain} migrations: {found[-1] if found else "empty"} / {required[-1]}'
              + ('' if found == required else ' (mismatch)'))
    if strict:
        established = compose.established(compose_name(settings['PROJECT_NAME']), ROOT, record)
        if up.database_plan(settings, actual, expected, established=established):
            print('First installation will resume during make up.')


def describe_data(record):
    print('Data: ' + (record['stage'] if record else 'unrecorded'))
    if record and record['stage'] == 'ready':
        print('Active generation: ' + record.get('generation', 'original'))
        if previous := record.get('previous'):
            print('Previous generation recorded: ' + previous.get('generation', 'original'))


def adopt_infra(project, confirmation, root=ROOT):
    """Only the user can distinguish an old host-only install from missing file data."""
    if not confirmation or confirmation != project:
        raise SystemExit(f'Only for an old host-only environment. Run make adopt-infra CONFIRM={project}.')
    if compose.local_project(root) != project:
        raise SystemExit('The project name changed.')
    compose.check_owner(project, root)
    marker = compose.data_dir(root) / 'installing'
    if compose.deployment(project, root) or compose.legacy_web(root) or marker.exists() or marker.is_symlink():
        raise SystemExit('This deployment already has install or release state. ' + compose.GUIDE)
    path = root / ENV_FILE
    if not path.is_file():
        raise SystemExit(f'Restore the original {ENV_FILE}.')
    saved = entries(path.read_text())
    if saved.get('ENV_MODE') != 'dev' or any(not saved.get(k) for k in compose.REQUIRED_CREDENTIALS):
        raise SystemExit(f'Restore the complete development credentials in {ENV_FILE}.')
    label = 'label=com.docker.compose.project=' + project
    volumes = set(compose.output('volume', 'ls', '-q', '--filter', label))
    if volumes != {compose.volume_name(project, key) for key in compose.INFRA_VOLUMES}:
        raise SystemExit('Expected only the original infrastructure volumes. ' + compose.GUIDE)
    services = compose.output('ps', '-a', '--filter', label, '--format', '{{.Label "com.docker.compose.service"}}')
    if not set(services) <= set(compose.INFRA):
        raise SystemExit('Found application containers. ' + compose.GUIDE)
    compose.remember(project, root)
    print(f'Registered existing infrastructure for {project}. No containers or volumes were changed.')


def inspect(*, strict):
    project = compose.local_project()
    print(f'Project: {project} ({"Mini" if MINI else "Full"}, {ENV_FILE})')
    if strict:
        up.preflight()
    else:
        compose.check_owner(project)
    path = ROOT / ENV_FILE
    ready = path.is_file() and bool(entries(path.read_text()).get('ADMIN_TOKEN_PRIVATE_KEY'))
    if ready:
        settings = environment()
        cmd, env = compose.command(settings), compose.docker_env(settings)
    else:
        settings, cmd, env = preview()
        print('Not initialized. Using first-install defaults.')
    if strict:
        validate_local(settings)
        compose.check_network(settings)
    model, records = up.inspect_stack(settings, cmd, check_ports=strict, env=env)
    record = compose.deployment(project)
    current = web.release('current')
    print('Configured admin: http://127.0.0.1:' + settings['GATEWAY_PORT'] + web.web_base(settings))
    print('Web release: ' + (current.name[8:20] + ' at ' + web.release_base(current) if current else 'none'))
    describe_data(record)
    if current and strict and current.name != 'release-' + web.inspect_dist(current)[0]:
        raise SystemExit('Web release failed integrity check. Inspect the release and follow docs/framework/deployment.md before publishing.')
    running_mysql = False
    for row in sorted(records, key=lambda r: r['Name']):
        print(f"{row['Name']:<44} {row['State']:<12} {row.get('Health') or '-'}")
        running_mysql |= row['Service'] == 'mysql' and row['State'] == 'running'
    if not records:
        print('No containers running.')
    if running_mysql and ready:
        describe_db(settings, record, strict=strict)
    else:
        print('MySQL offline. Schema checks deferred until startup.')
    if not strict:
        compose.check_owner(project, verify_data=True)
    else:
        print('Preflight passed. No changes made.')


if __name__ == '__main__':
    try:
        if sys.argv[1] == 'version':
            version()
            raise SystemExit(0)
        project = compose.local_project()
        with web.deployment_lock(), compose.project_lock(project):
            if sys.argv[1] == 'adopt-infra':
                adopt_infra(project, os.getenv('CONFIRM'))
            else:
                inspect(strict=sys.argv[1] == 'preflight')
    except subprocess.CalledProcessError as err:
        raise SystemExit(f'Deployment check failed (exit {err.returncode}). Check Docker and {ENV_FILE}.')
    except (OSError, ValueError) as err:
        raise SystemExit(f'Deployment check failed: {err}.')
