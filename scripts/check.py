#!/usr/bin/env python3
from pathlib import Path
import re
import subprocess

root = Path(__file__).resolve().parents[1]
# Runtime CI need not fetch AI documentation. Gitlinks are checked by doctor locally.
submodule_paths = [root/'.ai-context/go-zero', root/'.agents/skills/zero-skills']
paths = [p for area in ('apps', 'services', 'pkg', 'cmd') for p in (root / area).rglob('*.go')]
formatted = subprocess.check_output(['gofmt', '-l', *map(str, paths)], text=True)
if formatted:
    raise SystemExit('Run gofmt:\n' + formatted)
for area in ('apps', 'services', 'pkg', 'cmd', 'web'):
    for p in (root / area).rglob('go.mod'):
        if 'node_modules' not in p.parts:
            raise SystemExit(f'Nested Go module: {p}')
modules = subprocess.check_output(['go', 'list', '-f', '{{.ImportPath}} {{join .Imports " "}}', './...'], cwd=root, text=True)
base = subprocess.check_output(['go', 'list', '-m', '-f', '{{.Path}}'], cwd=root, text=True).strip() + '/'
for line in modules.splitlines():
    package, *imports = line.split()
    for dependency in imports:
        if package.startswith(base+'pkg/') and dependency.startswith((base+'apps/', base+'services/')):
            raise SystemExit(f'Public package imports business implementation: {package} -> {dependency}')
        if package.startswith(base+'apps/') and dependency.startswith(base+'services/'):
            if not re.fullmatch(re.escape(base) + r'services/[^/]+/rpc/(pb|[^/]+)', dependency):
                raise SystemExit(f'API crosses domain boundary: {package} -> {dependency}')
            if '/internal' in dependency:
                raise SystemExit(f'API imports internal implementation: {dependency}')

# Check shipped documentation without traversing project drafts or dependencies.
patterns = ('*.md', 'docs/*.md', 'docs/framework/**/*.md', 'apps/**/*.md',
            'services/**/*.md', 'web/admin/*.md', 'templates/**/*.md')
for doc in (p for pattern in patterns for p in root.glob(pattern)):
    for target in re.findall(r'\[[^\]]*\]\(([^)]+)\)', doc.read_text()):
        target = target.split('#')[0]
        if not target or '://' in target or target.startswith('mailto:'):
            continue
        resolved = (doc.parent / target).resolve()
        if resolved.exists():
            continue
        if any(resolved.is_relative_to(path) and not (path / 'README.md').exists() for path in submodule_paths):
            continue
        raise SystemExit(f'Broken relative link: {doc.relative_to(root)} -> {target}')
print('Formatting, module boundaries and documentation links passed.')
