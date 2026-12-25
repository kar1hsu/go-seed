#!/usr/bin/env python3
"""Build and test the Go runtime images; requires Go and Docker."""
from contextlib import contextmanager
import os
from pathlib import Path
import secrets
import subprocess
import tempfile

from env import SERVICE_CONFIGS

ROOT = Path(__file__).resolve().parents[1]


@contextmanager
def runtime_image(path):
    token = secrets.token_hex(16)
    tag = 'goseed-runtime-test:' + token
    owner = 'io.goseed.runtime-test=' + token
    lookup = ['docker', 'image', 'ls', '--no-trunc', '-q', '--filter', 'reference=' + tag]

    def owned_image():
        return subprocess.check_output([*lookup, '--filter', 'label=' + owner], text=True).strip()

    if subprocess.check_output(lookup, text=True).strip():
        raise RuntimeError(f'Runtime test tag already exists: {tag}')
    image = None
    try:
        target = 'task' if path in ('services/worker', 'services/scheduler') else 'backend'
        subprocess.run(['docker', 'build', '-f', 'deploy/docker/service.Dockerfile', '--target', target,
                        '--build-arg', 'SERVICE_PATH=' + path, '--tag', tag, '--label', owner, '.'],
                       cwd=ROOT, check=True)
        image = owned_image()
        if not image:
            raise RuntimeError(f'Cannot verify runtime test image: {tag}')
        yield image
    finally:
        # A failed build may already have exported the tag. Never remove an
        # image by ID: the same content may have other local tags.
        current = owned_image()
        if current and (image is None or current == image):
            subprocess.run(['docker', 'image', 'rm', tag], check=True)


def main():
    with tempfile.TemporaryDirectory(prefix='goseed-runtime-') as directory:
        binary = str(Path(directory) / 'verify-runtime')
        built_for = None
        for name, config in SERVICE_CONFIGS.items():
            path = Path(config).parent.parent.as_posix()
            with runtime_image(path) as image:
                arch = subprocess.check_output(['docker', 'image', 'inspect', '--format', '{{.Architecture}}', image],
                                               text=True).strip()
                if arch != built_for:
                    build_env = {**os.environ, 'CGO_ENABLED': '0', 'GOOS': 'linux', 'GOARCH': arch}
                    subprocess.run(['go', 'build', '-trimpath', '-o', binary, './tests/runtime'],
                                   cwd=ROOT, env=build_env, check=True)
                    built_for = arch
                zones = ('Asia/Shanghai', 'UTC', 'America/New_York') if name == 'system-rpc' else ('Asia/Shanghai',)
                for zone in zones:
                    subprocess.run(['docker', 'run', '--rm', '--network', 'none', '--read-only',
                                    '--mount', f'type=bind,src={binary},dst=/verify-runtime,readonly',
                                    '--mount', 'type=volume,dst=/app/data/files',
                                    '-e', f'TZ={zone}', '--entrypoint', '/verify-runtime', image, config], check=True)


if __name__ == '__main__':
    main()
