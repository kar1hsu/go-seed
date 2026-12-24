#!/usr/bin/env python3
from pathlib import Path
import re
import subprocess

root = Path(__file__).resolve().parents[1]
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
        if not package.startswith(base + 'services/') or not dependency.startswith(base + 'services/'):
            continue
        source = package.removeprefix(base + 'services/')
        target = dependency.removeprefix(base + 'services/')
        process = source.split('/')[0]
        if process in ('worker', 'scheduler'):
            if target != 'internal/jobs' and not target.startswith(process + '/internal/'):
                raise SystemExit(f'Task process bypasses registry: {package} -> {dependency}')
        elif source == 'internal/jobs':
            if not re.fullmatch(r'[^/]+/jobs', target):
                raise SystemExit(f'Task registry imports implementation: {package} -> {dependency}')
        elif target == 'internal/jobs':
            raise SystemExit(f'Domain imports task registry: {package} -> {dependency}')

# Check shipped documentation without traversing project drafts or dependencies.
patterns = ('*.md', 'docs/*.md', 'docs/framework/**/*.md', 'apps/**/*.md',
            'services/**/*.md', 'web/admin/*.md', 'templates/**/*.md')
for doc in (p for pattern in patterns for p in root.glob(pattern)):
    # Team instructions may link to private or machine-local material.
    if doc.parent == root and doc.name in ('AGENTS.md', 'AGENTS.override.md'):
        continue
    for target in re.findall(r'\[[^\]]*\]\(([^)]+)\)', doc.read_text()):
        target = target.split('#')[0]
        if not target or '://' in target or target.startswith('mailto:'):
            continue
        if not (doc.parent / target).exists():
            raise SystemExit(f'Broken relative link: {doc.relative_to(root)} -> {target}')
print('Formatting, module boundaries and documentation links passed.')
