"""Run Compose against this checkout only, including stop, maintenance and recovery."""
from contextlib import contextmanager
import fcntl
import hashlib
import ipaddress
import json
import os
from pathlib import Path
import re
import subprocess
import sys
import tempfile

from env import environment, prepare_logs
from project import ENV_FILE, MINI, ROOT, compose_name, entries, project_name

INFRA = ['mysql', 'redis'] + ([] if MINI else ['rabbitmq'])
REQUIRED_CREDENTIALS = ['MYSQL_ROOT_PASSWORD', 'MYSQL_PASSWORD', 'MEMBER_MYSQL_PASSWORD',
                        'ADMIN_TOKEN_PRIVATE_KEY', 'MEMBER_TOKEN_PRIVATE_KEY', 'ADMIN_REFRESH_KEY',
                        'MEMBER_REFRESH_KEY', 'ADMIN_RPC_SECRET', 'MEMBER_ADMIN_RPC_SECRET',
                        'MEMBER_APP_RPC_SECRET', 'MEMBER_SYSTEM_RPC_SECRET'] + ([] if MINI else ['RABBITMQ_PASSWORD'])
INFRA_VOLUMES = {name + '-data' for name in INFRA}
DATA_VOLUMES = INFRA_VOLUMES | {'files-data'}
IDENTITY_KEYS = ['PROJECT_NAME', 'APP_NAMESPACE', 'MYSQL_DATABASE', 'MYSQL_USER', 'MYSQL_PASSWORD',
                 'MYSQL_ROOT_PASSWORD', 'MEMBER_MYSQL_DATABASE', 'MEMBER_MYSQL_USER', 'MEMBER_MYSQL_PASSWORD',
                 'QUEUE_NAME', 'STORAGE_DRIVER', 'ADMIN_TOKEN_PRIVATE_KEY', 'MEMBER_TOKEN_PRIVATE_KEY',
                 'ADMIN_TOKEN_PUBLIC_KEY', 'MEMBER_TOKEN_PUBLIC_KEY', 'ADMIN_REFRESH_KEY', 'MEMBER_REFRESH_KEY']
IDENTITY_KEYS += ['QUEUE_DB'] if MINI else ['RABBITMQ_USER', 'RABBITMQ_PASSWORD', 'RABBITMQ_VHOST']
GUIDE = 'See docs/framework/deployment.md for the upgrade and recovery procedure.'
OWNER = 'io.goseed.checkout'
RESOURCES = {
    'network': {'default', 'ingress', 'web'},
    'volume': {name + '-data' for name in [*INFRA, 'files', 'alloy', 'grafana', 'loki', 'tempo']},
}


def command(settings):
    return ['docker', 'compose', '--env-file', ENV_FILE, '-p', compose_name(settings['PROJECT_NAME']),
            '-f', 'deploy/compose/compose.yaml']


def checkout(root):
    return hashlib.sha256(os.fsencode(root.resolve())).hexdigest()[:24]


def data_identity(settings):
    """Bind each data generation to its own accounts, keys, databases and queue."""
    if any(not settings.get(key) for key in IDENTITY_KEYS):
        raise SystemExit(f'Incomplete deployment identity. Restore {ENV_FILE} before starting.')
    values = {k: settings[k] for k in IDENTITY_KEYS}
    return hashlib.sha256(json.dumps(values, sort_keys=True).encode()).hexdigest()


def checked_identity(settings, record, confirm_data_change=None):
    identity = data_identity(settings)
    if record and record.get('dataIdentity', identity) != identity and confirm_data_change != record['project']:
        raise SystemExit(f'Deployment identity changed. Restore the matching {ENV_FILE}. '
                         'For a planned change see docs/framework/release.md.')
    return identity


def data_dir(root=ROOT):
    data = root / '.data'
    directory = data / 'mini' if MINI else data
    if data.is_symlink() or directory.is_symlink():
        raise SystemExit('Refusing symlinked deployment directory.')
    return directory


def infrastructure_images():
    """Read the pinned infrastructure tags without rendering any secrets or requiring Docker."""
    text = (ROOT / 'deploy/compose/compose.yaml').read_text()
    images = {}
    for service in INFRA:
        match = re.search(r'^  ' + service + r':\n(?:    .*\n)*?    image: ([a-zA-Z0-9:/@._-]+)$', text, re.M)
        if not match:
            raise SystemExit(f'Expected a pinned image for {service} in compose.yaml.')
        images[service] = match[1]
    return images


def validate_record(record, project, root):
    volumes = record['volumes']
    if (record['version'] != 1 or record['project'] != project or record['checkout'] != checkout(root)
            or ('generation' in record and not re.fullmatch(r'r[0-9a-f]{16}', record['generation']))
            or ('dataIdentity' in record and not re.fullmatch('[a-f0-9]{64}', record['dataIdentity']))
            or not isinstance(volumes, dict)
            or set(volumes) != {'ready': DATA_VOLUMES, 'infra': INFRA_VOLUMES, 'creating': set()}[record['stage']]
            or ('generation' in record and record['stage'] != 'ready')
            or not all(isinstance(value, str) and value for value in volumes.values())
            or (record['stage'] == 'ready' and
                (not isinstance(record['mysql'], list) or len(record['mysql']) != 3 or
                 not all(isinstance(field, str) and field for field in record['mysql'])))):
        raise ValueError


def deployment(project, root=ROOT):
    path = data_dir(root) / 'deployment.json'
    if path.is_symlink():
        raise SystemExit('Refusing symlinked deployment record.')
    if not path.exists():
        return None
    try:
        record = json.loads(path.read_text())
        validate_record(record, project, root)
        if 'previous' in record:
            previous = record['previous']
            validate_record(previous, project, root)
            if ('previous' in previous or previous['stage'] != 'ready' or 'dataIdentity' not in previous
                    or previous.get('generation') == record['generation']):
                raise ValueError
    except (KeyError, ValueError, TypeError, OSError):
        raise SystemExit(f'Invalid or mismatched deployment record for {project}. ' + GUIDE)
    return record


def volume_name(project, key, record=None):
    generation = (record or {}).get('generation')
    return project + '_' + (generation + '_' if generation else '') + key


def volume_identity(project, keys, record=None):
    names = [volume_name(project, key, record) for key in sorted(keys)]
    rows = output('volume', 'inspect', '--format', '{{.Name}}|{{.CreatedAt}}', *names)
    identities = dict(row.split('|', 1) for row in rows)
    if set(identities) != set(names) or not all(identities.values()):
        raise SystemExit(f'Cannot identify existing volumes for {project}. ' + GUIDE)
    return {key: identities[volume_name(project, key, record)] for key in sorted(keys)}


def established(project, root=ROOT, record=None):
    """A missing web directory cannot turn existing business volumes into a fresh install."""
    if record and record['stage'] == 'ready':
        return True
    if (data_dir(root) / 'installing').exists():
        return False  # database_plan verifies the interrupted installation token
    if legacy_web(root):
        return True
    if record and record['stage'] == 'creating':
        return False
    return volume_name(project, 'files-data') in output(
        'volume', 'ls', '-q', '--filter', 'label=com.docker.compose.project=' + project)


def remember(project, root=ROOT, *, mysql=None, images=None, settings=None, confirm_data_change=None):
    """Pin an infrastructure-only start separately from a verified full deployment."""
    old = deployment(project, root)
    if mysql is None and ((old and old['stage'] != 'creating') or established(project, root, old)):
        return
    volumes = volume_identity(project, DATA_VOLUMES if mysql else INFRA_VOLUMES, old)
    if old and (not old['volumes'].items() <= volumes.items() or
                (old['stage'] == 'ready' and mysql != old['mysql'])):
        raise SystemExit('Deployment identity changed during startup. ' + GUIDE)
    record = dict(old or {}, version=1, project=project, checkout=checkout(root), volumes=volumes,
                  stage='ready' if mysql else 'infra', mysql=mysql)
    record['images'] = images or infrastructure_images()
    if mysql:
        if settings is None:
            settings = entries((root / ENV_FILE).read_text())
        record['dataIdentity'] = checked_identity(settings, old, confirm_data_change)
    if old and old.get('images', record['images']) != record['images']:
        raise SystemExit('Infrastructure versions changed during startup. ' + GUIDE)
    if old == record:
        return
    save_record(record, root)


def save_record(record, root=ROOT):
    path = data_dir(root) / 'deployment.json'
    path.parent.mkdir(parents=True, exist_ok=True)
    with tempfile.NamedTemporaryFile(mode='w', dir=path.parent, delete=False) as file:
        temp = Path(file.name)
        try:
            json.dump(record, file, sort_keys=True)
            file.write('\n')
            file.flush()
            os.fsync(file.fileno())
            temp.replace(path)
        finally:
            temp.unlink(missing_ok=True)


def legacy_web(root):
    web = data_dir(root) / 'admin-web'
    if web.is_symlink():
        raise SystemExit('Refusing symlinked admin-web directory.')
    return (web / 'live').is_symlink() or (web / 'live').exists()


def has_recovery_volumes(project, names):
    return any(re.fullmatch(project + r'_r[0-9a-f]{16}_.+-data', name) for name in names)


def check_volumes(project, root, volumes, configured, *, confirm_data_change=None):
    record = deployment(project, root)
    if record and 'images' in record and record['images'] != infrastructure_images():
        raise SystemExit('Infrastructure versions changed. Back up using the original checkout first. ' + GUIDE)
    marker = data_dir(root) / 'installing'
    if marker.is_symlink():
        raise SystemExit('Refusing symlinked install state.')
    installing = marker.exists()
    # Old checkouts have a live web release but no deployment.json. A new
    # install may create its web release before Compose creates files-data.
    complete = (record and record['stage'] == 'ready') or (legacy_web(root) and not installing)
    if record and record['stage'] == 'creating' and not complete and not installing:
        if not volumes <= {project + '_' + key for key in INFRA_VOLUMES}:
            raise SystemExit('Unexpected volumes during first infrastructure startup. ' + GUIDE)
        return
    if not volumes and not (record or complete or installing):
        return
    if not record and has_recovery_volumes(project, volumes):
        raise SystemExit('Restored volumes detected without a deployment record. ' + GUIDE)
    required = set(INFRA_VOLUMES)
    if complete or (not record and not installing and configured.get('STORAGE_DRIVER', 'local') == 'local'):
        required.add('files-data')
    missing = sorted(volume_name(project, key, record) for key in required if volume_name(project, key, record) not in volumes)
    if missing:
        raise SystemExit('Missing data volumes: ' + ', '.join(missing) + '. Restore the original volumes. ' + GUIDE)
    if record:
        if record['stage'] == 'ready' and record['mysql'][1:] != [
                configured.get(key) for key in ('MYSQL_DATABASE', 'MEMBER_MYSQL_DATABASE')]:
            raise SystemExit('Database names changed. Restore the original configuration. ' + GUIDE)
        actual = volume_identity(project, record['volumes'], record)
        changed = [key for key, value in record['volumes'].items() if actual[key] != value]
        if changed:
            raise SystemExit('Replaced data volumes: ' + ', '.join(changed) + '. ' + GUIDE)
        if record['stage'] == 'ready' and 'dataIdentity' in record:
            checked_identity(configured, record, confirm_data_change)


def docker_env(settings, **extra):
    # CLI environment outranks --env-file. Keep project selectors, credentials
    # and ports local even when make was invoked from another deployment shell.
    keys = entries((ROOT / '.env.example').read_text())
    result = {k: v for k, v in os.environ.items() if k not in keys and not k.startswith('COMPOSE_')}
    result.pop('CONFIRM_DATA_CHANGE', None)
    for k in ('TZ', 'COMPOSE_OTEL_ENDPOINT', 'WORKER_REPLICAS', 'SCHEDULER_REPLICAS'):
        if k in os.environ:
            result[k] = os.environ[k]
    result.update(PROJECT_NAME=settings['PROJECT_NAME'], CHECKOUT_ID=checkout(ROOT), COMPOSE_PROFILES='')
    result.update(extra)
    return result


def output(*args):
    return subprocess.check_output(['docker', *args], cwd=ROOT, text=True).splitlines()


def local_project(root=ROOT):
    path = root / ENV_FILE
    if path.is_symlink():
        raise SystemExit(f'Refusing symlinked {ENV_FILE}.')
    data = entries(path.read_text()) if path.is_file() else {}
    return compose_name(project_name(root, data, os.getenv('PROJECT_NAME', '')))


@contextmanager
def project_lock(project):
    # Two different checkouts must not race the first build/volume creation.
    path = Path(tempfile.gettempdir()) / f'compose-{os.getuid()}-{project}.lock'
    fd = os.open(path, os.O_CREAT | os.O_RDWR | os.O_NOFOLLOW, 0o600)
    try:
        try:
            fcntl.flock(fd, fcntl.LOCK_EX | fcntl.LOCK_NB)
        except BlockingIOError:
            raise SystemExit(f'Another deployment is operating on {project}.')
        yield
    finally:
        os.close(fd)


def check_owner(project, root=ROOT, *, starting=False, creating=False, restoring=False, maintenance=False,
                confirm_data_change=None, verify_data=False):
    # Status validates persisted data but remains available during an upgrade.
    verify_data = starting or verify_data
    label = 'label=com.docker.compose.project=' + project
    expected = checkout(root)
    prefix = project + '_'
    other = f'{project} belongs to another checkout. Use its original directory or a new PROJECT_NAME.'
    volumes = set()
    unmarked = {}
    labels = '{{.Name}}|{{.Label "com.docker.compose.project"}}|{{.Label "' + OWNER + '"}}'
    for kind in ('volume', 'network'):
        for row in output(kind, 'ls', '--format', labels):
            name, group, owner = row.split('|')
            if group != project:
                # Local web releases and file logs belong to one deployment.
                if owner == expected and group:
                    raise SystemExit(f'This checkout already owns {group}. Restore {ENV_FILE} or use a new directory.')
                if name.startswith(prefix) and name[len(prefix):] in RESOURCES[kind]:
                    raise SystemExit(f'Unmanaged {kind} {name} already exists. ' + GUIDE)
                continue
            # Existing default volumes predate the extra label. Never relabel,
            # recreate or delete them just to adopt the new project convention.
            if owner and owner != expected:
                raise SystemExit(other)
            if not owner and name.startswith(prefix) and name[len(prefix):] in RESOURCES[kind]:
                unmarked.setdefault(kind, set()).add(name[len(prefix):])
            if kind == 'volume':
                volumes.add(name)
    containers = output('ps', '-aq', '--filter', label)
    if containers:
        fmt = ('{{index .Config.Labels "com.docker.compose.service"}}|{{.State.Status}}|'
               '{{index .Config.Labels "com.docker.compose.project.working_dir"}}')
        records = output('inspect', '--format', fmt, *containers)
        if len(records) != len(containers):
            raise SystemExit(other)
        for row in records:
            service, _, remaining = row.partition('|')
            status, _, path = remaining.partition('|')
            if not path or Path(path).resolve() != root.resolve() / 'deploy/compose':
                raise SystemExit(other)
            # Compose omits older service names from the new model, including
            # when only the new worker and scheduler are being rolled out.
            if starting and service in ('system-worker', 'system-scheduler') and status not in ('exited', 'dead'):
                raise SystemExit('Previous task processes still active. Stop them with the previous Compose file before upgrading. ' + GUIDE)
    if not (volumes or containers):
        if maintenance:
            raise SystemExit('No existing infrastructure. Run make up or make infra-up first.')
        if verify_data:
            check_volumes(project, root, volumes, {})
            if creating and not deployment(project, root):
                save_record(dict(version=1, project=project, checkout=expected, stage='creating', volumes={},
                                 images=infrastructure_images()), root)
        return unmarked
    path = root / ENV_FILE
    if not path.is_file() and not restoring:
        raise SystemExit(f'{project} already exists. Restore its original {ENV_FILE} before starting.')
    if verify_data:
        configured = entries(path.read_text())
        if any(not configured.get(key) for key in REQUIRED_CREDENTIALS):
            raise SystemExit(f'Existing deployment has incomplete credentials. Restore {ENV_FILE}.')
        if not volumes and (deployment(project, root) or {}).get('stage') != 'creating':
            raise SystemExit(f'Missing all data volumes for {project}. ' + GUIDE)
        check_volumes(project, root, volumes, configured, confirm_data_change=confirm_data_change)
    return unmarked


def existing_resources(unmarked, root=ROOT, record=None):
    # Compose includes labels in resource hashes. Adding a label on upgrade
    # can disconnect a live network or prompt to destroy a populated volume.
    restored = bool(record and record.get('generation'))
    if restored:
        unmarked = dict(unmarked, volume=unmarked.get('volume', set()) | DATA_VOLUMES)
    lines = []
    for kind, names in unmarked.items():
        lines.append(f'{kind}s:\n')
        for name in sorted(names):
            lines.append(f'  {name}:\n    labels: !reset {{}}\n')
            if restored and kind == 'volume' and name in DATA_VOLUMES:
                lines.append(f'    external: true\n    name: {volume_name(record["project"], name, record)}\n')
    if not lines:
        return []
    directory = data_dir(root)
    directory.mkdir(parents=True, exist_ok=True)
    path = directory / 'compose-existing.yaml'
    # Only resource names from RESOURCES enter this override. Keep IPAM,
    # network isolation and labels for all newly created resources intact.
    with tempfile.NamedTemporaryFile(mode='w', dir=directory, delete=False) as file:
        file.writelines(lines)
    Path(file.name).replace(path)
    return ['-f', str(path)]


def check_network(settings):
    project = compose_name(settings['PROJECT_NAME'])
    requested = ipaddress.ip_network(settings['INGRESS_PREFIX'] + '.0/28')
    ids = output('network', 'ls', '-q')
    if not ids:
        return
    fmt = '{{.Name}} {{range .IPAM.Config}}{{.Subnet}} {{end}}'
    for line in output('network', 'inspect', '--format', fmt, *ids):
        name, *ranges = line.split()
        if name == project + '_ingress' and str(requested) in ranges:
            continue
        if name == project + '_ingress' or any(requested.overlaps(ipaddress.ip_network(c)) for c in ranges):
            raise SystemExit(f'{requested} conflicts with network {name}. Check INGRESS_PREFIX in {ENV_FILE}.')


def checked(settings, *, starting=False, maintenance=False, confirm_data_change=None):
    project = compose_name(settings['PROJECT_NAME'])
    if maintenance:
        unmarked = check_owner(project, starting=True, maintenance=True)
    elif starting:
        unmarked = check_owner(project, starting=True, confirm_data_change=confirm_data_change)
    else:
        unmarked = check_owner(project, starting=False)
    if starting:
        check_network(settings)
    return command(settings) + existing_resources(unmarked, record=deployment(project))


def compose_verb(args):
    # Select the profile, never another project or compose file. Allow logs -f.
    usage = 'Use the local project and compose file. Example: python3 scripts/compose.py ps'
    i = 0
    while i < len(args):
        if args[i] == '--profile':
            i += 2
        elif args[i].startswith('--profile='):
            i += 1
        else:
            break
    if i >= len(args) or not args[i].isalpha():
        raise SystemExit(usage)
    verb = args[i]
    for arg in args:
        if arg.partition('=')[0] in ('--project-name', '--file', '--env-file', '--project-directory'):
            raise SystemExit(usage)
        if arg.startswith(('-p', '-f')) and not (verb == 'logs' and arg == '-f'):
            raise SystemExit(usage)
    return verb


def main(args):
    verb = compose_verb(args)
    settings = environment()
    with project_lock(compose_name(settings['PROJECT_NAME'])):
        base = checked(settings, starting=verb in ('up', 'create', 'start', 'restart', 'run'))
        # Direct releases bypass make init. Prepare bind sources before Docker
        # can create root-owned directories for the nonroot task processes.
        if verb in ('up', 'create', 'run'):
            group = settings.get('LOG_GID') or '65532'
            if not group.isascii() or not group.isdigit():
                raise SystemExit('LOG_GID must be a non-root group.')
            prepare_logs(ROOT, int(group))
        infra = verb == 'up' and set(INFRA) <= set(args)
        if infra:
            check_owner(compose_name(settings['PROJECT_NAME']), starting=True, creating=True)
        subprocess.run([*base, *args], cwd=ROOT, env=docker_env(settings), check=True)
        if infra:
            remember(compose_name(settings['PROJECT_NAME']))


if __name__ == '__main__':
    try:
        main(sys.argv[1:])
    except subprocess.CalledProcessError as err:
        raise SystemExit(err.returncode)
