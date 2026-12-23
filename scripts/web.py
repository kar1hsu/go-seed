"""Build a Vue release outside the live tree and switch the read-only web root."""
from contextlib import contextmanager
import fcntl
import hashlib
import http.client
from pathlib import Path
import os
import re
import shutil
import subprocess
import sys
import tempfile

from project import compose_name, project_name
from env import ENV_FILE, admin_web_path, environment, service_environment

ROOT = Path(__file__).resolve().parents[1]
WEB = ROOT / '.data' / ('mini' if ENV_FILE == '.env.mini' else '') / 'admin-web'


@contextmanager
def deployment_lock():
    # The checkout itself is stable when .env or the release links are replaced.
    fd = os.open(ROOT, os.O_RDONLY)
    try:
        try:
            fcntl.flock(fd, fcntl.LOCK_EX | fcntl.LOCK_NB)
        except BlockingIOError:
            raise SystemExit('A deployment is already running in this checkout.')
        yield
    finally:
        os.close(fd)


def revision(root=ROOT):
    if not (root / '.git').exists():
        return 'local'
    def git(*args):
        return subprocess.check_output(['git', *args], cwd=root, text=True, stderr=subprocess.DEVNULL).strip()
    try:
        value = git('rev-parse', '--short=12', 'HEAD')
        if re.fullmatch(r'[0-9a-f]{12,64}', value):
            return value + ('-dirty' if git('status', '--porcelain', '--', 'web/admin', 'deploy/docker/admin.Dockerfile') else '')
    except (OSError, subprocess.CalledProcessError):
        pass
    return 'local'


def local_build_environment(root=ROOT):
    if (root / ENV_FILE).is_file():
        source = environment(root)
    else:
        # A CI build may follow make new without creating local credentials.
        name = project_name(root, {}, os.getenv('PROJECT_NAME', ''))
        source = dict(os.environ, PROJECT_NAME=name)
    return dict(service_environment(source, 'web'), VITE_BUILD_REVISION=revision(root))


def web_base(settings):
    return admin_web_path(settings['ADMIN_WEB_PATH']).rstrip('/') + '/'


def release_base(path):
    html = (path / 'index.html').read_text()
    match = re.search(r'src="((?:/[a-zA-Z0-9_-]+)*/)assets/[a-zA-Z0-9._-]+\.js"', html)
    if not match:
        raise SystemExit('Invalid Vue build: missing entry script.')
    return match[1]


def inspect_dist(path):
    files = sorted(path.rglob('*'))
    if any(p.is_symlink() for p in files):
        raise SystemExit('Refusing symlinks inside a web release.')
    html = (path / 'index.html').read_text()
    base = release_base(path)
    refs = re.findall(r'(?:src|href)="([^"]*/assets/[A-Za-z0-9._-]+)"', html)
    if any(not ref.startswith(base + 'assets/') for ref in refs):
        raise SystemExit('Invalid Vue build: inconsistent asset paths.')
    links = [ref[len(base) - 1:] for ref in refs]
    if not any(link.endswith('.js') for link in links) or not all((path / link[1:]).is_file() for link in links):
        raise SystemExit('Invalid Vue build: missing entry script or stylesheet.')
    digest = hashlib.sha256()
    for p in files:
        if p.is_file():
            digest.update(p.relative_to(path).as_posix().encode() + b'\0')
            digest.update(hashlib.sha256(p.read_bytes()).digest())
    return digest.hexdigest(), links


def live_directory():
    link = WEB / 'live'
    if not link.is_symlink() and not link.exists():
        return None
    if not link.is_symlink() or not re.fullmatch(r'pair-[a-z0-9_]+', str(link.readlink())):
        raise SystemExit('Invalid admin-web release directory.')
    pair = WEB / link.readlink()
    if pair.is_symlink() or not pair.is_dir():
        raise SystemExit('Missing admin-web release directory.')
    return pair


def release(name):
    pair = live_directory()
    if pair is None:
        return None
    link = pair / name
    if name == 'previous' and not link.exists() and not link.is_symlink():
        return None
    if not link.is_symlink() or not re.fullmatch(r'\.\./release-[0-9a-f]{64}', str(link.readlink())):
        raise SystemExit(f'Invalid web release reference: {name}')
    path = WEB / link.readlink().name
    if path.is_symlink() or not path.is_dir():
        raise SystemExit(f'Missing web release: {name}')
    return path


def switch(pair):
    # One atomic rename selects both HTML and the previous lazy chunks, including on rollback.
    temp = WEB / '.live'
    temp.unlink(missing_ok=True)
    temp.symlink_to(pair.name)
    temp.replace(WEB / 'live')


def verify(settings, path):
    digest, links = inspect_dist(path)
    if path.name != 'release-' + digest:
        raise RuntimeError('Current admin-web release failed integrity check.')
    base = web_base(settings)
    if release_base(path) != base:
        raise RuntimeError('ADMIN_WEB_PATH changed. Apply the new path with make up.')
    conn = http.client.HTTPConnection('127.0.0.1', int(settings['GATEWAY_PORT']), timeout=10)
    try:
        for url in ['', 'login', 'seed.svg', *(link[1:] for link in links)]:
            conn.request('GET', base + url)
            response = conn.getresponse()
            expected = path / ('index.html' if url in ('', 'login') else url)
            if response.status != 200 or response.read() != expected.read_bytes():
                raise RuntimeError('Gateway did not serve the expected Vue release.')
    finally:
        conn.close()


def build(base, project):
    WEB.mkdir(parents=True, exist_ok=True)
    if WEB.is_symlink():
        raise SystemExit('Refusing a symlinked admin-web directory.')
    with tempfile.TemporaryDirectory(dir=WEB, prefix='.build-') as tmp:
        # Export to a fresh directory: old assets must never mask a failed build.
        subprocess.run(['docker', 'build', '-f', str(ROOT / 'deploy/docker/admin.Dockerfile'), '--target', 'dist',
                        '--build-arg', 'ADMIN_WEB_PATH=' + base,
                        '--build-arg', 'VITE_PROJECT_NAME=' + project,
                        '--build-arg', 'VITE_BUILD_REVISION=' + revision(),
                        '--output', 'type=local,dest=dist', str(ROOT)], cwd=tmp, check=True)
        dist = Path(tmp) / 'dist'
        digest, _ = inspect_dist(dist)
        if release_base(dist) != base:
            raise SystemExit('Vue build did not use the configured ADMIN_WEB_PATH.')
        target = WEB / ('release-' + digest)
        if target.is_symlink():
            raise SystemExit('Refusing a symlinked admin-web release.')
        if target.exists():
            if inspect_dist(target)[0] != digest:
                raise SystemExit('An existing web release has been modified.')
        else:
            dist.chmod(0o755)
            dist.rename(target)
        return target


@contextmanager
def switching(settings, *, rollback=False, check=True):
    """Retain both original releases until the caller's health checks succeed."""
    if any(p.is_symlink() for p in (ROOT / '.data', WEB.parent, WEB)):
        raise SystemExit('Refusing a symlinked admin-web directory.')
    current, previous = release('current'), release('previous')
    if check and not current:
        raise SystemExit('No running web release. Start with make up.')
    if rollback and previous is None:
        raise SystemExit('No previous admin-web release to restore.')
    base = web_base(settings)
    if check and release_base(current) != base:
        raise SystemExit('ADMIN_WEB_PATH changed. Apply the new path with make up.')
    if rollback and release_base(previous) != base:
        raise SystemExit('Previous release has a different ADMIN_WEB_PATH. Restore its path with make up.')
    target = previous if rollback else build(base, compose_name(settings['PROJECT_NAME']))
    if rollback and target.name != 'release-' + inspect_dist(target)[0]:
        raise SystemExit('Previous admin-web release failed integrity check.')
    if target == current:
        yield target
        return
    old = live_directory()
    pair = Path(tempfile.mkdtemp(dir=WEB, prefix='pair-'))
    try:
        (pair / 'current').symlink_to('../' + target.name)
        if current:
            (pair / 'previous').symlink_to('../' + current.name)
        pair.chmod(0o755)
        switch(pair)
        yield target
    except BaseException:
        if old is not None:
            switch(old)
        else:
            (WEB / 'live').unlink(missing_ok=True)
        shutil.rmtree(pair)
        raise
    for stale in (old, previous):
        if stale and stale not in (target, current):
            try:
                shutil.rmtree(stale)
            except OSError as exc:
                print(f'Published. Could not remove stale {stale.name}: {exc}', file=sys.stderr)
    print(f'admin-web: {target.name[:20]}')


def publish(settings, *, rollback=False, check=True):
    with switching(settings, rollback=rollback, check=check) as target:
        if check:
            verify(settings, target)
        return target


if __name__ == '__main__':
    import argparse
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--rollback', action='store_true')
    parser.add_argument('--build-local', action='store_true')
    args = parser.parse_args()
    if args.build_local:
        # CI may build before make init. Only pass frontend settings to pnpm.
        subprocess.run(['pnpm', '--dir', 'web/admin', 'build'], cwd=ROOT, check=True,
                       env=local_build_environment())
        raise SystemExit(0)
    with deployment_lock():
        try:
            from compose import checked, project_lock
            settings = environment()
            with project_lock(compose_name(settings['PROJECT_NAME'])):
                checked(settings)
                publish(settings, rollback=args.rollback)
        except (OSError, RuntimeError, http.client.HTTPException, subprocess.CalledProcessError) as err:
            raise SystemExit(f'admin-web release failed: {err}')
