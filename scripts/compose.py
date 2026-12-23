"""Run Compose against this checkout only, including stop, maintenance and recovery."""
from contextlib import contextmanager
import fcntl
import hashlib
import ipaddress
import os
from pathlib import Path
import subprocess
import sys
import tempfile

from env import environment
from project import ENV_FILE, MINI, ROOT, compose_name, entries, project_name

INFRA = ['mysql', 'redis'] + ([] if MINI else ['rabbitmq'])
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


def docker_env(settings, **extra):
    # CLI environment outranks --env-file. Keep project selectors, credentials
    # and ports local even when make was invoked from another deployment shell.
    keys = entries((ROOT / '.env.example').read_text())
    result = {k: v for k, v in os.environ.items() if k not in keys and not k.startswith('COMPOSE_')}
    for k in ('TZ', 'COMPOSE_OTEL_ENDPOINT', 'SYSTEM_WORKER_REPLICAS', 'SYSTEM_SCHEDULER_REPLICAS'):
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


def check_owner(project, root=ROOT, *, starting=False):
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
        fmt = '{{index .Config.Labels "com.docker.compose.project.working_dir"}}'
        paths = output('inspect', '--format', fmt, *containers)
        if len(paths) != len(containers) or any(Path(p).resolve() != root.resolve() / 'deploy/compose' for p in paths):
            raise SystemExit(other)
    if not (volumes or containers):
        return unmarked
    path = root / ENV_FILE
    if not path.is_file():
        raise SystemExit(f'{project} already exists. Restore its original {ENV_FILE} before starting.')
    if starting:
        configured = entries(path.read_text())
        required = ['MYSQL_ROOT_PASSWORD', 'MYSQL_PASSWORD', 'MEMBER_MYSQL_PASSWORD',
                    'ADMIN_TOKEN_PRIVATE_KEY', 'MEMBER_TOKEN_PRIVATE_KEY', 'ADMIN_REFRESH_KEY',
                    'MEMBER_REFRESH_KEY', 'ADMIN_RPC_SECRET', 'MEMBER_ADMIN_RPC_SECRET',
                    'MEMBER_APP_RPC_SECRET', 'MEMBER_SYSTEM_RPC_SECRET']
        if not MINI:
            required.append('RABBITMQ_PASSWORD')
        if any(not configured.get(key) for key in required):
            raise SystemExit(f'Existing deployment has incomplete credentials. Restore {ENV_FILE}.')
        if prefix + 'mysql-data' not in volumes:
            raise SystemExit('Missing MySQL volume for existing deployment. ' + GUIDE)
    return unmarked


def existing_resources(unmarked, root=ROOT):
    # Compose includes labels in resource hashes. Adding a label on upgrade
    # can disconnect a live network or prompt to destroy a populated volume.
    lines = []
    for kind, names in unmarked.items():
        lines.append(f'{kind}s:\n')
        for name in sorted(names):
            lines.append(f'  {name}:\n    labels: !reset {{}}\n')
    if not lines:
        return []
    data = root / '.data'
    directory = data / 'mini' if MINI else data
    if data.is_symlink() or directory.is_symlink():
        raise SystemExit('Refusing symlinked deployment directory.')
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


def checked(settings, *, starting=False):
    project = compose_name(settings['PROJECT_NAME'])
    unmarked = check_owner(project, starting=starting)
    if starting:
        check_network(settings)
    return command(settings) + existing_resources(unmarked)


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
        base = checked(settings, starting=verb in ('up', 'create', 'start', 'restart'))
        subprocess.run([*base, *args], cwd=ROOT, env=docker_env(settings), check=True)


if __name__ == '__main__':
    try:
        main(sys.argv[1:])
    except subprocess.CalledProcessError as err:
        raise SystemExit(err.returncode)
