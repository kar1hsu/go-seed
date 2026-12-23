"""Cold, same-project backups of all local business volumes. Never clear an existing volume."""
from datetime import datetime, timezone
import hashlib
import json
import os
from pathlib import Path, PurePosixPath
import re
import secrets
import subprocess
import sys
import tarfile
import tempfile

import compose
from compose import infrastructure_images as images
from env import admin_web_path, app_namespace, validate_local
from project import ENV_FILE, MINI, ROOT, compose_name, entries, project_name, validate_prefix
import web

EDITION = 'mini' if MINI else 'full'
VOLUMES = sorted(compose.DATA_VOLUMES)
FILES = ['settings.env', *(key + '.tar.gz' for key in VOLUMES)]


def digest(file):
    sha = hashlib.sha256()
    with file.open('rb') as source:
        for block in iter(lambda: source.read(1024 * 1024), b''):
            sha.update(block)
    return sha.hexdigest()


def verify_archive(path, key, settings):
    # Inspect, never extract, on the host. Only plain files/directories belong
    # in the four data roots. Reject devices, links and escaping paths.
    names = {}
    redis = []
    uuid = None
    with tarfile.open(path, 'r:gz') as archive:
        for entry in archive:
            name = PurePosixPath(entry.name)
            if (name.is_absolute() or '..' in name.parts or not (entry.isfile() or entry.isdir())
                    or entry.mode & 0o6000 or name in names):
                raise SystemExit(f'Unsafe entry in {path.name}.')
            names[name] = entry.size if entry.isfile() else None
            if key == 'redis-data' and str(name) == 'appendonlydir/appendonly.aof.manifest' and entry.isfile():
                for line in archive.extractfile(entry):
                    row = re.fullmatch(rb'file ([^/\s]+) seq [0-9]+ type ([bih])'
                                       rb'(?: (?:startoffset|endoffset) -?[0-9]+)*', line.strip())
                    if not row:
                        raise SystemExit('Invalid Redis manifest.')
                    if row[2] != b'h':
                        redis.append((name.parent / row[1].decode(), row[2]))
            if key == 'mysql-data' and str(name) == 'auto.cnf' and entry.isfile():
                match = re.search(rb'^server-uuid=([0-9a-f-]{36})\s*$', archive.extractfile(entry).read(4096), re.M)
                if match:
                    uuid = match[1].decode()
    if not names:
        raise SystemExit(f'Empty archive: {path.name}.')
    if key == 'mysql-data':
        expected = [settings['MYSQL_DATABASE'], settings['MEMBER_MYSQL_DATABASE']]
        files = ['ibdata1', 'mysql.ibd', *(db + '/goose_db_version.ibd' for db in expected)]
        if not uuid or not all(names.get(PurePosixPath(file)) for file in files):
            raise SystemExit('Missing MySQL identity or application schemas.')
        return [uuid, *expected]
    if key == 'redis-data':
        if not redis or any(names.get(file) is None or (kind == b'b' and not names[file]) for file, kind in redis):
            raise SystemExit('Incomplete Redis append-only data.')
    if key == 'rabbitmq-data':
        node = PurePosixPath('mnesia', 'rabbit@' + settings['PROJECT_NAME'] + '-rabbitmq')
        if not names.get(PurePosixPath('.erlang.cookie')) or not any(node in file.parents and size for file, size in names.items()):
            raise SystemExit('RabbitMQ state is missing.')


def check_settings(text, project):
    saved = entries(text)
    settings = {**entries((ROOT / '.env.example').read_text()), **saved,
                'PROJECT_NAME': project_name(ROOT, saved)}
    if (settings.get('ENV_MODE') != 'dev' or settings.get('STORAGE_DRIVER') != 'local'
            or compose_name(settings['PROJECT_NAME']) != project):
        raise SystemExit('Only matching dev projects using local Compose file storage can be restored.')
    # Recovery writes the archived file verbatim. Defaults cannot stand in for
    # a missing schema, account or queue in that file.
    if any(not saved.get(k) for k in compose.IDENTITY_KEYS + compose.REQUIRED_CREDENTIALS):
        raise SystemExit('Backup settings are missing required credentials or identities.')
    # The source host's log group need not exist on an offline verifier.
    validate_local(settings, archive=True)
    validate_prefix(settings['INGRESS_PREFIX'])
    app_namespace(settings['APP_NAMESPACE'])
    admin_web_path(settings['ADMIN_WEB_PATH'])
    return settings


def verify(directory, project=None):
    if directory.is_symlink() or not directory.is_dir():
        raise SystemExit('BACKUP must be a real backup directory.')
    for path in [directory, *(directory / name for name in ['manifest.json', *FILES])]:
        if path.is_symlink() or (path != directory and not path.is_file()):
            raise SystemExit(f'Missing or symlinked backup file: {path.name}.')
        if path.stat().st_mode & 0o077:
            raise SystemExit(f'Backup must be private. Restrict permissions on {path.name}.')
    manifest = json.loads((directory / 'manifest.json').read_text())
    if (not isinstance(manifest, dict) or manifest.get('version') != 1 or manifest.get('edition') != EDITION
            or manifest.get('images') != images() or not isinstance(manifest.get('project'), str)
            or project is not None and project != manifest['project']
            or not isinstance(manifest.get('sha256'), dict) or set(manifest['sha256']) != set(FILES)):
        raise SystemExit('Incompatible backup. Check the project, edition, infrastructure versions and file list.')
    for name in FILES:
        if digest(directory / name) != manifest['sha256'][name]:
            raise SystemExit(f'Backup checksum failed: {name}.')
    text = (directory / 'settings.env').read_text()
    settings = check_settings(text, manifest['project'])
    mysql = None
    for key in VOLUMES:
        found = verify_archive(directory / (key + '.tar.gz'), key, settings)
        if key == 'mysql-data':
            mysql = found
    if mysql != manifest.get('mysql'):
        raise SystemExit('Backup MySQL identity mismatch.')
    return manifest, settings


def offline(project):
    # Include stopped containers, orphaned service replicas and external
    # consumers. Never stop them implicitly or try to snapshot live databases.
    if compose.output('ps', '-aq', '--filter', 'label=com.docker.compose.project=' + project):
        raise SystemExit(f'Stop local writers and run make compose-down for {project} first.')
    for name in compose.output('volume', 'ls', '-q', '--filter', 'label=com.docker.compose.project=' + project):
        if compose.output('ps', '-aq', '--filter', 'volume=' + name):
            raise SystemExit(f'Volume {name} is attached to a container.')


def transfer(name, archive, *, restore=False):
    # GNU tar from the existing MySQL image preserves numeric IDs. Never give
    # the helper the Docker socket, credentials, a host bind mount or network.
    mount = 'type=volume,src=' + name + ',dst=/snapshot,volume-nocopy'
    flags = ['--numeric-owner', '--directory=/snapshot']
    if restore:
        flags += ['-xzpf', '-']
    else:
        mount += ',readonly'
        if name.endswith('_mysql-data'):
            flags += ['--exclude=./mysql.sock', '--exclude=./mysql.sock.lock']
        flags += ['-czpf', '-', '.']
    with archive.open('rb' if restore else 'xb') as file:
        subprocess.run(['docker', 'run', '--rm', '-i', '--network', 'none', '--read-only',
                        '--mount', mount, '--entrypoint', 'tar', images()['mysql'], *flags],
                       stdin=file if restore else subprocess.DEVNULL,
                       stdout=subprocess.DEVNULL if restore else file, check=True)


def backup(project):
    compose.check_owner(project, starting=True)
    offline(project)
    source = ROOT / ENV_FILE
    if not source.is_file() or source.is_symlink():
        raise SystemExit(f'Restore {ENV_FILE} first.')
    text = source.read_text()
    settings = check_settings(text, project)
    record = compose.deployment(project)
    if record and record.get('images', images()) != images():
        raise SystemExit('Infrastructure versions changed. Back up with the original checkout first.')
    if (record and record['stage'] != 'ready') or up_pending():
        raise SystemExit('Finish the first Compose installation before making a backup.')
    if record and 'dataIdentity' in record and record['dataIdentity'] != compose.data_identity(settings):
        raise SystemExit('Deployment identity changed. Restore the matching settings before backing up.')
    identity = compose.volume_identity(project, VOLUMES, record)
    parent = compose.data_dir() / 'backups'
    if parent.is_symlink():
        raise SystemExit('Refusing symlinked backup directory.')
    parent.mkdir(mode=0o700, parents=True, exist_ok=True)
    stamp = datetime.now(timezone.utc).strftime('%Y%m%dT%H%M%SZ')
    target = parent / (stamp + '-' + secrets.token_hex(4))
    with tempfile.TemporaryDirectory(dir=parent, prefix='.pending-') as temporary:
        directory = Path(temporary)
        (directory / 'settings.env').write_text(text)
        for key in VOLUMES:
            print(f'Backing up {key} ...')
            transfer(compose.volume_name(project, key, record), directory / (key + '.tar.gz'))
        offline(project)
        if source.read_text() != text or compose.volume_identity(project, VOLUMES, record) != identity:
            raise SystemExit('Deployment changed while backing up. Retry with all writers stopped.')
        mysql = verify_archive(directory / 'mysql-data.tar.gz', 'mysql-data', settings)
        if record and record['mysql'] != mysql:
            raise SystemExit('MySQL identity changed. Check the original deployment.')
        manifest = dict(version=1, edition=EDITION, project=project, createdUTC=stamp, mysql=mysql, images=images(),
                        sha256={name: digest(directory / name) for name in FILES})
        (directory / 'manifest.json').write_text(json.dumps(manifest, indent=2, sort_keys=True) + '\n')
        verify(directory, project)
        directory.rename(target)
    if not record or 'dataIdentity' not in record:
        compose.remember(project, mysql=mysql, images=images(), settings=settings)
    print('Backup verified. Includes plaintext credentials. Store an encrypted copy off-host.')
    print('BACKUP=' + str(target.relative_to(ROOT)))


def up_pending():
    path = compose.data_dir() / 'installing'
    return path.exists() or path.is_symlink()


def restore(project, directory, confirmation, *, without_rollback=False):
    manifest, saved = verify(directory, project)
    if confirmation != project:
        raise SystemExit(f'This switches active data for {project}. Repeat with CONFIRM={project}.')
    if up_pending():
        raise SystemExit('An installation is incomplete. Resolve the installation marker before recovery.')
    compose.check_owner(project, restoring=True)
    offline(project)
    current = ROOT / ENV_FILE
    if current.is_symlink():
        raise SystemExit(f'Refusing symlinked {ENV_FILE}.')
    before = current.read_bytes() if current.exists() else None
    if before is not None:
        settings = check_settings(before.decode(), project)
        if compose.data_identity(settings) != compose.data_identity(saved):
            raise SystemExit(f'Conflicting {ENV_FILE}. Preserve it separately and restore matching credentials first.')
    previous = compose.deployment(project)
    generation = 'r' + secrets.token_hex(8)
    record = dict(version=1, project=project, stage='ready', checkout=compose.checkout(ROOT),
                  generation=generation, mysql=manifest['mysql'], images=manifest['images'],
                  dataIdentity=compose.data_identity(saved))
    existing = set(compose.output('volume', 'ls', '-q'))
    if previous and previous['stage'] == 'ready' and 'dataIdentity' not in previous:
        raise SystemExit('Run make backup to register the previous deployment identity first.')
    if not previous:
        owned = compose.output('volume', 'ls', '-q', '--filter', 'label=com.docker.compose.project=' + project)
        if compose.has_recovery_volumes(project, owned):
            print('Missing deployment record. Retaining all existing volumes without an automatic rollback point.')
        elif all(compose.volume_name(project, key) in existing for key in VOLUMES):
            if not without_rollback:
                raise SystemExit('Complete legacy data detected. Run make backup to register a recovery point first. '
                                 'If the volumes are damaged, see docs/framework/release.md.')
            print('Retaining unregistered legacy volumes. No automatic rollback point will be created.')
    created = {}
    for key in VOLUMES:
        name = compose.volume_name(project, key, record)
        if name in existing:
            raise SystemExit('Restore destination already exists.')
        print(f'Restoring into new volume {name} ...')
        labels = {'com.docker.compose.project': project, compose.OWNER: record['checkout'],
                  'io.goseed.restore': generation}
        args = [part for k, v in labels.items() for part in ('--label', k + '=' + v)]
        compose.output('volume', 'create', *args, name)
        if compose.output('volume', 'inspect', '--format', '{{index .Labels "io.goseed.restore"}}', name) != [generation]:
            raise SystemExit('Unexpected restore volume identity.')
        created.update(compose.volume_identity(project, [key], record))
        archive = directory / (key + '.tar.gz')
        transfer(name, archive, restore=True)
        if digest(archive) != manifest['sha256'][archive.name]:
            raise SystemExit('Backup changed during recovery.')
    offline(project)
    if (current.read_bytes() if current.exists() else None) != before or previous != compose.deployment(project):
        raise SystemExit('Local deployment changed during recovery.')
    record['volumes'] = compose.volume_identity(project, VOLUMES, record)
    if record['volumes'] != created:
        raise SystemExit('Restore destination changed during recovery.')
    if before is None:
        with tempfile.NamedTemporaryFile(dir=ROOT, prefix='.env.', delete=False) as file:
            temp = Path(file.name)
            file.write((directory / 'settings.env').read_bytes())
        try:
            if digest(temp) != manifest['sha256']['settings.env']:
                raise SystemExit('Backup settings changed during recovery.')
            os.link(temp, current)
        finally:
            temp.unlink()
    if previous and previous['stage'] == 'ready':
        # A single atomic replace selects both the new volume set and its
        # rollback point. Failed repeat restores must preserve the old pair.
        record['previous'] = {k: v for k, v in previous.items() if k != 'previous'}
    compose.save_record(record)
    print(f'Switched {project} to {generation}. Old volumes retained. Run make preflight up to verify.')


def rollback(project, confirmation):
    if confirmation != project:
        raise SystemExit(f'This switches active data for {project}. Repeat with CONFIRM={project}.')
    compose.check_owner(project)
    offline(project)
    record = compose.deployment(project)
    previous = (record or {}).get('previous')
    if not previous:
        raise SystemExit('No previous data generation for this recovery.')
    if previous.get('images', images()) != images():
        raise SystemExit('Restore the original infrastructure versions before rollback.')
    settings = check_settings((ROOT / ENV_FILE).read_text(), project)
    if (previous['mysql'][1:] != [settings['MYSQL_DATABASE'], settings['MEMBER_MYSQL_DATABASE']] or
            compose.data_identity(settings) != previous['dataIdentity']):
        raise SystemExit('Deployment identity changed since recovery. Restore the previous configuration first.')
    if compose.volume_identity(project, VOLUMES, previous) != previous['volumes']:
        raise SystemExit('Original volumes are missing or replaced.')
    compose.save_record(previous)
    print('Previous data volumes selected. Run make preflight up to verify.')


def main(action):
    os.umask(0o077)
    path = os.getenv('BACKUP')
    if action in ('verify-backup', 'restore') and not path:
        raise SystemExit('Specify BACKUP=<directory>.')
    if action == 'verify-backup':
        manifest, _ = verify(Path(path))
        print('Backup verified for ' + manifest['project'] + '.')
        return
    project = compose.local_project()
    with web.deployment_lock(), compose.project_lock(project):
        if action == 'backup':
            backup(project)
        elif action == 'restore':
            restore(project, Path(path), os.getenv('CONFIRM'), without_rollback=os.getenv('WITHOUT_ROLLBACK') == '1')
        elif action == 'restore-rollback':
            rollback(project, os.getenv('CONFIRM'))
        else:
            raise SystemExit('Unknown backup operation.')


if __name__ == '__main__':
    try:
        main(sys.argv[1])
    except (OSError, ValueError, tarfile.TarError, EOFError) as err:
        raise SystemExit(f'Backup operation stopped: {err}.')
    except subprocess.CalledProcessError as err:
        raise SystemExit(f'Docker operation failed (exit {err.returncode}). Check the project and disk space.')
